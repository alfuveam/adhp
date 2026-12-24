// Package loginguard bloqueia o login por senha depois de MaxFailures erros da mesma conta
// vindos do mesmo IP. A chave tem o IP para que ninguém consiga trancar a conta de outra
// pessoa errando a senha dela de propósito.
package loginguard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	MaxFailures  = 5
	LockDuration = 30 * time.Minute
	noticeEvery  = 24 * time.Hour

	// Message é a resposta de quem está bloqueado. Igual para conta que não existe.
	Message = "Muitas tentativas com a senha errada. Tente de novo em 30 minutos ou recupere sua senha."
)

// DB é o pgxpool.Pool (ou uma transação).
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Subject identifica a conta. Sem conta (accountID vazio) usa o que foi digitado, para que
// o bloqueio também aconteça e não revele quais contas existem.
func Subject(accountID, typed string) string {
	if accountID != "" {
		return "acc:" + accountID
	}
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(typed))))
	return "unk:" + hex.EncodeToString(sum[:])
}

// ipKey agrupa o IPv6 por /64: um só cliente troca de endereço à vontade dentro dela.
func ipKey(s string) string {
	ip, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return "unknown"
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

// Locked diz se a conta está bloqueada para este IP. Erro do banco só vai para o log: não
// pode impedir todo mundo de entrar.
func Locked(ctx context.Context, db DB, subject, ip string) bool {
	var one int
	err := db.QueryRow(ctx, `SELECT 1 FROM login_failures
		WHERE subject = $1 AND ip = $2 AND failures >= $3
		  AND last_failed_at > now() - make_interval(secs => $4)`,
		subject, ipKey(ip), MaxFailures, LockDuration.Seconds()).Scan(&one)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		slog.ErrorContext(ctx, "loginguard: locked", "err", err)
	}
	return err == nil
}

// Fail soma um erro e devolve true quando ele acabou de bloquear a conta. Erros com mais
// de LockDuration não contam.
func Fail(ctx context.Context, db DB, subject, ip string) bool {
	var failures int
	err := db.QueryRow(ctx, `INSERT INTO login_failures AS f (subject, ip) VALUES ($1, $2)
		ON CONFLICT (subject, ip) DO UPDATE SET
		  failures = CASE WHEN f.last_failed_at <= now() - make_interval(secs => $3) THEN 1 ELSE f.failures + 1 END,
		  last_failed_at = now()
		RETURNING failures`, subject, ipKey(ip), LockDuration.Seconds()).Scan(&failures)
	if err != nil {
		slog.ErrorContext(ctx, "loginguard: fail", "err", err)
		return false
	}
	if failures != MaxFailures {
		return false
	}
	if _, err := db.Exec(ctx, `DELETE FROM login_failures WHERE last_failed_at < now() - interval '1 day'`); err != nil {
		slog.ErrorContext(ctx, "loginguard: cleanup", "err", err)
	}
	return true
}

// Reset zera os erros depois de um login certo.
func Reset(ctx context.Context, db DB, subject, ip string) {
	if _, err := db.Exec(ctx, `DELETE FROM login_failures WHERE subject = $1 AND ip = $2`, subject, ipKey(ip)); err != nil {
		slog.ErrorContext(ctx, "loginguard: reset", "err", err)
	}
}

// ClaimNotice reserva o aviso por e-mail da conta: true no máximo uma vez a cada 24 horas,
// para um ataque não encher a caixa de entrada da pessoa.
func ClaimNotice(ctx context.Context, db DB, subject string) bool {
	res, err := db.Exec(ctx, `INSERT INTO login_notices AS n (subject) VALUES ($1)
		ON CONFLICT (subject) DO UPDATE SET sent_at = now()
		WHERE n.sent_at <= now() - make_interval(secs => $2)`, subject, noticeEvery.Seconds())
	if err != nil {
		slog.ErrorContext(ctx, "loginguard: notice", "err", err)
		return false
	}
	return res.RowsAffected() == 1
}
