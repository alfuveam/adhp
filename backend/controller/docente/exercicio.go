package docente

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/controller/staff"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/types"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FeedbackHandler struct {
	Descricao string `json:"descricao"`
}

type ExercicioAdd struct {
	Titulo          string            `json:"titulo"`
	ListaId         string            `json:"lista_id"`
	OrderIndex      int               `json:"order_index"`
	CodigoBase      string            `json:"codigo_base"`
	CodigoTeste     string            `json:"codigo_teste"`
	FeedbackHandler []FeedbackHandler `json:"feedbacks"`
}

type FeedbackManipulador struct {
	Id        string `json:"id"`
	Descricao string `json:"descricao"`
}

type ExercicioManipulador struct {
	Id              pgtype.UUID           `json:"id"`
	Titulo          string                `json:"titulo"`
	ListaId         string                `json:"lista_id"`
	OrderIndex      int                   `json:"order_index"`
	CodigoBase      string                `json:"codigo_base"`
	CodigoTeste     string                `json:"codigo_teste"`
	FeedbackHandler []FeedbackManipulador `json:"feedbacks"`
}

type UnitTestHandler struct {
	SourceFromUser  string `json:"source_from_user"`
	SourceUnitTeste string `json:"source_unit_teste"`
	Lista           string `json:"lista"`
	Exercicio       string `json:"exercicio"`
	Usuario         string `json:"usuario"`
}

type ResponseData struct {
	Success bool   `json:"success"`
	Output  string `json:"output"`
	Error   string `json:"error"`
}

type UnitTestResponse struct {
	OutPutFromUser  ResponseData `json:"out_put_from_user"`
	OutPutUnitTeste ResponseData `json:"out_put_unit_teste"`
}

type ExercicioIndex struct {
	ListaID         pgtype.UUID `json:"lista_id"`
	ExercicioID     pgtype.UUID `json:"exercicio_id"`
	PosicoesATrocar int16       `json:"posicoes_a_trocar"`
}

type CodeHandlerMetricas struct {
	CreatedByUserId  pgtype.UUID `json:"created_by_user_id"`
	TrilhaId         pgtype.UUID `json:"trilha_id"`
	ListaId          pgtype.UUID `json:"lista_id"`
	ExerciciosBaseId pgtype.UUID `json:"exercicios_base_id"`
	LinguagemTipo    int16       `json:"linguagem_tipo"`
}

type DocenteController interface {
	OnRunTestCode(unitTHandler UnitTestHandler, codeHandler CodeHandlerMetricas, q *generated.Queries) UnitTestResponse
}

func OnRunTestCode(unitTHandler UnitTestHandler, codeHandler CodeHandlerMetricas, q *generated.Queries) UnitTestResponse {
	q.CreateCodeHandlerMetricas(context.Background(), generated.CreateCodeHandlerMetricasParams{
		CreatedByUserID:  codeHandler.CreatedByUserId,
		TrilhaID:         codeHandler.TrilhaId,
		ListaID:          codeHandler.ListaId,
		ExerciciosBaseID: codeHandler.ExerciciosBaseId,
		HorarioAt:        pgtype.Timestamp{Time: time.Now(), Valid: true},
		Tipo:             types.MetricasInicio,
		Linguagem:        codeHandler.LinguagemTipo,
	})

	lan := "golang"
	if codeHandler.LinguagemTipo == 2 {
		lan = "python"
	}

	reqBodyCodeHandler, _ := json.Marshal(unitTHandler)
	reqCodeHandler, _ := http.NewRequest("POST", config.CodeHandlerApiUrl+"/api/v1/run-test-"+lan, bytes.NewBuffer(reqBodyCodeHandler))
	reqCodeHandler.Header.Add("accept", "application/json")
	reqCodeHandler.Header.Add("Content-Type", "application/json")
	reqCodeHandler.Header.Add("X-Auth-Token", config.CodeHandlerKey)

	resCodeHandler, _ := http.DefaultClient.Do(reqCodeHandler)

	body, _ := io.ReadAll(resCodeHandler.Body)
	defer resCodeHandler.Body.Close()

	var testResponse UnitTestResponse
	err := json.Unmarshal(body, &testResponse)
	if err != nil {
		q.CreateCodeHandlerMetricas(context.Background(), generated.CreateCodeHandlerMetricasParams{
			CreatedByUserID:  codeHandler.CreatedByUserId,
			TrilhaID:         codeHandler.TrilhaId,
			ListaID:          codeHandler.ListaId,
			ExerciciosBaseID: codeHandler.ExerciciosBaseId,
			HorarioAt:        pgtype.Timestamp{Time: time.Now(), Valid: true},
			Tipo:             types.MetricasTentou,
			Linguagem:        codeHandler.LinguagemTipo,
		})

		return UnitTestResponse{}
	}

	if resCodeHandler.StatusCode != 200 {
		q.CreateCodeHandlerMetricas(context.Background(), generated.CreateCodeHandlerMetricasParams{
			CreatedByUserID:  codeHandler.CreatedByUserId,
			TrilhaID:         codeHandler.TrilhaId,
			ListaID:          codeHandler.ListaId,
			ExerciciosBaseID: codeHandler.ExerciciosBaseId,
			HorarioAt:        pgtype.Timestamp{Time: time.Now(), Valid: true},
			Tipo:             types.MetricasTentou,
			Linguagem:        codeHandler.LinguagemTipo,
		})

		return testResponse
	}

	q.CreateCodeHandlerMetricas(context.Background(), generated.CreateCodeHandlerMetricasParams{
		CreatedByUserID:  codeHandler.CreatedByUserId,
		TrilhaID:         codeHandler.TrilhaId,
		ListaID:          codeHandler.ListaId,
		ExerciciosBaseID: codeHandler.ExerciciosBaseId,
		HorarioAt:        pgtype.Timestamp{Time: time.Now(), Valid: true},
		Tipo:             types.MetricasRodou,
		Linguagem:        codeHandler.LinguagemTipo,
	})

	return testResponse
}

