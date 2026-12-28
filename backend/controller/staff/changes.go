package staff

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/alfuveam/adhp/backend/generated"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Histórico do que a equipe altera (staff_changes) e como se desfaz. Cada alteração guarda os campos que mudaram,
// antes e depois, na mesma transação. Desfazer só devolve o valor antigo enquanto o atual ainda é o que a alteração
// deixou: se alguém mudou depois, responde change_conflict e não toca em nada.

type fields map[string]json.RawMessage

// snapshot lê os campos registrados e trava a linha até o fim da transação.
func snapshot(ctx context.Context, q *generated.Queries, entity string, id pgtype.UUID) (now fields, label string, err error) {
	var data []byte
	switch entity {
	case "access":
		user, err := q.GetUserById(ctx, id)
		if err != nil {
			return nil, "", err
		}
		have, err := q.ActiveAbilities(ctx, id)
		if err != nil {
			return nil, "", err
		}
		list, err := json.Marshal(append([]string{}, have...))
		return fields{"abilities": list}, user.Completename, err
	case "user":
		row, e := q.SnapshotUser(ctx, id)
		data, label, err = row.Data, row.Label, e
	case "trilha":
		row, e := q.SnapshotTrilha(ctx, id)
		data, label, err = row.Data, row.Label, e
	case "lista":
		row, e := q.SnapshotLista(ctx, id)
		data, label, err = row.Data, row.Label, e
	case "exercicio": // com os feedbacks
		row, e := q.SnapshotExercicio(ctx, id)
		data, label, err = row.Data, row.Label, e
	case "ordem_listas": // id da trilha
		row, e := q.SnapshotOrdemListas(ctx, id)
		data, label, err = row.Data, row.Label, e
	case "ordem_exercicios": // id da lista
		row, e := q.SnapshotOrdemExercicios(ctx, id)
		data, label, err = row.Data, row.Label, e
	default:
		err = fmt.Errorf("history: unknown entity %q", entity)
	}
	if err != nil {
		return nil, "", err
	}
	return now, label, json.Unmarshal(data, &now)
}

