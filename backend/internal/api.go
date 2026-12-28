package internal

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/controller"
	"github.com/alfuveam/adhp/backend/controller/discente"
	"github.com/alfuveam/adhp/backend/controller/docente"
	"github.com/alfuveam/adhp/backend/controller/staff"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/go-kit/resilience"
	"github.com/jackc/pgx/v5/pgxpool"
)

type APIServer struct {
	addr    string
	db      *sql.DB
	queries *generated.Queries
	pool    *pgxpool.Pool
}

func NewAPIServer(addr string, pool *pgxpool.Pool) *APIServer {
	return &APIServer{
		addr:    addr,
		queries: generated.New(pool),
		pool:    pool,
	}
}

// Handler monta as rotas da API.
func (s *APIServer) Handler() http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("POST /v1/login", func(w http.ResponseWriter, r *http.Request) {
		controller.OnLogin(w, r, s.queries, s.pool)
	})

	router.HandleFunc("POST /v1/registeraccount", func(w http.ResponseWriter, r *http.Request) {
		controller.RegisterUser(w, r, s.queries)
	})

	router.HandleFunc("POST /v1/recovery/request", func(w http.ResponseWriter, r *http.Request) {
		controller.RequestPasswordRecovery(w, r, s.queries)
	})

	router.HandleFunc("POST /v1/recovery/reset", func(w http.ResponseWriter, r *http.Request) {
		controller.ResetPassword(w, r, s.queries, s.pool)
	})

	router.HandleFunc("POST /v1/confirm_email", func(w http.ResponseWriter, r *http.Request) {
		controller.ConfirmEmail(w, r, s.queries)
	})

	loggedRouter := http.NewServeMux()
	loggedRouter.HandleFunc("GET /v1/email_status", func(w http.ResponseWriter, r *http.Request) {
		controller.EmailStatus(w, r, s.queries)
	})

	loggedRouter.HandleFunc("POST /v1/resend_confirmation", func(w http.ResponseWriter, r *http.Request) {
		controller.ResendConfirmation(w, r, s.queries)
	})

	loggedRouter.HandleFunc("POST /v1/logout", func(w http.ResponseWriter, r *http.Request) {
		controller.OnLogout(w, r, s.db)
	})

	loggedRouter.HandleFunc("GET /v1/dashboard_discente", func(w http.ResponseWriter, r *http.Request) {
		discente.DashboardDiscente(w, r, s.queries)
	})

	loggedRouter.HandleFunc("GET /v1/exercicios_habilitados_by_lista/{id}", func(w http.ResponseWriter, r *http.Request) {
		discente.ExerciciosHabilitadosByLista(w, r, s.queries)
	})

	loggedRouter.HandleFunc("GET /v1/feedback_by_exercicio_id/{id}/{tipo_feedback}", func(w http.ResponseWriter, r *http.Request) {
		discente.GetFeedbackByExercicioBaseId(w, r, s.queries)
	})

	loggedRouter.HandleFunc("POST /v1/discente_submit_exercicio", func(w http.ResponseWriter, r *http.Request) {
		discente.OnDiscenteSubmitExercicio(w, r, s.queries)
	})

	// loggedRouter.HandleFunc("PUT /v1/discente_submit_tempo_repeticao/{id}", func(w http.ResponseWriter, r *http.Request) {
	// 	discente.OnDiscenteSubmitTempoRepeticao(w, r, s.queries)
	// })

	loggedRouter.HandleFunc("GET /v1/exercicios_repeticao_by_user", func(w http.ResponseWriter, r *http.Request) {
		discente.ExerciciosRepeticaoByUser(w, r, s.queries)
	})

	loggedRouter.HandleFunc("GET /v1/discente_get_exerc_rep_espacada/{id}", func(w http.ResponseWriter, r *http.Request) {
		discente.GetExercicioRepeticaoEspacada(w, r, s.queries)
	})

	loggedRouter.HandleFunc("POST /v1/discente_submit_exerc_rep_espacada", func(w http.ResponseWriter, r *http.Request) {
		discente.OnDiscenteSubmitExercicioRepeticaoEspacada(w, r, s.queries)
	})

	loggedRouter.HandleFunc("POST /v1/metricas_exercicio", func(w http.ResponseWriter, r *http.Request) {
		discente.MetricasInicioExercicio(w, r, s.queries)
	})

	loggedRouter.HandleFunc("POST /v1/metricas_repeticao_espacada", func(w http.ResponseWriter, r *http.Request) {
		discente.MetricasInicioRepeticao(w, r, s.queries)
	})

	// Trilhas, listas, exercícios e feedbacks: o auditor só lê.
	consulta := func(pattern string, h func(http.ResponseWriter, *http.Request, *generated.Queries)) {
		loggedRouter.HandleFunc(pattern, staff.Require(s.queries, staff.Trilhas, staff.Read, func(w http.ResponseWriter, r *http.Request) { h(w, r, s.queries) }))
	}
	altera := func(pattern string, h func(http.ResponseWriter, *http.Request, *pgxpool.Pool)) {
		loggedRouter.HandleFunc(pattern, staff.Require(s.queries, staff.Trilhas, staff.Write, func(w http.ResponseWriter, r *http.Request) { h(w, r, s.pool) }))
	}
	altera("POST /v1/add_trilha", docente.AddTrilha)
	consulta("GET /v1/trilhas_lista_exercicios", docente.GetTrilhasListasExercicios)
	altera("PUT /v1/update_trilha", docente.UpdateTrilha)
	consulta("GET /v1/get_trilha/{id}", docente.GetTrilhaById)
	altera("DELETE /v1/remover_trilha/{id}", docente.RemoveTrilha)
	altera("POST /v1/add_lista", docente.AddLista)
	altera("PUT /v1/update_lista", docente.UpdateLista)
	altera("DELETE /v1/remove_lista/{id}", docente.RemoveLista)
	altera("PUT /v1/update_lista_index", docente.UpdateListaIndex)
	altera("POST /v1/adicionar_exericicio", docente.AddExercicio)
	altera("DELETE /v1/remover_exercicio/{id}", docente.RemoverExercicio)
	altera("POST /v1/atualizar_exericicio", docente.AtualizarExercicio)
	consulta("GET /v1/exercicio/{id}", docente.GetExercicio)
	altera("PUT /v1/update_exercicio_index", docente.UpdateExercicioIndex)
	altera("DELETE /v1/remove_feedback/{id}", docente.RemoveFeedback)

	staff.Routes(loggedRouter, s.pool)

	defaultMiddlewareChain := MiddlewareChain(
		RequestLoggerMiddleware,
		CorsMiddleware,
	)

	authMiddlewareChain := MiddlewareChain(
		RequestLoggerMiddleware,
		CorsMiddleware,
		RequireAuthMiddleware(s.queries),
	)

	router.Handle("/", authMiddlewareChain(loggedRouter))

	// Health fora do log de requisições (o healthcheck do Docker chama a cada 15 s).
	// Acima de MAX_INFLIGHT_REQUESTS em andamento, 503 rápido em vez de fila infinita.
	// Sem prazo por requisição: a correção do exercício chama o code_handler sem
	// contexto e pode demorar; um prazo cortaria a gravação do resultado depois dela.
	root := http.NewServeMux()
	root.HandleFunc("GET /v1/health", resilience.HealthHandler)
	root.Handle("/", resilience.LoadShed(resilience.EnvInt("MAX_INFLIGHT_REQUESTS", 200), 3*time.Second, nil)(defaultMiddlewareChain(router)))

	return root
}

