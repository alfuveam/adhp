package loginguard

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIPKey(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "::ffff:203.0.113.7": "203.0.113.7", "": "unknown", "x": "unknown",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64", "2001:db8:1:2::9": "2001:db8:1:2::/64",
	} {
		if got := ipKey(in); got != want {
			t.Errorf("%q = %q, esperado %q", in, got, want)
		}
	}
}

func TestSubject(t *testing.T) {
	if Subject("7", "a@b.co") != "acc:7" || Subject("", " A@b.co ") != Subject("", "a@b.co") {
		t.Fatal("subject")
	}
}

// TEST_DATABASE_URL=... go test ./loginguard/
func TestLockout(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	db, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	who := Subject("test-"+time.Now().Format(time.RFC3339Nano), "")
	const ip, other = "203.0.113.7", "203.0.113.8"
	t.Cleanup(func() {
		db.Exec(ctx, `DELETE FROM login_failures WHERE subject = $1`, who)
		db.Exec(ctx, `DELETE FROM login_notices WHERE subject = $1`, who)
		db.Exec(ctx, `DELETE FROM login_known_ips WHERE subject = $1`, who)
	})

	for i := 1; i <= MaxFailures; i++ {
		if Locked(ctx, db, who, ip) {
			t.Fatalf("bloqueou antes do erro %d", i)
		}
		if got := Fail(ctx, db, who, ip); got != (i == MaxFailures) {
			t.Fatalf("erro %d: bloqueou = %v", i, got)
		}
	}
	if !Locked(ctx, db, who, ip) {
		t.Fatal("não bloqueou")
	}
	if Locked(ctx, db, who, other) {
		t.Fatal("bloqueou o dono em outro IP")
	}
	if !ClaimNotice(ctx, db, who) || ClaimNotice(ctx, db, who) {
		t.Fatal("o aviso deve sair uma vez só")
	}

	if _, err := db.Exec(ctx, `UPDATE login_failures SET last_failed_at = now() - interval '31 minutes' WHERE subject = $1`, who); err != nil {
		t.Fatal(err)
	}
	if Locked(ctx, db, who, ip) {
		t.Fatal("continua bloqueado depois de 30 minutos")
	}
	if Fail(ctx, db, who, ip) || Locked(ctx, db, who, ip) {
		t.Fatal("a contagem devia recomeçar do 1")
	}
	for range MaxFailures - 1 {
		Fail(ctx, db, who, ip)
	}
	Reset(ctx, db, who, ip)
	if Locked(ctx, db, who, ip) {
		t.Fatal("Reset não liberou")
	}

	// Ataque espalhado: poucos erros por IP, AccountFailures no total.
	for i := 1; i <= AccountFailures; i++ {
		if Locked(ctx, db, who, other) {
			t.Fatalf("bloqueou a conta antes do erro %d", i)
		}
		if got := Fail(ctx, db, who, fmt.Sprintf("198.51.100.%d", i)); got != (i == AccountFailures) {
			t.Fatalf("erro %d espalhado: avisar = %v", i, got)
		}
	}
	if !Locked(ctx, db, who, other) {
		t.Fatal("IP desconhecido devia estar bloqueado")
	}
	if Locked(ctx, db, who, ip) {
		t.Fatal("bloqueou o IP de onde o dono já entrou")
	}
	Reset(ctx, db, who, other)
	if Locked(ctx, db, who, other) {
		t.Fatal("trocar a senha devia liberar o IP")
	}
}
