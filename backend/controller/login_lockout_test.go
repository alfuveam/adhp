package controller

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/generated"
	"github.com/alfuveam/adhp/backend/internal/loginguard"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// TEST_DATABASE_URL (banco migrado) go test ./controller/ -run Lockout
func TestLoginLockout(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	email := fmt.Sprintf("lock%d@example.com", time.Now().UnixNano())
	hash, err := bcrypt.GenerateFromPassword([]byte(config.SaltDB+"certa-certa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO users (completename, email, password, createat, lastlogin, usertype, repeticao_espacada_minutos) VALUES ('Ana', $1, $2, now(), now(), 1, 1)`, email, string(hash)); err != nil {
		t.Fatal(err)
	}
	subject := loginguard.Subject("", email)
	t.Cleanup(func() {
		db.Exec(ctx, `DELETE FROM users WHERE email = $1`, email)
		db.Exec(ctx, `DELETE FROM login_failures WHERE subject = $1`, subject)
		db.Exec(ctx, `DELETE FROM login_notices WHERE subject = $1`, subject)
	})
	login := func(password, ip string) (int, string) {
		r := httptest.NewRequest("POST", "/v1/login", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)))
		r.RemoteAddr = "172.18.0.2:1"
		r.Header.Set("X-Real-IP", ip)
		w := httptest.NewRecorder()
		OnLogin(w, r, generated.New(db), db)
		return w.Code, w.Body.String()
	}
	const ip = "203.0.113.7"
	for i := 1; i <= loginguard.MaxFailures; i++ {
		if code, body := login("errada-errada", ip); code != 400 {
			t.Fatalf("erro %d: %d %s", i, code, body)
		}
	}
	if code, body := login("certa-certa", ip); code != 429 {
		t.Fatalf("a senha certa passou durante o bloqueio: %d %s", code, body)
	}
	if code, body := login("certa-certa", "203.0.113.8"); code != 200 {
		t.Fatalf("o dono, em outro IP, não entrou: %d %s", code, body)
	}
	if loginguard.ClaimNotice(ctx, db, subject) {
		t.Fatal("o aviso por e-mail não foi pedido")
	}
}
