-- +goose Up
-- Senhas erradas por conta e IP (loginguard). subject é "acc:<id>" ou, quando a conta não
-- existe, o hash do que foi digitado. ip é o endereço, ou a rede /64 no IPv6.
CREATE TABLE IF NOT EXISTS login_failures (
  subject         text        NOT NULL,
  ip              text        NOT NULL,
  failures        integer     NOT NULL DEFAULT 1,
  last_failed_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (subject, ip)
);
CREATE INDEX IF NOT EXISTS idx_login_failures_last ON login_failures (last_failed_at);

-- Último aviso por e-mail de cada conta: no máximo um por dia.
CREATE TABLE IF NOT EXISTS login_notices (
  subject  text        PRIMARY KEY,
  sent_at  timestamptz NOT NULL DEFAULT now()
);

-- IPs de onde cada conta já entrou: continuam aceitos durante um ataque espalhado por muitos IPs.
CREATE TABLE IF NOT EXISTS login_known_ips (
  subject        text        NOT NULL,
  ip             text        NOT NULL,
  last_login_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (subject, ip)
);

-- +goose Down
DROP TABLE IF EXISTS login_known_ips;
DROP TABLE IF EXISTS login_notices;
DROP TABLE IF EXISTS login_failures;
