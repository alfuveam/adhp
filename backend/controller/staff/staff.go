// Package staff cuida dos acessos da equipe e do histórico do que ela altera.
//
// Uma pessoa pode ter vários acessos (user_access) e o que eles permitem se soma; quem não tem nenhum é discente.
// A tabela é lida a cada requisição, então revogar vale na hora.
package staff

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	owner      = "owner"
	admin      = "admin"
	docente    = "docente"
	moderation = "moderation"
	auditor    = "auditor"
)

var allAbilities = []string{owner, admin, docente, moderation, auditor}

// Area é uma parte da administração.
type Area string

const (
	Trilhas Area = "trilhas" // trilhas, listas, exercícios e feedbacks
	Users   Area = "users"   // contas e bloqueios
	Staff   Area = "staff"   // equipe, histórico e desfazer
)

type Access int

const (
	NoAccess Access = iota
	Read
	Write
)

func (a Access) MarshalText() ([]byte, error) {
	return []byte([]string{"none", "read", "write"}[a]), nil
}

type abilities []string

// leads: donos e administradores, que cuidam da equipe.
func (s abilities) leads() bool { return slices.Contains(s, owner) || slices.Contains(s, admin) }

// in: dono e administrador alteram tudo, o auditor lê tudo e os outros alteram a sua área.
func (s abilities) in(area Area) Access {
	switch {
	case s.leads(), area == Trilhas && slices.Contains(s, docente), area == Users && slices.Contains(s, moderation):
		return Write
	case slices.Contains(s, auditor):
		return Read
	}
	return NoAccess
}

// Error é uma resposta ao cliente: {"error": código}. O site traduz o código.
type Error struct {
	status int
	code   string
}

func (e Error) Error() string { return e.code }

var (
	errForbidden = Error{http.StatusForbidden, "forbidden"}
	errAdminSelf = Error{http.StatusBadRequest, "admin_self"}
	errNotFound  = Error{http.StatusNotFound, "not_found"}
	ErrInvalid   = Error{http.StatusBadRequest, "invalid_request"}
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// WriteError responde err; o que não é Error nem linha inexistente vai só para o log.
func WriteError(w http.ResponseWriter, err error) {
	known := Error{http.StatusInternalServerError, "internal"}
	if !errors.As(err, &known) {
		if errors.Is(err, pgx.ErrNoRows) {
			known = errNotFound
		} else {
			log.Printf("staff: %v", err)
		}
	}
	writeJSON(w, known.status, map[string]string{"error": known.code})
}

// Actor é quem faz a requisição (RequireAuthMiddleware).
func Actor(r *http.Request) (id pgtype.UUID) {
	user, _ := r.Context().Value(config.MySigningKey).(models.UserJwt)
	if id.Scan(user.Id) != nil {
		return pgtype.UUID{}
	}
	return id
}

// PathID lê o {id} da rota.
func PathID(r *http.Request) (id pgtype.UUID, err error) {
	if id.Scan(r.PathValue("id")) != nil {
		return pgtype.UUID{}, errNotFound
	}
	return id, nil
}

// Require exige o acesso na área; vem depois de RequireAuthMiddleware.
func Require(q *generated.Queries, area Area, need Access, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		have, err := q.ActingAbilities(r.Context(), Actor(r))
		if err == nil && abilities(have).in(area) < need {
			err = errForbidden
		}
		if err != nil {
			WriteError(w, err)
			return
		}
		next(w, r)
	}
}

// mayTouchUser protege as contas da equipe: só um dono mexe em donos e administradores, e só quem cuida da equipe
// mexe no resto dela. Pega LockStaffAccess antes de ler, para enxergar uma revogação simultânea.
func mayTouchUser(ctx context.Context, q *generated.Queries, actor, target pgtype.UUID) error {
	if err := q.LockStaffAccess(ctx); err != nil {
		return err
	}
	theirs, err := q.ActiveAbilities(ctx, target)
	if err != nil || len(theirs) == 0 {
		return err
	}
	mine, err := q.ActingAbilities(ctx, actor)
	if err != nil {
		return err
	}
	if !abilities(mine).leads() || (abilities(theirs).leads() && !slices.Contains(mine, owner)) {
		return errForbidden
	}
	return nil
}

