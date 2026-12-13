// Package resilience protege a API de picos de acesso: sem isto cada visita vai até o
// Postgres, as requisições se acumulam esperando conexão do pool e o processo trava
// (foi o que derrubou o medievalgames em 08–09/12/2026).
//
//   - Server: timeouts do http.Server (cliente lento não prende conexão para sempre).
//   - LoadShed: teto de requisições em andamento; acima dele, 503 rápido em vez de fila
//     infinita.
//   - Deadline: prazo por requisição no contexto.
//   - Cache: GETs públicos (iguais para todo visitante) ficam em memória por alguns
//     segundos; N pedidos iguais ao mesmo tempo fazem UMA consulta.
//   - Healthcheck: subcomando usado pelo healthcheck do Docker.
//
// Configuração por ambiente: MAX_INFLIGHT_REQUESTS (200), REQUEST_TIMEOUT_SECONDS (30),
// PUBLIC_CACHE_TTL_SECONDS (30). Zero desliga o respectivo recurso.
package resilience

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

// EnvInt lê um inteiro >= 0 do ambiente, ou devolve def.
func EnvInt(name string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name))); err == nil && v >= 0 {
		return v
	}
	return def
}

// RequestTimeout é o prazo de cada requisição (REQUEST_TIMEOUT_SECONDS, padrão 30 s).
func RequestTimeout() time.Duration {
	return time.Duration(EnvInt("REQUEST_TIMEOUT_SECONDS", 30)) * time.Second
}

// Exempt diz quais caminhos ficam fora do teto e do prazo (health, webhooks de
// pagamento, conexões longas como SSE e WebSocket).
type Exempt func(r *http.Request) bool

// IsUpgrade: WebSocket e afins ficam abertos de propósito.
func IsUpgrade(r *http.Request) bool {
	return r.Header.Get("Upgrade") != "" || strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

// Protect aplica, nesta ordem, o teto de requisições e o prazo por requisição.
func Protect(h http.Handler, exempt Exempt) http.Handler {
	h = Deadline(RequestTimeout(), exempt)(h)
	return LoadShed(EnvInt("MAX_INFLIGHT_REQUESTS", 200), 3*time.Second, exempt)(h)
}

// Server devolve um http.Server com timeouts. Sem WriteTimeout: ele mataria downloads,
// SSE e WebSocket; o prazo das requisições comuns vem de Deadline.
func Server(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       3 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}
}

// Healthcheck faz GET em url e devolve o código de saída do processo: 0 se 200.
// A imagem pode não ter wget/curl; o healthcheck do Docker chama o próprio binário.
func Healthcheck(url string) int {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// HealthHandler responde 200 sem tocar no banco: diz que o processo atende.
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte("ok"))
}

// ── Teto de requisições em andamento ────────────────────────────────────────────

// LoadShed deixa no máximo max requisições em andamento. Quem chega com o teto cheio
// espera até wait por uma vaga; sem vaga, recebe 503 com Retry-After. Assim um pico
// deixa o site lento por alguns segundos em vez de derrubar o processo.
func LoadShed(max int, wait time.Duration, exempt Exempt) func(http.Handler) http.Handler {
	if max <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	slots := make(chan struct{}, max)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions || (exempt != nil && exempt(r)) {
				next.ServeHTTP(w, r)
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				t := time.NewTimer(wait)
				select {
				case slots <- struct{}{}:
					t.Stop()
				case <-t.C:
					shed(w)
					return
				case <-r.Context().Done():
					t.Stop()
					return
				}
			}
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		})
	}
}

var shedCount atomic.Int64

func shed(w http.ResponseWriter) {
	// Um log a cada 100 para não inundar a saída no meio do pico.
	if n := shedCount.Add(1); n%100 == 1 {
		log.Printf("sobrecarga: requisições recusadas com 503 (total %d)", n)
	}
	w.Header().Set("Retry-After", "5")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	w.Write([]byte(`{"error":"Servidor ocupado, tente de novo em instantes"}`))
}

// ── Prazo por requisição ────────────────────────────────────────────────────────

