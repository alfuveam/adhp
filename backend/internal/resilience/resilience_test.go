package resilience

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCacheHitAndPurge(t *testing.T) {
	c := NewCacheTTL(time.Minute, time.Second)
	var calls atomic.Int32
	h := c.Wrap(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"q":"` + r.URL.Query().Get("q") + `"}`))
	})

	get := func(url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, url, nil))
		return rec
	}

	if r := get("/v1/x?q=a"); r.Header().Get("X-Cache") != "MISS" || r.Body.String() != `{"q":"a"}` {
		t.Fatalf("1ª: %q %q", r.Header().Get("X-Cache"), r.Body.String())
	}
	if r := get("/v1/x?q=a"); r.Header().Get("X-Cache") != "HIT" || r.Header().Get("Content-Type") != "application/json" || r.Body.String() != `{"q":"a"}` {
		t.Fatalf("2ª: %q %q", r.Header().Get("X-Cache"), r.Body.String())
	}
	if r := get("/v1/x?q=b"); r.Body.String() != `{"q":"b"}` {
		t.Fatalf("query diferente veio do cache: %q", r.Body.String())
	}
	if calls.Load() != 2 {
		t.Fatalf("handler rodou %d vezes, esperado 2", calls.Load())
	}

	c.Purge()
	get("/v1/x?q=a")
	if calls.Load() != 3 {
		t.Fatalf("depois do Purge o handler devia rodar de novo (rodou %d)", calls.Load())
	}
}

func TestCacheExpires(t *testing.T) {
	c := NewCacheTTL(30*time.Millisecond, time.Second)
	var calls atomic.Int32
	h := c.Wrap(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.Write([]byte("ok")) })
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	time.Sleep(50 * time.Millisecond)
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	if calls.Load() != 2 {
		t.Fatalf("depois do ttl o handler devia rodar de novo (rodou %d)", calls.Load())
	}
}

func TestCacheDisabledAndNonGet(t *testing.T) {
	var calls atomic.Int32
	f := func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }
	off := NewCacheTTL(0, time.Second).Wrap(f)
	on := NewCacheTTL(time.Minute, time.Second).Wrap(f)
	for i := 0; i < 2; i++ {
		off(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
		on(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/x", nil))
	}
	if calls.Load() != 4 {
		t.Fatalf("cache desligado ou POST não podem usar o cache (rodou %d)", calls.Load())
	}
}

func TestCacheSkipsErrors(t *testing.T) {
	c := NewCacheTTL(time.Minute, time.Second)
	var calls atomic.Int32
	h := c.Wrap(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status %d", rec.Code)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("erro não pode ir para o cache (handler rodou %d vezes)", calls.Load())
	}
}

// Muitos pedidos iguais ao mesmo tempo: uma execução só do handler.
func TestCacheSingleflight(t *testing.T) {
	c := NewCacheTTL(time.Minute, time.Second)
	var calls atomic.Int32
	release := make(chan struct{})
	h := c.Wrap(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-release
		w.Write([]byte("ok"))
	})

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
			if rec.Body.String() != "ok" {
				t.Errorf("corpo %q", rec.Body.String())
			}
		}()
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("handler rodou %d vezes, esperado 1", calls.Load())
	}
}

// O visitante que puxou a consulta desistiu: os outros não podem herdar o cancelamento.
func TestCacheLeaderCancelDoesNotLeak(t *testing.T) {
	c := NewCacheTTL(time.Minute, time.Second)
	h := c.Wrap(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		if r.Context().Err() != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Write([]byte("ok"))
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestPurgeOnWrite(t *testing.T) {
	c := NewCacheTTL(time.Minute, time.Second)
	c.put("k", c.gen.Load(), &cachedResponse{status: 200})
	only := func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/v1/news") }
	h := c.PurgeOnWrite(only)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/news/x", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/login", nil))
	if _, ok := c.get("k"); !ok {
		t.Fatal("GET ou escrita fora do filtro não devem limpar o cache")
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/news/create", nil))
	if _, ok := c.get("k"); ok {
		t.Fatal("POST que casa com o filtro deve limpar o cache")
	}
}

// Purge no meio de uma consulta: a resposta (talvez antiga) não entra no cache.
func TestCachePurgeDuringFlight(t *testing.T) {
	c := NewCacheTTL(time.Minute, time.Second)
	var calls atomic.Int32
	h := c.Wrap(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			c.Purge()
		}
		w.Write([]byte("ok"))
	})
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	if calls.Load() != 2 {
		t.Fatalf("resposta gerada antes do Purge não pode ficar no cache (rodou %d)", calls.Load())
	}
}

func TestLoadShed(t *testing.T) {
	block := make(chan struct{})
	started := make(chan struct{}, 1)
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-block
	})
	exempt := func(r *http.Request) bool { return r.URL.Path == "/health" || IsUpgrade(r) }
	h := LoadShed(1, 20*time.Millisecond, exempt)(slow)

	go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	<-started

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("com o teto cheio esperava 503 com Retry-After, veio %d", rec.Code)
	}

	// Isentos e preflight passam mesmo com o teto cheio.
	pass := LoadShed(1, time.Millisecond, exempt)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	ws := httptest.NewRequest(http.MethodGet, "/ws", nil)
	ws.Header.Set("Upgrade", "websocket")
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/health", nil),
		httptest.NewRequest(http.MethodOptions, "/v1/x", nil),
		ws,
	} {
		rec := httptest.NewRecorder()
		pass.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d", req.Method, req.URL.Path, rec.Code)
		}
	}
	close(block)
}

func TestDeadline(t *testing.T) {
	var hasDeadline bool
	exempt := func(r *http.Request) bool { return r.URL.Path == "/events" }
	h := Deadline(time.Second, exempt)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasDeadline = r.Context().Deadline()
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/x", nil))
	if !hasDeadline {
		t.Fatal("requisição comum sem prazo")
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/events", nil))
	if hasDeadline {
		t.Fatal("rota isenta não pode ter prazo")
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(HealthHandler))
	defer ok.Close()
	if Healthcheck(ok.URL) != 0 {
		t.Fatal("200 devia dar 0")
	}
	bad := httptest.NewServer(http.NotFoundHandler())
	defer bad.Close()
	if Healthcheck(bad.URL) != 1 {
		t.Fatal("404 devia dar 1")
	}
	if Healthcheck("http://127.0.0.1:1/") != 1 {
		t.Fatal("sem servidor devia dar 1")
	}
}
