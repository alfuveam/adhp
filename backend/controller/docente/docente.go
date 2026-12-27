package docente

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/alfuveam/adhp/backend/controller/staff"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/models"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func now() pgtype.Timestamp { return pgtype.Timestamp{Time: time.Now(), Valid: true} }

func AddTrilha(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req generated.Trilha
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	ctx, actor := r.Context(), staff.Actor(r)
	err := staff.Create(ctx, pool, staff.Action{Actor: actor, Name: "trilha.create", Entity: "trilha"}, func(q *generated.Queries) (pgtype.UUID, error) {
		trilha, err := q.CreateTrilha(ctx, generated.CreateTrilhaParams{
			Name:            req.Name,
			CreatedByUserID: actor,
			TipoDaLinguagem: req.TipoDaLinguagem,
			CreateAt:        now(),
			UpdateAt:        now(),
		})
		return trilha.ID, err
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func UpdateTrilha(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req generated.UpdateTrilhaParams
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	ctx := r.Context()
	err := staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "trilha.update", Entity: "trilha", ID: req.ID}, func(q *generated.Queries) error {
		trilha, err := q.GetTrilhaById(ctx, req.ID)
		if err != nil {
			return err
		}
		_, err = q.UpdateTrilha(ctx, generated.UpdateTrilhaParams{
			ID:              trilha.ID,
			CreatedByUserID: trilha.CreatedByUserID,
			Name:            req.Name,
			Description:     trilha.Description,
			TipoDaLinguagem: req.TipoDaLinguagem,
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

// RemoveTrilha arquiva: some do site com as listas, e o histórico pode trazê-la de volta.
func RemoveTrilha(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	id, err := staff.PathID(r)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	ctx := r.Context()
	err = staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "trilha.delete", Entity: "trilha", ID: id}, func(q *generated.Queries) error {
		if _, err := q.GetTrilhaById(ctx, id); err != nil {
			return err
		}
		return q.ArchiveTrilha(ctx, id)
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func GetTrilhasListasExercicios(w http.ResponseWriter, r *http.Request, q *generated.Queries) {
	trilhas, err := q.GetAllTrilhas(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"error": err.Error(),
		})
		return
	}

	var trilhasDashboard []models.TrilhaDashboard

	for _, trilha := range trilhas {
		listas, err := q.GetListaByTrilhaId(r.Context(), trilha.ID)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{
				"error": err.Error(),
			})
			return
		}

		var listasDashboard []models.ListaDashboard

		for _, lista := range listas {
			exercicios, err := q.GetExerciciosBaseByListaId(r.Context(), lista.ID)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{
					"error": err.Error(),
				})
				return
			}

			var exerciciosDashboard []models.ExercicioDashboard

			for indexExerc, exercicio := range exercicios {
				exerciciosDashboard = append(exerciciosDashboard, models.ExercicioDashboard{
					Key: string(rune(indexExerc)),
					Data: models.ExercicioData{
						Name: exercicio.Titulo,
						Id:   exercicio.ID.String(),
					},
				})
			}

			listasDashboard = append(listasDashboard, models.ListaDashboard{
				Name:       lista.Name,
				Id:         lista.ID.String(),
				Exercicios: exerciciosDashboard,
			})
		}

		trilhasDashboard = append(trilhasDashboard, models.TrilhaDashboard{
			Name:            trilha.Name,
			Id:              trilha.ID.String(),
			TipoDaLinguagem: trilha.TipoDaLinguagem,

			Listas: listasDashboard,
		})
	}
	json.NewEncoder(w).Encode(trilhasDashboard)
}

func GetTrilhaById(w http.ResponseWriter, r *http.Request, q *generated.Queries) {
	var uuidTrilha pgtype.UUID
	uuidTrilha.Scan(r.PathValue("id"))

	trilha, err := q.GetTrilhaById(r.Context(), uuidTrilha)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"error": err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(trilha)
}