// setAbilities faz de want os acessos de target. Ninguém muda os próprios, então o dono que age sempre continua.
func setAbilities(ctx context.Context, q *generated.Queries, actor, target pgtype.UUID, want []string) error {
	if actor == target {
		return errAdminSelf
	}
	if err := mayTouchUser(ctx, q, actor, target); err != nil {
		return err
	}
	mine, err := q.ActingAbilities(ctx, actor)
	if err != nil {
		return err
	}
	if !abilities(mine).leads() || (abilities(want).leads() && !slices.Contains(mine, owner)) {
		return errForbidden
	}
	current, err := q.ActiveAbilities(ctx, target)
	if err != nil {
		return err
	}
	for _, ability := range current {
		if !slices.Contains(want, ability) {
			if err := q.RevokeAbility(ctx, generated.RevokeAbilityParams{RevokedBy: actor, UserID: target, Ability: ability}); err != nil {
				return err
			}
		}
	}
	for _, ability := range want {
		if !slices.Contains(current, ability) {
			if err := q.GrantAbility(ctx, generated.GrantAbilityParams{UserID: target, Ability: ability, GrantedBy: actor}); err != nil {
				return err
			}
		}
	}
	return nil
}

type handlers struct {
	pool *pgxpool.Pool
	q    *generated.Queries
}

// Routes registra /v1/admin; o mux já exige login.
func Routes(mux *http.ServeMux, pool *pgxpool.Pool) {
	h := handlers{pool, generated.New(pool)}
	mux.HandleFunc("GET /v1/admin/access/me", h.me)
	mux.HandleFunc("GET /v1/admin/users", Require(h.q, Users, Read, h.users))
	mux.HandleFunc("PUT /v1/admin/users/{id}/block", Require(h.q, Users, Write, h.block))
	mux.HandleFunc("GET /v1/admin/team", Require(h.q, Staff, Read, h.team))
	mux.HandleFunc("PUT /v1/admin/team/{id}", Require(h.q, Staff, Write, h.setTeam))
	mux.HandleFunc("GET /v1/admin/history", Require(h.q, Staff, Read, h.history))
	mux.HandleFunc("POST /v1/admin/history/undo", Require(h.q, Staff, Write, h.undo))
}

// me diz ao site o que a pessoa pode abrir; discentes recebem tudo "none".
func (h handlers) me(w http.ResponseWriter, r *http.Request) {
	id := Actor(r)
	have, err := h.q.ActingAbilities(r.Context(), id)
	if err != nil {
		WriteError(w, err)
		return
	}
	areas := map[Area]Access{}
	for _, area := range []Area{Trilhas, Users, Staff} {
		areas[area] = abilities(have).in(area)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "abilities": append([]string{}, have...), "areas": areas})
}

func queryPage(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	return min(max(page, 1), 100000)
}

func (h handlers) users(w http.ResponseWriter, r *http.Request) {
	page := queryPage(r)
	rows, err := h.q.SearchUsers(r.Context(), generated.SearchUsersParams{Search: r.URL.Query().Get("q"), Off: int32((page - 1) * 20)})
	if err != nil {
		WriteError(w, err)
		return
	}
	total := int64(0)
	if len(rows) > 0 {
		total = rows[0].Total
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": append([]generated.SearchUsersRow{}, rows...), "total": total, "page": page, "limit": 20})
}

func (h handlers) block(w http.ResponseWriter, r *http.Request) {
	id, err := PathID(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	var in struct {
		Blocked *bool  `json:"blocked"`
		Reason  string `json:"reason"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Blocked == nil || utf8.RuneCountInString(in.Reason) > 500 {
		WriteError(w, ErrInvalid)
		return
	}
	ctx, a := r.Context(), Action{Actor: Actor(r), Name: "user.unblock", Entity: "user", ID: id}
	if *in.Blocked {
		a.Name = "user.block"
	} else {
		in.Reason = ""
	}
	err = Change(ctx, h.pool, a, func(q *generated.Queries) error {
		if a.Actor == id {
			return errAdminSelf
		}
		if err := mayTouchUser(ctx, q, a.Actor, id); err != nil {
			return err
		}
		return q.SetUserBlock(ctx, generated.SetUserBlockParams{ID: id, IsBlocked: *in.Blocked, BlockReason: in.Reason})
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"blocked": *in.Blocked})
}

// team lista quem tem algum acesso.
func (h handlers) team(w http.ResponseWriter, r *http.Request) {
	rows, err := h.q.StaffMembers(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": append([]generated.StaffMembersRow{}, rows...)})
}

// setTeam define a lista inteira de acessos de uma pessoa; lista vazia revoga tudo.
func (h handlers) setTeam(w http.ResponseWriter, r *http.Request) {
	id, err := PathID(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	var in struct {
		Abilities []string `json:"abilities"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Abilities == nil ||
		slices.ContainsFunc(in.Abilities, func(a string) bool { return !slices.Contains(allAbilities, a) }) {
		WriteError(w, ErrInvalid)
		return
	}
	slices.Sort(in.Abilities)
	want, actor, ctx := slices.Compact(in.Abilities), Actor(r), r.Context()
	err = Change(ctx, h.pool, Action{Actor: actor, Name: "access.set", Entity: "access", ID: id},
		func(q *generated.Queries) error { return setAbilities(ctx, q, actor, id, want) })
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"abilities": want})
}
