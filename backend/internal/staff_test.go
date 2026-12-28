package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alfuveam/adhp/backend/config"
	"github.com/alfuveam/adhp/backend/controller"
	"github.com/alfuveam/adhp/backend/internal/migrations"
	"github.com/alfuveam/adhp/backend/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

type staffHarness struct {
	*testing.T
	db  *pgxpool.Pool
	api http.Handler
}

// TEST_DATABASE_URL=... go test ./internal/ -run Staff
func newStaffHarness(t *testing.T) *staffHarness {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	// O code_handler aprova tudo.
	runner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"out_put_from_user":{"success":true},"out_put_unit_teste":{"success":true}}`)
	}))
	key, handler := config.MySigningKey, config.CodeHandlerApiUrl
	config.MySigningKey, config.CodeHandlerApiUrl = strings.Repeat("s", 32), runner.URL
	t.Cleanup(func() {
		config.MySigningKey, config.CodeHandlerApiUrl = key, handler
		runner.Close()
		db.Exec(ctx, `DELETE FROM users WHERE email LIKE '%@staff.test'`)
		db.Close()
	})
	return &staffHarness{t, db, NewAPIServer("", db).Handler()}
}

func (h *staffHarness) one(query string, args ...any) (v string) {
	h.Helper()
	if err := h.db.QueryRow(context.Background(), query, args...).Scan(&v); err != nil {
		h.Fatal(query, err)
	}
	return v
}

type person struct{ id, token string }

func (h *staffHarness) person(name string, have ...string) person {
	h.Helper()
	p := person{id: h.one(`INSERT INTO users (completename, email, password, createat, lastlogin, usertype, repeticao_espacada_minutos)
		VALUES ($1, $2, 'x', now(), now(), 1, 60) RETURNING id::text`, name, fmt.Sprintf("%s%d@staff.test", name, time.Now().UnixNano()))}
	for _, a := range have {
		h.one(`INSERT INTO user_access (user_id, ability) VALUES ($1, $2) RETURNING ability`, p.id, a)
	}
	var err error
	if p.token, err = controller.CreateAndSignJWT(&models.UserJwt{Id: p.id, UserType: 1}); err != nil {
		h.Fatal(err)
	}
	return p
}

func (h *staffHarness) must(want int, p person, method, path, body string) map[string]any {
	h.Helper()
	r := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+p.token)
	w := httptest.NewRecorder()
	h.api.ServeHTTP(w, r)
	if w.Code != want {
		h.Fatalf("%s %s: %d, esperado %d: %s", method, path, w.Code, want, w.Body.String())
	}
	out := map[string]any{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

// undo devolve "desfeitas códigos,das,falhas".
func (h *staffHarness) undo(p person, body string) string {
	h.Helper()
	out := h.must(200, p, "POST", "/admin/history/undo", body)
	codes := []string{}
	for _, f := range out["failed"].([]any) {
		codes = append(codes, f.(map[string]any)["code"].(string))
	}
	return fmt.Sprintf("%v %s", out["undone"], strings.Join(codes, ","))
}

func TestStaffAbilities(t *testing.T) {
	h := newStaffHarness(t)
	target := h.person("alvo")
	gets := []string{"/trilhas_lista_exercicios", "/admin/users", "/admin/team", "/admin/history"}
	for _, tc := range []struct {
		have []string
		get  [4]int
		// criar trilha, bloquear conta, mudar equipe
		write [3]int
	}{
		{nil, [4]int{403, 403, 403, 403}, [3]int{403, 403, 403}},
		{[]string{"docente"}, [4]int{200, 403, 403, 403}, [3]int{201, 403, 403}},
		{[]string{"moderation"}, [4]int{403, 200, 403, 403}, [3]int{403, 200, 403}},
		{[]string{"docente", "moderation"}, [4]int{200, 200, 403, 403}, [3]int{201, 200, 403}},
		{[]string{"auditor"}, [4]int{200, 200, 200, 200}, [3]int{403, 403, 403}},
		{[]string{"admin"}, [4]int{200, 200, 200, 200}, [3]int{201, 200, 200}},
	} {
		p := h.person("p", tc.have...)
		for i, path := range gets {
			h.must(tc.get[i], p, "GET", path, "")
		}
		h.must(tc.write[0], p, "POST", "/add_trilha", `{"name":"T","tipo_da_linguagem":1}`)
		h.must(tc.write[1], p, "PUT", "/admin/users/"+target.id+"/block", `{"blocked":false}`)
		h.must(tc.write[2], p, "PUT", "/admin/team/"+target.id, `{"abilities":[]}`)
	}
	// O usertype do banco e o do token não valem mais nada.
	old := h.person("antigo")
	h.one(`UPDATE users SET usertype = 3 WHERE id = $1 RETURNING id::text`, old.id)
	old.token, _ = controller.CreateAndSignJWT(&models.UserJwt{Id: old.id, UserType: 3})
	h.must(403, old, "GET", "/trilhas_lista_exercicios", "")
	if me := h.must(200, h.person("doc", "docente"), "GET", "/admin/access/me", ""); fmt.Sprint(me["areas"]) != "map[staff:none trilhas:write users:none]" {
		t.Fatal(me)
	}
	h.must(401, person{token: "x"}, "GET", "/admin/access/me", "")
}

func TestStaffTeam(t *testing.T) {
	h := newStaffHarness(t)
	owner, admin, mod, user := h.person("dono", "owner"), h.person("adm", "admin"), h.person("mod", "moderation"), h.person("comum")
	team := func(p person) string { return "/admin/team/" + p.id }
	block := func(p person) string { return "/admin/users/" + p.id + "/block" }
	h.must(403, admin, "PUT", team(user), `{"abilities":["admin"]}`)
	h.must(403, admin, "PUT", team(owner), `{"abilities":[]}`)
	h.must(400, owner, "PUT", team(owner), `{"abilities":[]}`)
	h.must(400, owner, "PUT", team(user), `{"abilities":["root"]}`)
	h.must(400, owner, "PUT", team(user), `{}`)
	h.must(404, owner, "PUT", "/admin/team/x", `{"abilities":[]}`)
	h.must(200, admin, "PUT", team(user), `{"abilities":["docente","moderation","docente"]}`)
	h.must(200, user, "GET", "/admin/users", "")
	h.must(200, admin, "PUT", team(user), `{"abilities":["docente"]}`)
	h.must(403, user, "GET", "/admin/users", "") // vale na hora, com o mesmo token
	h.must(200, user, "GET", "/trilhas_lista_exercicios", "")
	// Moderação não mexe na equipe, nem em si mesma.
	h.must(403, mod, "PUT", block(admin), `{"blocked":true}`)
	h.must(400, mod, "PUT", block(mod), `{"blocked":true}`)
	h.must(403, admin, "PUT", block(owner), `{"blocked":true}`)
	h.must(400, owner, "PUT", block(admin), `{}`)
	h.must(200, owner, "PUT", block(admin), `{"blocked":true,"reason":"saiu"}`)
	h.must(401, admin, "GET", "/admin/users", "") // bloqueado, o token antigo não entra em nada
	h.must(200, owner, "PUT", block(admin), `{"blocked":false}`)
	h.must(200, admin, "GET", "/admin/users?q=ADM", "")
}

func TestStaffTrilhaUndo(t *testing.T) {
	h := newStaffHarness(t)
	owner, doc, aluno := h.person("dono", "owner"), h.person("doc", "docente"), h.person("aluno")
	name := fmt.Sprintf("T%d", time.Now().UnixNano())
	h.must(201, doc, "POST", "/add_trilha", `{"name":"`+name+`","tipo_da_linguagem":1}`)
	trilha := h.one(`SELECT id::text FROM trilha WHERE name = $1`, name)
	h.must(201, doc, "POST", "/add_lista", `{"trilha_id":"`+trilha+`"}`)
	h.must(201, doc, "POST", "/add_lista", `{"trilha_id":"`+trilha+`"}`)
	lista := h.one(`SELECT id::text FROM lista WHERE trilha_id = $1 AND order_index = 1`, trilha)
	exercicio := func(titulo string) string {
		h.must(200, doc, "POST", "/adicionar_exericicio", `{"titulo":"`+titulo+`","lista_id":"`+lista+`","codigo_base":"b","codigo_teste":"t","feedbacks":[{"descricao":"dica 1"},{"descricao":"dica 2"}]}`)
		return h.one(`SELECT id::text FROM exercicios_base WHERE lista_id = $1 AND titulo = $2`, lista, titulo)
	}
	um, dois := exercicio("Um"), exercicio("Dois")
	h.must(200, aluno, "POST", "/discente_submit_exercicio", `{"exercicio_id":"`+um+`","codigo_base":"minha"}`)
	progresso := func() string {
		return h.one(`SELECT count(*)::text FROM exercicios_discente WHERE created_by_user_id = $1`, aluno.id)
	}
	if progresso() != "2" { // resolveu um e liberou o outro
		t.Fatal(progresso())
	}
	state := func() string {
		return h.one(`SELECT concat_ws('|', t.name, t.tipo_da_linguagem, t.archived,
			(SELECT string_agg(concat_ws(':', l.name, l.order_index, l.archived), ',' ORDER BY l.id) FROM lista l WHERE l.trilha_id = t.id),
			(SELECT string_agg(concat_ws(':', e.titulo, e.order_index, e.codigo_base, e.archived), ',' ORDER BY e.id) FROM exercicios_base e WHERE e.lista_id = $2),
			(SELECT string_agg(concat_ws(':', f.descricao), ',' ORDER BY f.id) FROM feedback f JOIN exercicios_base e ON e.id = f.exercicios_base_id WHERE e.lista_id = $2 AND NOT f.archived))
			FROM trilha t WHERE t.id = $1`, trilha, lista)
	}
	start, mark := state(), time.Now().UTC().Format(time.RFC3339Nano)
	since := `{"actor":"` + doc.id + `","from":"` + mark + `"}`

	dica := h.one(`SELECT id::text FROM feedback WHERE exercicios_base_id = $1 AND descricao = 'dica 1'`, um)
	outra := h.one(`SELECT id::text FROM feedback WHERE exercicios_base_id = $1 AND descricao = 'dica 2'`, um)
	h.must(200, doc, "PUT", "/update_trilha", `{"id":"`+trilha+`","name":"Nova","tipo_da_linguagem":2}`)
	h.must(200, doc, "PUT", "/update_trilha", `{"id":"`+trilha+`","name":"Nova","tipo_da_linguagem":2}`) // nada mudou
	h.must(200, doc, "PUT", "/update_lista", `{"id":"`+lista+`","name":"Laços"}`)
	h.must(200, doc, "PUT", "/update_lista_index", `{"trilha_id":"`+trilha+`","lista_id":"`+lista+`","posicoes_a_trocar":1}`)
	h.must(404, doc, "PUT", "/update_lista_index", `{"trilha_id":"`+trilha+`","lista_id":"`+lista+`","posicoes_a_trocar":1}`) // já é a última
	h.must(200, doc, "PUT", "/update_exercicio_index", `{"lista_id":"`+lista+`","exercicio_id":"`+dois+`","posicoes_a_trocar":-1}`)
	h.must(200, doc, "POST", "/atualizar_exericicio", `{"id":"`+um+`","titulo":"Um!","codigo_base":"c","codigo_teste":"t2","feedbacks":[{"id":"`+dica+`","descricao":"outra"},{"id":"0","descricao":"nova"}]}`)
	h.must(200, doc, "DELETE", "/remove_feedback/"+outra, "")
	h.must(200, doc, "DELETE", "/remover_exercicio/"+um, "")
	h.must(404, doc, "DELETE", "/remover_exercicio/"+um, "")
	h.must(500, aluno, "POST", "/discente_submit_exercicio", `{"exercicio_id":"`+um+`","codigo_base":"x"}`)
	h.must(200, doc, "DELETE", "/remove_lista/"+lista, "")
	h.must(200, doc, "DELETE", "/remover_trilha/"+trilha, "")
	h.must(404, doc, "POST", "/add_lista", `{"trilha_id":"`+trilha+`"}`)
	if out := h.must(200, aluno, "GET", "/dashboard_discente", ""); strings.Contains(fmt.Sprint(out), trilha) {
		t.Fatal("a trilha arquivada continua visível")
	}
	h.must(403, doc, "POST", "/admin/history/undo", since)
	if got := h.undo(owner, since); got != "9 " || state() != start || progresso() != "2" {
		t.Fatalf("%s\n%s\n%s", got, state(), start)
	}
	// Desfazer o "desfazer" refaz, e o refeito pode ser desfeito de novo.
	last := h.one(`SELECT max(id)::text FROM staff_changes WHERE actor_id = $1 AND entity = 'trilha'`, owner.id)
	if got := h.undo(owner, `{"ids":[`+last+`]}`); got != "1 " || !strings.HasPrefix(state(), "Nova|2|") {
		t.Fatal(got, state())
	}
	if got := h.undo(owner, since); got != "1 " || state() != start {
		t.Fatal(got, state())
	}
	// Conflito: outra pessoa mudou o mesmo nome depois.
	h.must(200, doc, "PUT", "/update_lista", `{"id":"`+lista+`","name":"A"}`)
	h.must(200, owner, "PUT", "/update_lista", `{"id":"`+lista+`","name":"B"}`)
	if got := h.undo(owner, since); got != "0 change_conflict" || !strings.Contains(state(), "B:1:") {
		t.Fatal(got, state())
	}
	// Uma lista nova não ocupa a posição de uma arquivada.
	h.must(200, doc, "DELETE", "/remove_lista/"+lista, "")
	h.must(201, doc, "POST", "/add_lista", `{"trilha_id":"`+trilha+`"}`)
	if got := h.one(`SELECT count(DISTINCT order_index)::text FROM lista WHERE trilha_id = $1`, trilha); got != "3" {
		t.Fatal(got)
	}
	if out := h.must(200, owner, "GET", "/admin/history?actor="+doc.id, ""); out["total"].(float64) < 10 {
		t.Fatal(out["total"])
	}
}

func TestStaffUserUndo(t *testing.T) {
	h := newStaffHarness(t)
	owner, mod, user := h.person("dono", "owner"), h.person("mod", "moderation"), h.person("comum")
	h.must(200, mod, "PUT", "/admin/users/"+user.id+"/block", `{"blocked":true,"reason":"spam"}`)
	h.must(401, user, "GET", "/dashboard_discente", "")
	h.must(200, owner, "PUT", "/admin/team/"+mod.id, `{"abilities":[]}`)
	if got := h.undo(owner, `{"actor":"`+mod.id+`","to":"2020-01-01T00:00:00Z"}`); got != "0 " {
		t.Fatal(got)
	}
	if got := h.undo(owner, `{"actor":"`+mod.id+`"}`); got != "1 " {
		t.Fatal(got)
	}
	h.must(200, user, "GET", "/dashboard_discente", "")
	id := h.one(`SELECT max(id)::text FROM staff_changes WHERE entity = 'access' AND entity_id = $1`, mod.id)
	if got := h.undo(owner, `{"ids":[`+id+`]}`); got != "1 " {
		t.Fatal(got)
	}
	h.must(200, mod, "GET", "/admin/users", "")
	h.must(400, owner, "POST", "/admin/history/undo", `{}`)
}