func (s *APIServer) Run() error {
	// Timeouts do servidor: cliente lento não prende conexão para sempre.
	server := resilience.Server(s.addr, s.Handler())

	log.Printf("Server has started %s", s.addr)

	return server.ListenAndServe()
}

type Middleware func(http.Handler) http.HandlerFunc

func MiddlewareChain(middleware ...Middleware) Middleware {
	return func(next http.Handler) http.HandlerFunc {
		for i := len(middleware) - 1; i >= 0; i-- {
			next = middleware[i](next)
		}
		return next.ServeHTTP
	}
}

func RequestLoggerMiddleware(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Printf("method %s, path: %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	}
}

// RequireAuthMiddleware exige um token válido de uma conta que ainda existe e não foi bloqueada.
func RequireAuthMiddleware(q *generated.Queries) Middleware {
	return func(next http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			encodedToken, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			user, _, err := controller.ValidateJWT(encodedToken)
			if err != nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			r = r.WithContext(context.WithValue(r.Context(), config.MySigningKey, user))
			active, err := q.IsUserActive(r.Context(), staff.Actor(r))
			if err != nil {
				log.Printf("RequireAuthMiddleware: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			if !active {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		}
	}
}

// allowedOrigin devolve o valor de Access-Control-Allow-Origin e se a origem casou com a
// lista explícita de CORS_ORIGIN. Só nesse caso vale mandar Allow-Credentials: refletir uma
// origem qualquer (curinga) junto com credenciais é inseguro e o navegador rejeita.
// CORS_ORIGIN aceita "*" (ou vazio) ou uma lista separada por vírgula,
// ex: "https://adhp.space,http://localhost:5190". O header só aceita UMA origem.
func allowedOrigin(corsOrigin, requestOrigin string) (origin string, credentialed bool) {
	corsOrigin = strings.TrimSpace(corsOrigin)
	if corsOrigin == "" || corsOrigin == "*" {
		if requestOrigin != "" {
			return requestOrigin, false
		}
		return "*", false
	}
	for _, o := range strings.Split(corsOrigin, ",") {
		if strings.TrimRight(strings.TrimSpace(o), "/") == requestOrigin {
			return requestOrigin, true
		}
	}
	return "", false
}

func CorsMiddleware(next http.Handler) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin, credentialed := allowedOrigin(config.CorsOrigin, r.Header.Get("Origin"))
		w.Header().Add("Vary", "Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if credentialed {
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}

		// Se for uma requisição OPTIONS, responda com status 200 e termine a execução
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		//	only return json
		w.Header().Set("Content-Type", "application/json")

		// Chame o próximo handler
		next.ServeHTTP(w, r)
	})
}