// restore grava want, que são os campos atuais com os antigos por cima.
func restore(ctx context.Context, q *generated.Queries, actor pgtype.UUID, entity string, id pgtype.UUID, want fields) error {
	if entity == "ordem_listas" || entity == "ordem_exercicios" {
		for key, value := range want {
			var item pgtype.UUID
			var pos int16
			if err := errors.Join(item.Scan(key), json.Unmarshal(value, &pos)); err != nil {
				return err
			}
			var err error
			if entity == "ordem_listas" {
				err = q.SetListaOrdem(ctx, generated.SetListaOrdemParams{ID: item, OrderIndex: pos})
			} else {
				err = q.SetExercicioOrdem(ctx, generated.SetExercicioOrdemParams{ID: item, OrderIndex: pos})
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	data, err := json.Marshal(want)
	if err != nil {
		return err
	}
	var v struct {
		Abilities   []string `json:"abilities"`
		IsBlocked   bool     `json:"is_blocked"`
		Reason      string   `json:"block_reason"`
		Name        string   `json:"name"`
		Linguagem   int16    `json:"tipo_da_linguagem"`
		Titulo      string   `json:"titulo"`
		CodigoBase  string   `json:"codigo_base"`
		CodigoTeste string   `json:"codigo_teste"`
		Archived    bool     `json:"archived"`
		Feedbacks   []struct {
			ID        pgtype.UUID `json:"id"`
			Descricao string      `json:"descricao"`
		} `json:"feedbacks"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	switch entity {
	case "access":
		return setAbilities(ctx, q, actor, id, v.Abilities)
	case "user":
		return q.SetUserBlock(ctx, generated.SetUserBlockParams{ID: id, IsBlocked: v.IsBlocked, BlockReason: v.Reason})
	case "trilha":
		return q.RestoreTrilha(ctx, generated.RestoreTrilhaParams{ID: id, Name: v.Name, TipoDaLinguagem: v.Linguagem, Archived: v.Archived})
	case "lista":
		return q.RestoreLista(ctx, generated.RestoreListaParams{ID: id, Name: v.Name, Archived: v.Archived})
	}
	if err := q.RestoreExercicio(ctx, generated.RestoreExercicioParams{ID: id, Titulo: v.Titulo, CodigoBase: v.CodigoBase,
		CodigoTeste: v.CodigoTeste, Archived: v.Archived}); err != nil {
		return err
	}
	ids := []pgtype.UUID{}
	for _, f := range v.Feedbacks {
		ids = append(ids, f.ID)
		if _, err := q.UpdateFeedbackDescricaoById(ctx, generated.UpdateFeedbackDescricaoByIdParams{ID: f.ID, Descricao: f.Descricao,
			UpdateAt: pgtype.Timestamp{Time: time.Now(), Valid: true}, ExerciciosBaseID: id}); err != nil {
			return err
		}
	}
	return q.KeepOnlyFeedbacks(ctx, generated.KeepOnlyFeedbacksParams{ExerciciosBaseID: id, Ids: ids})
}

// sameJSON compara valores sem ligar para espaços e escapes.
func sameJSON(x, y json.RawMessage) bool {
	var a, b any
	if json.Unmarshal(x, &a) != nil || json.Unmarshal(y, &b) != nil {
		return bytes.Equal(x, y)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

// Action é uma ação da equipe a registrar.
type Action struct {
	Actor  pgtype.UUID
	Name   string // "trilha.update", "user.block"...
	Entity string // ver snapshot
	ID     pgtype.UUID

	final     bool // não pode ser desfeita
	undoOf    pgtype.Int8
	recorded  int64 // preenchido por record
	actorName string
}

// staffLog é JSON seja qual for o formato dos outros logs: o Grafana lê estas linhas por campo.
var staffLog = slog.New(slog.NewJSONHandler(os.Stdout, nil))

// log diz quem fez o quê em qual linha, nunca os valores. Só depois do commit.
func (a *Action) log() {
	if a.recorded != 0 {
		staffLog.Info("admin action", "event", "admin_action", "actor", a.actorName, "actor_id", a.Actor.String(), "action", a.Name,
			"entity", a.Entity, "entity_id", a.ID.String(), "change_id", a.recorded)
	}
}

func (a *Action) record(ctx context.Context, q *generated.Queries, label string, before, after fields) error {
	b, err := json.Marshal(before)
	if err != nil {
		return err
	}
	c, err := json.Marshal(after)
	if err != nil {
		return err
	}
	row, err := q.InsertStaffChange(ctx, generated.InsertStaffChangeParams{ActorID: a.Actor, Action: a.Name, Entity: a.Entity, EntityID: a.ID,
		Label: label, BeforeData: b, AfterData: c, CanUndo: !a.final, UndoOf: a.undoOf})
	a.recorded, a.actorName = row.ID, row.ActorName
	return err
}

// Change executa fn numa transação e registra o que ela mudou na linha. Nada mudou, nada registrado.
func Change(ctx context.Context, pool *pgxpool.Pool, a Action, fn func(q *generated.Queries) error) error {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := generated.New(tx)
		if a.Entity == "access" || a.Entity == "user" { // antes da linha, na mesma ordem de undoChange
			if err := q.LockStaffAccess(ctx); err != nil {
				return err
			}
		}
		before, _, err := snapshot(ctx, q, a.Entity, a.ID)
		if err != nil {
			return err
		}
		if err := fn(q); err != nil {
			return err
		}
		after, label, err := snapshot(ctx, q, a.Entity, a.ID)
		if err != nil {
			return err
		}
		old, now := fields{}, fields{}
		for k := range before {
			if !sameJSON(before[k], after[k]) {
				old[k], now[k] = before[k], after[k]
			}
		}
		if len(old) == 0 {
			return nil
		}
		return a.record(ctx, q, label, old, now)
	})
	if err == nil {
		a.log()
	}
	return err
}

// Create executa fn, que cria a linha e devolve o id. Desfazer uma criação arquiva.
func Create(ctx context.Context, pool *pgxpool.Pool, a Action, fn func(q *generated.Queries) (pgtype.UUID, error)) error {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
		q := generated.New(tx)
		if a.ID, err = fn(q); err != nil {
			return err
		}
		_, label, err := snapshot(ctx, q, a.Entity, a.ID)
		if err != nil {
			return err
		}
		return a.record(ctx, q, label, fields{"archived": json.RawMessage("true")}, fields{"archived": json.RawMessage("false")})
	})
	if err == nil {
		a.log()
	}
	return err
}

var errConflict = Error{http.StatusConflict, "change_conflict"}

// undoChange desfaz uma alteração na sua própria transação. Desfazer um "desfazer" põe a primeira em vigor de novo.
func undoChange(ctx context.Context, pool *pgxpool.Pool, actor pgtype.UUID, id int64) error {
	var done Action
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := generated.New(tx)
		if err := q.LockStaffAccess(ctx); err != nil {
			return err
		}
		mine, err := q.ActingAbilities(ctx, actor)
		if err != nil {
			return err
		}
		if !abilities(mine).leads() {
			return errForbidden
		}
		ch, err := q.LockStaffChange(ctx, id)
		switch {
		case err != nil:
			return err
		case !ch.CanUndo:
			return Error{http.StatusConflict, "change_not_undoable"}
		case ch.UndoneAt.Valid:
			return Error{http.StatusConflict, "change_already_undone"}
		}
		done = Action{Actor: actor, Name: "undo", Entity: ch.Entity, ID: ch.EntityID, undoOf: pgtype.Int8{Int64: ch.ID, Valid: true}}
		if ch.UndoOf.Valid {
			// A primeira alteração volta a valer e pode ser desfeita de novo; duas linhas para o mesmo efeito o aplicariam duas vezes.
			done.Name, done.final = "redo", true
		}
		if ch.Entity == "user" {
			if err := mayTouchUser(ctx, q, actor, ch.EntityID); err != nil {
				return err
			}
		}
		var before, after fields
		if err := errors.Join(json.Unmarshal(ch.BeforeData, &before), json.Unmarshal(ch.AfterData, &after)); err != nil {
			return err
		}
		now, label, err := snapshot(ctx, q, ch.Entity, ch.EntityID)
		if err != nil {
			return err
		}
		for k := range before {
			if !sameJSON(now[k], after[k]) {
				return errConflict
			}
		}
		maps.Copy(now, before)
		if err := restore(ctx, q, actor, ch.Entity, ch.EntityID, now); err != nil {
			return err
		}
		if err := done.record(ctx, q, label, after, before); err != nil {
			return err
		}
		if err := q.SetStaffChangeUndone(ctx, generated.SetStaffChangeUndoneParams{ID: ch.ID, UndoneBy: actor}); err != nil {
			return err
		}
		if ch.UndoOf.Valid {
			return q.ClearStaffChangeUndone(ctx, ch.UndoOf.Int64)
		}
		return nil
	})
	if err == nil {
		done.log()
	}
	return err
}

func parsePeriod(from, to string) (f, t pgtype.Timestamptz, err error) {
	for _, p := range []struct {
		in  string
		out *pgtype.Timestamptz
	}{{from, &f}, {to, &t}} {
		if p.in == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, p.in)
		if err != nil {
			return f, t, ErrInvalid
		}
		*p.out = pgtype.Timestamptz{Time: at, Valid: true}
	}
	return f, t, nil
}

// history lista as alterações, da mais nova para a mais antiga; ?actor=, ?from= e ?to= (RFC 3339) filtram.
func (h handlers) history(w http.ResponseWriter, r *http.Request) {
	page, query := queryPage(r), r.URL.Query()
	p := generated.ListStaffChangesParams{Off: int32((page - 1) * 20)}
	var err error
	if p.FromAt, p.ToAt, err = parsePeriod(query.Get("from"), query.Get("to")); err != nil {
		WriteError(w, err)
		return
	}
	if v := query.Get("actor"); v != "" && p.Actor.Scan(v) != nil {
		WriteError(w, ErrInvalid)
		return
	}
	rows, err := h.q.ListStaffChanges(r.Context(), p)
	if err != nil {
		WriteError(w, err)
		return
	}
	items, total := []map[string]any{}, int64(0)
	for _, ch := range rows {
		total = ch.Total
		items = append(items, map[string]any{"id": ch.ID, "actor_id": ch.ActorID, "actor_name": ch.ActorName, "action": ch.Action, "entity": ch.Entity,
			"label": ch.Label, "before": json.RawMessage(ch.BeforeData), "after": json.RawMessage(ch.AfterData), "can_undo": ch.CanUndo,
			"undone_at": ch.UndoneAt, "undone_by_name": ch.UndoneByName, "created_at": ch.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "limit": 20})
}

// maxUndo é quantas alterações um pedido desfaz; a resposta avisa quando sobra.
const maxUndo = 300

type undoFailure struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}

// undo desfaz as alterações de ids, ou tudo o que uma pessoa fez num período. Da mais nova para a mais antiga, cada
// uma por si: o que conflita é informado e fica como está, o resto é desfeito.
func (h handlers) undo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs   []int64 `json:"ids"`
		Actor string  `json:"actor"`
		From  string  `json:"from"`
		To    string  `json:"to"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.IDs) > maxUndo {
		WriteError(w, ErrInvalid)
		return
	}
	ctx, me := r.Context(), Actor(r)
	undone, failed, more := 0, []undoFailure{}, false
	// try diz se deve continuar: um problema do servidor interrompe.
	try := func(id int64) bool {
		err := undoChange(ctx, h.pool, me, id)
		if err == nil {
			undone++
			return true
		}
		code := "change_failed"
		var known Error
		if errors.As(err, &known) {
			code = known.code
		} else if errors.Is(err, pgx.ErrNoRows) { // a linha não existe mais
			code = errConflict.code
		} else {
			log.Printf("staff: undoing change %d: %v", id, err)
		}
		failed = append(failed, undoFailure{id, code})
		return code != "change_failed"
	}
	if len(in.IDs) > 0 {
		slices.Sort(in.IDs)
		ids := slices.Compact(in.IDs)
		slices.Reverse(ids)
		for _, id := range ids {
			if !try(id) {
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"undone": undone, "failed": failed, "more": false})
		return
	}
	var actor pgtype.UUID
	if in.Actor == "" || actor.Scan(in.Actor) != nil {
		WriteError(w, ErrInvalid)
		return
	}
	from, to, err := parsePeriod(in.From, in.To)
	if err != nil {
		WriteError(w, err)
		return
	}
	// Só o que existe agora: o que esta execução desfaz não entra no período.
	next, err := h.q.LastStaffChange(ctx)
	if err != nil {
		WriteError(w, err)
		return
	}
	if next < math.MaxInt64 {
		next++
	}
	for n := 0; ; n++ {
		next, err = h.q.NextStaffChangeToUndo(ctx, generated.NextStaffChangeToUndoParams{Actor: actor, BeforeID: next, FromAt: from, ToAt: to})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			WriteError(w, err)
			return
		}
		if n == maxUndo {
			more = true
			break
		}
		if !try(next) {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"undone": undone, "failed": failed, "more": more})
}
