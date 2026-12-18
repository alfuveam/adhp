-- +goose Up
-- +goose StatementBegin
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_confirmed boolean NOT NULL DEFAULT false;
-- contas criadas antes da confirmação por e-mail ficam como confirmadas
UPDATE users SET email_confirmed = true;

CREATE TABLE IF NOT EXISTS email_confirmation (
  "user_id"     uuid        PRIMARY KEY NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  "token_hash"  varchar(64) NOT NULL UNIQUE,
  "createat"    timestamp   NOT NULL,
  "expires_at"  timestamp   NOT NULL
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS email_confirmation;
ALTER TABLE users DROP COLUMN IF EXISTS email_confirmed;
-- +goose StatementEnd
