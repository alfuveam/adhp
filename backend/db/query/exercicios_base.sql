-- name: CreateExerciciosBase :one
INSERT INTO exercicios_base (created_by_user_id, lista_id, order_index, titulo, codigo_base, codigo_teste, create_at, update_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetAllExerciciosBase :many
SELECT * FROM exercicios_base
ORDER BY id;

-- name: GetExerciciosBaseById :one
SELECT * FROM exercicios_base e WHERE e.id = $1 AND NOT e.archived
  AND EXISTS (SELECT 1 FROM lista l JOIN trilha t ON t.id = l.trilha_id WHERE l.id = e.lista_id AND NOT l.archived AND NOT t.archived);

-- name: GetExerciciosBaseByListaId :many
SELECT * FROM exercicios_base e WHERE e.lista_id = $1 AND NOT e.archived
  AND EXISTS (SELECT 1 FROM lista l JOIN trilha t ON t.id = l.trilha_id WHERE l.id = e.lista_id AND NOT l.archived AND NOT t.archived)
ORDER BY e.order_index ASC;

-- O exercício visível mais próximo antes (direcao < 0) ou depois.
-- name: ExercicioVizinho :one
SELECT * FROM exercicios_base WHERE lista_id = $1 AND NOT archived
  AND CASE WHEN sqlc.arg(direcao)::int < 0 THEN order_index < sqlc.arg(posicao)::smallint ELSE order_index > sqlc.arg(posicao)::smallint END
ORDER BY abs(order_index - sqlc.arg(posicao)::smallint), id LIMIT 1;

-- Conta os arquivados: ao voltarem, a posição deles segue livre.
-- name: UltimaPosicaoExercicio :one
SELECT COALESCE(MAX(order_index), 0)::smallint FROM exercicios_base WHERE lista_id = $1;

-- name: UpdateExerciciosBase :one
UPDATE exercicios_base
SET created_by_user_id = $2, lista_id = $3, order_index = $4, titulo = $5, codigo_base = $6, codigo_teste = $7, update_at = $8
WHERE id = $1
RETURNING *;

-- name: ArchiveExercicio :exec
UPDATE exercicios_base SET archived = TRUE, update_at = NOW() WHERE id = $1;

