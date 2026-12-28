-- +goose Up
-- Acessos da equipe (controller/staff). Uma linha por acesso; quem não tem linha ativa é discente.
-- Nada é apagado: revogar preenche revoked_at. users.usertype deixou de ser lido.
CREATE TABLE IF NOT EXISTS user_access (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ability VARCHAR(16) NOT NULL CHECK (ability IN ('owner', 'admin', 'docente', 'moderation', 'auditor')),
    granted_by UUID REFERENCES users(id) ON DELETE SET NULL,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_by UUID REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS user_access_active ON user_access (user_id, ability) WHERE revoked_at IS NULL;

-- Docentes (2) continuam docentes; administradores (3) viram donos.
INSERT INTO user_access (user_id, ability)
SELECT id, CASE WHEN usertype = 2 THEN 'docente' ELSE 'owner' END FROM users WHERE usertype IN (2, 3)
ON CONFLICT DO NOTHING;

-- Uma linha por alteração da equipe (controller/staff/changes.go), só com os campos que mudaram.
CREATE TABLE IF NOT EXISTS staff_changes (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_name VARCHAR(255) NOT NULL,
    action VARCHAR(40) NOT NULL,
    entity VARCHAR(24) NOT NULL,
    entity_id UUID NOT NULL,
    label VARCHAR(255) NOT NULL DEFAULT '',
    before_data JSONB NOT NULL DEFAULT '{}',
    after_data JSONB NOT NULL DEFAULT '{}',
    can_undo BOOLEAN NOT NULL,
    undo_of BIGINT REFERENCES staff_changes(id),
    undone_at TIMESTAMPTZ,
    undone_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS staff_changes_actor ON staff_changes (actor_id, id DESC);

ALTER TABLE users ADD COLUMN IF NOT EXISTS is_blocked BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS block_reason TEXT NOT NULL DEFAULT '';

-- Excluir passa a arquivar: dá para desfazer e o progresso dos discentes não se perde.
ALTER TABLE trilha ADD COLUMN IF NOT EXISTS archived BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE lista ADD COLUMN IF NOT EXISTS archived BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE exercicios_base ADD COLUMN IF NOT EXISTS archived BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS archived BOOLEAN NOT NULL DEFAULT FALSE;

-- Exclusões antigas deixaram buracos e posições repetidas na ordem.
UPDATE lista l SET order_index = o.n FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY trilha_id ORDER BY order_index, create_at, id) AS n FROM lista
) o WHERE o.id = l.id AND l.order_index <> o.n;
UPDATE exercicios_base e SET order_index = o.n FROM (
    SELECT id, ROW_NUMBER() OVER (PARTITION BY lista_id ORDER BY order_index, create_at, id) AS n FROM exercicios_base
) o WHERE o.id = e.id AND e.order_index <> o.n;

-- +goose Down
DELETE FROM feedback WHERE archived;
DELETE FROM exercicios_base WHERE archived;
DELETE FROM lista WHERE archived;
DELETE FROM trilha WHERE archived;
ALTER TABLE feedback DROP COLUMN IF EXISTS archived;
ALTER TABLE exercicios_base DROP COLUMN IF EXISTS archived;
ALTER TABLE lista DROP COLUMN IF EXISTS archived;
ALTER TABLE trilha DROP COLUMN IF EXISTS archived;
ALTER TABLE users DROP COLUMN IF EXISTS block_reason;
ALTER TABLE users DROP COLUMN IF EXISTS is_blocked;
DROP TABLE IF EXISTS staff_changes;
DROP TABLE IF EXISTS user_access;
