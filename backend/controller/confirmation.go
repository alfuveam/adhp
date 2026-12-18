package controller

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/internal/mail"
	"github.com/alfuveam/adhp/backend/models"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	confirmationTTL        = 48 * time.Hour
	confirmationResendWait = time.Minute
)

var errNoFrontendURL = errors.New("FRONTEND_URL não configurado")

type ConfirmEmailRequest struct {
	Token string `json:"token"`
}

type EmailStatusResponse struct {
	Email          string `json:"email"`
	EmailConfirmed bool   `json:"email_confirmed"`
}

// frontendURL devolve a URL pública do site: FRONTEND_URL ou a primeira origem do CORS_ORIGIN.
func frontendURL() string {
	if u := strings.TrimRight(strings.TrimSpace(config.FrontendUrl), "/"); u != "" {
		return u
	}
	for _, o := range strings.Split(config.CorsOrigin, ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if strings.HasPrefix(o, "http://") || strings.HasPrefix(o, "https://") {
			return o
		}
	}
	return ""
}

func hashConfirmationToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// sendConfirmationEmail gera um novo link de confirmação e envia para o usuário.
func sendConfirmationEmail(ctx context.Context, q *generated.Queries, userID pgtype.UUID, email, name string) error {
	if !mail.Configured() {
		return mail.ErrNotConfigured
	}
	base := frontendURL()
	if base == "" {
		return errNoFrontendURL
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)
	now := nowUTC()
	err := q.UpsertEmailConfirmation(ctx, generated.UpsertEmailConfirmationParams{
		UserID:    userID,
		TokenHash: hashConfirmationToken(token),
		Createat:  pgtype.Timestamp{Time: now, Valid: true},
		ExpiresAt: pgtype.Timestamp{Time: now.Add(confirmationTTL), Valid: true},
	})
	if err != nil {
		return err
	}

	link := base + "/account/confirm?token=" + url.QueryEscape(token)
	return mail.SendConfirmationLink(email, name, link, int(confirmationTTL.Hours()))
}

// sendConfirmationEmailAsync envia sem segurar a resposta do cadastro.
func sendConfirmationEmailAsync(q *generated.Queries, user generated.User) {
	go func() {
		if err := sendConfirmationEmail(context.Background(), q, user.ID, user.Email, user.Completename); err != nil {
			log.Printf("confirmação de e-mail para %s falhou: %v", user.Email, err)
		}
	}()
}

// ConfirmEmail valida o token do link enviado por e-mail.
func ConfirmEmail(w http.ResponseWriter, r *http.Request, q *generated.Queries) {
	var req ConfirmEmailRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeRecovery(w, http.StatusBadRequest, RecoveryResponse{Error: "Link de confirmação inválido."})
		return
	}
	ctx := context.Background()
	rec, err := q.GetEmailConfirmationByToken(ctx, hashConfirmationToken(strings.TrimSpace(req.Token)))
	if err != nil {
		writeRecovery(w, http.StatusBadRequest, RecoveryResponse{Error: "Link de confirmação inválido ou já utilizado."})
		return
	}
	if nowUTC().After(rec.ExpiresAt.Time) {
		writeRecovery(w, http.StatusBadRequest, RecoveryResponse{Error: "Este link expirou. Entre na sua conta e peça um novo e-mail de confirmação."})
		return
	}
	if err := q.SetUserEmailConfirmed(ctx, rec.UserID); err != nil {
		log.Println("ConfirmEmail: atualizar usuário:", err)
		writeRecovery(w, http.StatusInternalServerError, RecoveryResponse{Error: "Erro ao confirmar o e-mail. Tente novamente."})
		return
	}
	_ = q.DeleteEmailConfirmation(ctx, rec.UserID)
	writeRecovery(w, http.StatusOK, RecoveryResponse{Message: "E-mail confirmado. Obrigado!"})
}

func loggedUserID(r *http.Request) (pgtype.UUID, bool) {
	var id pgtype.UUID
	user, ok := r.Context().Value(config.MySigningKey).(models.UserJwt)
	if !ok || id.Scan(user.Id) != nil {
		return id, false
	}
	return id, true
}

// EmailStatus informa se o e-mail do usuário logado já foi confirmado.
func EmailStatus(w http.ResponseWriter, r *http.Request, q *generated.Queries) {
	id, ok := loggedUserID(r)
	if !ok {
		writeRecovery(w, http.StatusBadRequest, RecoveryResponse{Error: "Usuário com ID inválido"})
		return
	}
	user, err := q.GetUserEmailStatus(context.Background(), id)
	if err != nil {
		writeRecovery(w, http.StatusNotFound, RecoveryResponse{Error: "Usuário não encontrado"})
		return
	}
	json.NewEncoder(w).Encode(EmailStatusResponse{Email: user.Email, EmailConfirmed: user.EmailConfirmed})
}

// ResendConfirmation envia de novo o e-mail de confirmação para o usuário logado.
func ResendConfirmation(w http.ResponseWriter, r *http.Request, q *generated.Queries) {
	id, ok := loggedUserID(r)
	if !ok {
		writeRecovery(w, http.StatusBadRequest, RecoveryResponse{Error: "Usuário com ID inválido"})
		return
	}
	ctx := context.Background()
	user, err := q.GetUserEmailStatus(ctx, id)
	if err != nil {
		writeRecovery(w, http.StatusNotFound, RecoveryResponse{Error: "Usuário não encontrado"})
		return
	}
	if user.EmailConfirmed {
		writeRecovery(w, http.StatusOK, RecoveryResponse{Message: "Seu e-mail já está confirmado."})
		return
	}
	if prev, err := q.GetEmailConfirmationByUser(ctx, id); err == nil && nowUTC().Sub(prev.Createat.Time) < confirmationResendWait {
		writeRecovery(w, http.StatusTooManyRequests, RecoveryResponse{Error: "Aguarde um minuto antes de pedir outro e-mail."})
		return
	}
	if err := sendConfirmationEmail(ctx, q, id, user.Email, user.Completename); err != nil {
		log.Printf("ResendConfirmation: envio para %s falhou: %v", user.Email, err)
		writeRecovery(w, http.StatusBadGateway, RecoveryResponse{Error: "Não foi possível enviar o e-mail agora. Tente novamente mais tarde."})
		return
	}
	writeRecovery(w, http.StatusOK, RecoveryResponse{Message: "Enviamos um novo link de confirmação para " + user.Email + "."})
}
