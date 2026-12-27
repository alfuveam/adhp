-- name: CreateLista :one
INSERT INTO lista (created_by_user_id, trilha_id, order_index, name, description, create_at, update_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetAllListas :many
SELECT * FROM lista
ORDER BY id;

-- name: GetListaById :one
SELECT * FROM lista l WHERE l.id = $1 AND NOT l.archived
  AND EXISTS (SELECT 1 FROM trilha t WHERE t.id = l.trilha_id AND NOT t.archived);

-- name: LockLista :one
SELECT * FROM lista WHERE id = $1 AND NOT archived FOR UPDATE;

-- name: GetListaByTrilhaId :many
SELECT * FROM lista WHERE trilha_id = $1 AND NOT archived ORDER BY order_index ASC;

-- A lista visível mais próxima antes (direcao < 0) ou depois.
-- name: ListaVizinha :one
SELECT * FROM lista WHERE trilha_id = $1 AND NOT archived
  AND CASE WHEN sqlc.arg(direcao)::int < 0 THEN order_index < sqlc.arg(posicao)::smallint ELSE order_index > sqlc.arg(posicao)::smallint END
ORDER BY abs(order_index - sqlc.arg(posicao)::smallint), id LIMIT 1;

-- Conta as arquivadas: ao voltarem, a posição delas segue livre.
-- name: UltimaPosicaoLista :one
SELECT COALESCE(MAX(order_index), 0)::smallint FROM lista WHERE trilha_id = $1;

-- name: UpdateLista :one
UPDATE lista
SET created_by_user_id = $2, trilha_id = $3, order_index = $4, name = $5, description = $6, update_at = $7
WHERE id = $1
RETURNING *;

-- name: ArchiveLista :exec
UPDATE lista SET archived = TRUE, update_at = NOW() WHERE id = $1;

