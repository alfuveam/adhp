package docente

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/alfuveam/adhp/backend/controller/staff"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ListaIndex struct {
	TrilhaID        pgtype.UUID `json:"trilha_id"`
	ListaID         pgtype.UUID `json:"lista_id"`
	PosicoesATrocar int16       `json:"posicoes_a_trocar"`
}

func AddLista(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req generated.Listum
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	ctx, actor := r.Context(), staff.Actor(r)
	err := staff.Create(ctx, pool, staff.Action{Actor: actor, Name: "lista.create", Entity: "lista"}, func(q *generated.Queries) (id pgtype.UUID, err error) {
		if _, err = q.LockTrilha(ctx, req.TrilhaID); err != nil {
			return id, err
		}
		position, err := q.UltimaPosicaoLista(ctx, req.TrilhaID)
		if err != nil {
			return id, err
		}
		position++
		lista, err := q.CreateLista(ctx, generated.CreateListaParams{
			Name:            "Lista " + fmt.Sprint(position),
			TrilhaID:        req.TrilhaID,
			OrderIndex:      position,
			CreatedByUserID: actor,
			CreateAt:        now(),
			UpdateAt:        now(),
		})
		return lista.ID, err
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// RemoveLista arquiva: some do site com os exercícios, e o histórico pode trazê-la de volta.
func RemoveLista(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	id, err := staff.PathID(r)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	ctx := r.Context()
	err = staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "lista.delete", Entity: "lista", ID: id}, func(q *generated.Queries) error {
		if _, err := q.GetListaById(ctx, id); err != nil {
			return err
		}
		return q.ArchiveLista(ctx, id)
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func UpdateLista(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req generated.Listum
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	ctx := r.Context()
	err := staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "lista.update", Entity: "lista", ID: req.ID}, func(q *generated.Queries) error {
		lista, err := q.GetListaById(ctx, req.ID)
		if err != nil {
			return err
		}
		_, err = q.UpdateLista(ctx, generated.UpdateListaParams{
			ID:              lista.ID,
			CreatedByUserID: lista.CreatedByUserID,
			TrilhaID:        lista.TrilhaID,
			OrderIndex:      lista.OrderIndex,
			Name:            req.Name,
			Description:     lista.Description,
			UpdateAt:        now(),
		})
		return err
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// UpdateListaIndex troca a lista de lugar com a vizinha.
func UpdateListaIndex(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req ListaIndex
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.PosicoesATrocar == 0 {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	ctx := r.Context()
	err := staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "lista.order", Entity: "ordem_listas", ID: req.TrilhaID}, func(q *generated.Queries) error {
		lista, err := q.GetListaById(ctx, req.ListaID)
		if err != nil {
			return err
		}
		if lista.TrilhaID != req.TrilhaID {
			return staff.ErrInvalid
		}
		outra, err := q.ListaVizinha(ctx, generated.ListaVizinhaParams{TrilhaID: req.TrilhaID, Direcao: int32(req.PosicoesATrocar), Posicao: lista.OrderIndex})
		if err != nil {
			return err
		}
		if err := q.SetListaOrdem(ctx, generated.SetListaOrdemParams{ID: outra.ID, OrderIndex: lista.OrderIndex}); err != nil {
			return err
		}
		return q.SetListaOrdem(ctx, generated.SetListaOrdemParams{ID: lista.ID, OrderIndex: outra.OrderIndex})
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