// Deadline põe um prazo no contexto da requisição: consultas e chamadas que usam
// r.Context() desistem quando ele vence.
func Deadline(d time.Duration, exempt Exempt) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if d <= 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if exempt != nil && exempt(r) {
				next.ServeHTTP(w, r)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ── Cache dos GETs públicos ─────────────────────────────────────────────────────

const (
	cacheMaxEntries = 2000
	cacheMaxBody    = 4 << 20
)

type cachedResponse struct {
	status int
	header http.Header
	body   []byte
}

type cacheEntry struct {
	resp    *cachedResponse
	expires time.Time
}

// Cache guarda respostas 200 de rotas públicas por ttl. Chave: caminho + query. Só
// serve para handlers cuja resposta não depende de quem pede (sem cookie, usuário ou
// cabeçalho). Purge descarta tudo.
type Cache struct {
	ttl     time.Duration
	timeout time.Duration
	mu      sync.RWMutex
	entries map[string]cacheEntry
	gen     atomic.Uint64
	flight  singleflight.Group
}

// NewCache usa PUBLIC_CACHE_TTL_SECONDS (padrão 30) e REQUEST_TIMEOUT_SECONDS.
func NewCache() *Cache {
	return NewCacheTTL(time.Duration(EnvInt("PUBLIC_CACHE_TTL_SECONDS", 30))*time.Second, RequestTimeout())
}

// NewCacheTTL: ttl <= 0 desliga o cache; timeout limita quanto se espera pelo handler.
func NewCacheTTL(ttl, timeout time.Duration) *Cache {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Cache{ttl: ttl, timeout: timeout, entries: map[string]cacheEntry{}}
}

func (c *Cache) get(key string) (*cachedResponse, bool) {
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.resp, true
}

func (c *Cache) put(key string, gen uint64, resp *cachedResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Gerado antes de um Purge: o dado pode ser o antigo, não guarda.
	if c.gen.Load() != gen {
		return
	}
	if len(c.entries) >= cacheMaxEntries {
		now := time.Now()
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= cacheMaxEntries {
			return
		}
	}
	c.entries[key] = cacheEntry{resp: resp, expires: time.Now().Add(c.ttl)}
}

// Purge descarta todas as respostas guardadas.
func (c *Cache) Purge() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.gen.Add(1)
	c.entries = map[string]cacheEntry{}
	c.mu.Unlock()
}

// Wrap devolve o handler com cache (só GET). Sem ttl, o handler passa direto.
func (c *Cache) Wrap(h http.HandlerFunc) http.HandlerFunc {
	if c == nil || c.ttl <= 0 {
		return h
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			h(w, r)
			return
		}
		key := r.URL.Path + "?" + r.URL.RawQuery
		if resp, ok := c.get(key); ok {
			writeCached(w, resp, "HIT")
			return
		}

		gen := c.gen.Load()
		v, _, shared := c.flight.Do(key, func() (any, error) {
			// Quem chegou primeiro consulta por todos: o contexto não pode morrer se
			// esse visitante desistir, senão os que esperam recebem o erro dele.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), c.timeout)
			defer cancel()
			rec := &recorder{header: http.Header{}, status: http.StatusOK}
			h(rec, r.WithContext(ctx))
			resp := &cachedResponse{status: rec.status, header: rec.header, body: rec.body.Bytes()}
			if resp.status == http.StatusOK && len(resp.body) <= cacheMaxBody {
				c.put(key, gen, resp)
			}
			return resp, nil
		})
		state := "MISS"
		if shared {
			state = "SHARED"
		}
		writeCached(w, v.(*cachedResponse), state)
	}
}

// Handler é Wrap para http.Handler.
func (c *Cache) Handler(h http.Handler) http.Handler {
	return c.Wrap(h.ServeHTTP)
}

// PurgeOnWrite limpa o cache depois de toda requisição que não é leitura e que
// match aceita (nil = todas), para o site mostrar a mudança na hora.
func (c *Cache) PurgeOnWrite(match func(r *http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				if match == nil || match(r) {
					c.Purge()
				}
			}
		})
	}
}

func writeCached(w http.ResponseWriter, resp *cachedResponse, state string) {
	dst := w.Header()
	for k, vs := range resp.header {
		dst[k] = append([]string(nil), vs...)
	}
	dst.Set("X-Cache", state)
	w.WriteHeader(resp.status)
	w.Write(resp.body)
}

// recorder guarda a resposta do handler para ser repetida.
type recorder struct {
	header      http.Header
	status      int
	wroteHeader bool
	body        bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = status
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	return r.body.Write(b)
}
