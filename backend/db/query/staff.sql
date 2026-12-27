-- name: LockStaffAccess :exec
SELECT pg_advisory_xact_lock(727403);

-- name: ActiveAbilities :many
SELECT ability FROM user_access WHERE user_id = $1 AND revoked_at IS NULL ORDER BY ability;

-- Quem está bloqueado não tem acesso nenhum.
-- name: ActingAbilities :many
SELECT a.ability FROM user_access a JOIN users u ON u.id = a.user_id
WHERE a.user_id = $1 AND a.revoked_at IS NULL AND NOT u.is_blocked
ORDER BY a.ability;

-- name: GrantAbility :exec
INSERT INTO user_access (user_id, ability, granted_by) VALUES ($1, $2, $3);

-- name: RevokeAbility :exec
UPDATE user_access SET revoked_at = NOW(), revoked_by = $1 WHERE user_id = $2 AND ability = $3 AND revoked_at IS NULL;

-- name: StaffMembers :many
SELECT u.id, u.completename AS name, u.email, array_agg(a.ability::text ORDER BY a.ability)::text[] AS abilities, MIN(a.granted_at)::timestamptz AS since,
  (SELECT COUNT(*) FROM staff_changes c WHERE c.actor_id = u.id AND c.can_undo AND c.undone_at IS NULL) AS changes
FROM user_access a JOIN users u ON u.id = a.user_id
WHERE a.revoked_at IS NULL
GROUP BY u.id ORDER BY u.completename;

-- name: SearchUsers :many
SELECT u.id, u.completename AS name, u.email, u.createat, u.is_blocked, u.block_reason,
  ARRAY(SELECT a.ability::text FROM user_access a WHERE a.user_id = u.id AND a.revoked_at IS NULL ORDER BY a.ability)::text[] AS abilities,
  COUNT(*) OVER () AS total
FROM users u
WHERE strpos(lower(u.completename || ' ' || u.email), lower(sqlc.arg(search)::text)) > 0
ORDER BY u.completename, u.id LIMIT 20 OFFSET sqlc.arg(off);

-- name: IsUserActive :one
SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND NOT is_blocked);

-- name: SetUserBlock :exec
UPDATE users SET is_blocked = $2, block_reason = $3 WHERE id = $1;

-- Leituras do histórico: os campos que a equipe altera, com a linha travada até o fim da transação.
-- name: SnapshotUser :one
SELECT completename AS label, jsonb_build_object('is_blocked', is_blocked, 'block_reason', block_reason)::jsonb AS data
FROM users WHERE id = $1 FOR UPDATE;

-- name: SnapshotTrilha :one
SELECT name AS label, jsonb_build_object('name', name, 'tipo_da_linguagem', tipo_da_linguagem, 'archived', archived)::jsonb AS data
FROM trilha WHERE id = $1 FOR UPDATE;

-- name: SnapshotLista :one
SELECT name AS label, jsonb_build_object('name', name, 'archived', archived)::jsonb AS data
FROM lista WHERE id = $1 FOR UPDATE;

-- name: SnapshotExercicio :one
SELECT e.titulo AS label, jsonb_build_object('titulo', e.titulo, 'codigo_base', e.codigo_base, 'codigo_teste', e.codigo_teste, 'archived', e.archived,
  'feedbacks', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', f.id, 'descricao', f.descricao) ORDER BY f.create_at, f.id)
    FROM feedback f WHERE f.exercicios_base_id = e.id AND NOT f.archived), '[]'::jsonb))::jsonb AS data
FROM exercicios_base e WHERE e.id = $1 FOR UPDATE;

-- A ordem é um campo por item ({id: posição}): só os itens trocados entram no histórico.
-- name: SnapshotOrdemListas :one
SELECT t.name AS label, COALESCE((SELECT jsonb_object_agg(l.id, l.order_index) FROM lista l WHERE l.trilha_id = t.id), '{}'::jsonb)::jsonb AS data
FROM trilha t WHERE t.id = $1 FOR UPDATE;

-- name: SnapshotOrdemExercicios :one
SELECT l.name AS label, COALESCE((SELECT jsonb_object_agg(e.id, e.order_index) FROM exercicios_base e WHERE e.lista_id = l.id), '{}'::jsonb)::jsonb AS data
FROM lista l WHERE l.id = $1 FOR UPDATE;

-- name: RestoreTrilha :exec
UPDATE trilha SET name = $2, tipo_da_linguagem = $3, archived = $4, update_at = NOW() WHERE id = $1;

-- name: RestoreLista :exec
UPDATE lista SET name = $2, archived = $3, update_at = NOW() WHERE id = $1;

-- name: RestoreExercicio :exec
UPDATE exercicios_base SET titulo = $2, codigo_base = $3, codigo_teste = $4, archived = $5, update_at = NOW() WHERE id = $1;

-- name: KeepOnlyFeedbacks :exec
UPDATE feedback SET archived = NOT (id = ANY(sqlc.arg(ids)::uuid[])) WHERE exercicios_base_id = $1;

-- name: SetListaOrdem :exec
UPDATE lista SET order_index = $2 WHERE id = $1;

-- name: SetExercicioOrdem :exec
UPDATE exercicios_base SET order_index = $2 WHERE id = $1;

-- name: InsertStaffChange :one
INSERT INTO staff_changes (actor_id, actor_name, action, entity, entity_id, label, before_data, after_data, can_undo, undo_of)
SELECT u.id, u.completename, sqlc.arg(action), sqlc.arg(entity), sqlc.arg(entity_id), LEFT(sqlc.arg(label)::text, 255), sqlc.arg(before_data), sqlc.arg(after_data), sqlc.arg(can_undo), sqlc.narg(undo_of)
FROM users u WHERE u.id = sqlc.arg(actor_id)
RETURNING id, actor_name;

-- name: ListStaffChanges :many
SELECT c.*, COALESCE(u.completename, '')::text AS undone_by_name, COUNT(*) OVER () AS total
FROM staff_changes c LEFT JOIN users u ON u.id = c.undone_by
WHERE (sqlc.narg(actor)::uuid IS NULL OR c.actor_id = sqlc.narg(actor)::uuid)
  AND (sqlc.narg(from_at)::timestamptz IS NULL OR c.created_at >= sqlc.narg(from_at)::timestamptz)
  AND (sqlc.narg(to_at)::timestamptz IS NULL OR c.created_at < sqlc.narg(to_at)::timestamptz)
ORDER BY c.id DESC LIMIT 20 OFFSET sqlc.arg(off);

-- name: LockStaffChange :one
SELECT * FROM staff_changes WHERE id = $1 FOR UPDATE;

-- name: NextStaffChangeToUndo :one
SELECT id FROM staff_changes
WHERE actor_id = sqlc.arg(actor)::uuid AND id < sqlc.arg(before_id)::bigint AND can_undo AND undone_at IS NULL
  AND (sqlc.narg(from_at)::timestamptz IS NULL OR created_at >= sqlc.narg(from_at)::timestamptz)
  AND (sqlc.narg(to_at)::timestamptz IS NULL OR created_at < sqlc.narg(to_at)::timestamptz)
ORDER BY id DESC LIMIT 1;

-- name: LastStaffChange :one
SELECT COALESCE(MAX(id), 0)::bigint AS id FROM staff_changes;

-- name: SetStaffChangeUndone :exec
UPDATE staff_changes SET undone_at = NOW(), undone_by = $2 WHERE id = $1;

-- name: ClearStaffChangeUndone :exec
UPDATE staff_changes SET undone_at = NULL, undone_by = NULL WHERE id = $1;