func AddExercicio(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req ExercicioAdd
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	var uuidLista pgtype.UUID
	uuidLista.Scan(req.ListaId)
	// Fechar a página durante os testes não impede a gravação.
	ctx, actor, queries := context.WithoutCancel(r.Context()), staff.Actor(r), generated.New(pool)
	lista, err := queries.GetListaById(ctx, uuidLista)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	trilha, err := queries.GetTrilhaById(ctx, lista.TrilhaID)
	if err != nil {
		staff.WriteError(w, err)
		return
	}

	// Os testes rodam antes da transação: podem demorar.
	testResponse := OnRunTestCode(UnitTestHandler{
		SourceFromUser:  req.CodigoBase,
		SourceUnitTeste: req.CodigoTeste,
		Lista:           req.ListaId,
		Exercicio:       "exercicio_novo", //	warning
		Usuario:         actor.String(),
	}, CodeHandlerMetricas{
		CreatedByUserId:  actor,
		TrilhaId:         trilha.ID,
		ListaId:          uuidLista,
		ExerciciosBaseId: pgtype.UUID{},
		LinguagemTipo:    trilha.TipoDaLinguagem,
	}, queries)
	if !testResponse.OutPutFromUser.Success && !testResponse.OutPutUnitTeste.Success {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(testResponse)
		return
	}

	err = staff.Create(ctx, pool, staff.Action{Actor: actor, Name: "exercicio.create", Entity: "exercicio"}, func(q *generated.Queries) (id pgtype.UUID, err error) {
		if _, err = q.LockLista(ctx, uuidLista); err != nil {
			return id, err
		}
		position, err := q.UltimaPosicaoExercicio(ctx, uuidLista)
		if err != nil {
			return id, err
		}
		exercicio, err := q.CreateExerciciosBase(ctx, generated.CreateExerciciosBaseParams{
			CreatedByUserID: actor,
			ListaID:         uuidLista,
			OrderIndex:      position + 1,
			Titulo:          req.Titulo,
			CodigoBase:      req.CodigoBase,
			CodigoTeste:     req.CodigoTeste,
			CreateAt:        now(),
			UpdateAt:        now(),
		})
		if err != nil {
			return id, err
		}
		for _, feedback := range req.FeedbackHandler {
			if err = createFeedback(ctx, q, actor, exercicio.ID, feedback.Descricao); err != nil {
				return id, err
			}
		}
		return exercicio.ID, nil
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(testResponse)
}

func createFeedback(ctx context.Context, q *generated.Queries, actor, exercicio pgtype.UUID, descricao string) error {
	_, err := q.CreateFeedback(ctx, generated.CreateFeedbackParams{
		CreatedByUserID:  actor,
		ExerciciosBaseID: exercicio,
		Descricao:        descricao,
		CreateAt:         now(),
		UpdateAt:         now(),
	})
	return err
}

// RemoverExercicio arquiva: o progresso dos discentes fica guardado, e o histórico pode trazê-lo de volta.
func RemoverExercicio(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	id, err := staff.PathID(r)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	ctx := r.Context()
	err = staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "exercicio.delete", Entity: "exercicio", ID: id}, func(q *generated.Queries) error {
		if _, err := q.GetExerciciosBaseById(ctx, id); err != nil {
			return err
		}
		return q.ArchiveExercicio(ctx, id)
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func AtualizarExercicio(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req ExercicioManipulador
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	// Fechar a página durante os testes não impede a gravação.
	ctx, actor, queries := context.WithoutCancel(r.Context()), staff.Actor(r), generated.New(pool)
	exercicio, err := queries.GetExerciciosBaseById(ctx, req.Id)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	lista, err := queries.GetListaById(ctx, exercicio.ListaID)
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	trilha, err := queries.GetTrilhaById(ctx, lista.TrilhaID)
	if err != nil {
		staff.WriteError(w, err)
		return
	}

	testResponse := OnRunTestCode(UnitTestHandler{
		SourceFromUser:  req.CodigoBase,
		SourceUnitTeste: req.CodigoTeste,
		Lista:           exercicio.ListaID.String(),
		Exercicio:       exercicio.ID.String(),
		Usuario:         actor.String(),
	}, CodeHandlerMetricas{
		CreatedByUserId:  actor,
		TrilhaId:         trilha.ID,
		ListaId:          lista.ID,
		ExerciciosBaseId: exercicio.ID,
		LinguagemTipo:    trilha.TipoDaLinguagem,
	}, queries)
	if !testResponse.OutPutFromUser.Success && !testResponse.OutPutUnitTeste.Success {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(testResponse)
		return
	}

	err = staff.Change(ctx, pool, staff.Action{Actor: actor, Name: "exercicio.update", Entity: "exercicio", ID: req.Id}, func(q *generated.Queries) error {
		// De novo, agora com a linha travada: a ordem pode ter mudado durante os testes.
		exercicio, err := q.GetExerciciosBaseById(ctx, req.Id)
		if err != nil {
			return err
		}
		if _, err = q.UpdateExerciciosBase(ctx, generated.UpdateExerciciosBaseParams{
			ID:              exercicio.ID,
			CreatedByUserID: exercicio.CreatedByUserID,
			ListaID:         exercicio.ListaID,
			OrderIndex:      exercicio.OrderIndex,
			Titulo:          req.Titulo,
			CodigoBase:      req.CodigoBase,
			CodigoTeste:     req.CodigoTeste,
			UpdateAt:        now(),
		}); err != nil {
			return err
		}
		for _, feedback := range req.FeedbackHandler {
			if feedback.Id == "0" {
				if err = createFeedback(ctx, q, actor, exercicio.ID, feedback.Descricao); err != nil {
					return err
				}
				continue
			}
			var uuidFeedback pgtype.UUID
			uuidFeedback.Scan(feedback.Id)
			if _, err = q.UpdateFeedbackDescricaoById(ctx, generated.UpdateFeedbackDescricaoByIdParams{
				ID:               uuidFeedback,
				Descricao:        feedback.Descricao,
				UpdateAt:         now(),
				ExerciciosBaseID: exercicio.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(testResponse)
}

func GetExercicio(w http.ResponseWriter, r *http.Request, q *generated.Queries) {
	var uuidExercicioId pgtype.UUID
	uuidExercicioId.Scan(r.PathValue("id"))

	exercicio, err := q.GetExerciciosBaseById(r.Context(), uuidExercicioId)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"error": err.Error(),
		})
		return
	}

	feedback, _ := q.GetFeedbackByExerciciosBaseId(r.Context(), uuidExercicioId)

	var feedbackManipulador []FeedbackManipulador
	for _, item := range feedback {
		feedbackAtualizarR := FeedbackManipulador{
			Id:        item.ID.String(),
			Descricao: item.Descricao,
		}

		feedbackManipulador = append(feedbackManipulador, feedbackAtualizarR)
	}

	exercicioManipulador := ExercicioManipulador{
		Id:              exercicio.ID,
		Titulo:          exercicio.Titulo,
		CodigoBase:      exercicio.CodigoBase,
		CodigoTeste:     exercicio.CodigoTeste,
		FeedbackHandler: feedbackManipulador,
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(exercicioManipulador)
}

// UpdateExercicioIndex troca o exercício de lugar com o vizinho.
func UpdateExercicioIndex(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var req ExercicioIndex
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.PosicoesATrocar == 0 {
		staff.WriteError(w, staff.ErrInvalid)
		return
	}
	ctx := r.Context()
	err := staff.Change(ctx, pool, staff.Action{Actor: staff.Actor(r), Name: "exercicio.order", Entity: "ordem_exercicios", ID: req.ListaID}, func(q *generated.Queries) error {
		exercicio, err := q.GetExerciciosBaseById(ctx, req.ExercicioID)
		if err != nil {
			return err
		}
		if exercicio.ListaID != req.ListaID {
			return staff.ErrInvalid
		}
		outro, err := q.ExercicioVizinho(ctx, generated.ExercicioVizinhoParams{ListaID: req.ListaID, Direcao: int32(req.PosicoesATrocar), Posicao: exercicio.OrderIndex})
		if err != nil {
			return err
		}
		if err := q.SetExercicioOrdem(ctx, generated.SetExercicioOrdemParams{ID: outro.ID, OrderIndex: exercicio.OrderIndex}); err != nil {
			return err
		}
		return q.SetExercicioOrdem(ctx, generated.SetExercicioOrdemParams{ID: exercicio.ID, OrderIndex: outro.OrderIndex})
	})
	if err != nil {
		staff.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
