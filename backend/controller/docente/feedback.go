package docente

import (
	"net/http"

	"github.com/alfuveam/adhp/backend/controller/staff"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RemoveFeedback arquiva a dica; no histórico é uma alteração do exercício.
func RemoveFeedback(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	id, err := staff.PathID(r)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	ctx := r.Context()
	feedback, err := generated.New(pool).GetFeedbackById(ctx, id)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	err = staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "feedback.delete", Entity: "exercicio", ID: feedback.ExerciciosBaseID},
		func(q *generated.Queries) error { return q.ArchiveFeedback(ctx, id) })
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
