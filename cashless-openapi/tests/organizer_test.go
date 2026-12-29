package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func organizer(t *testing.T) (org, token string) {
	t.Helper()
	org = id(must(t, 201, "POST", "/organizers", admin, "", M{"name": uniq("Org")}))
	_, _, token = user(t, "organizer", M{"organizer_id": org})
	return org, token
}

func eventBody(name string) M {
	return M{"name": name, "starts_at": time.Now(), "ends_at": time.Now().Add(8 * time.Hour)}
}

// O percurso completo: o organizador prepara, a Etickets aprova e as contas incluem a comissão.
func TestOrganizerPreparesEvent(t *testing.T) {
	org, tok := organizer(t)
	other, _ := organizer(t)

	body := eventBody("Festival")
	body["organizer_id"] = other // tem de ser ignorado
	e := must(t, 201, "POST", "/events", tok, "", body)
	if e["organizer_id"] != org || e["status"] != "draft" || e["commission_bp"].(float64) != 0 {
		t.Fatalf("evento: %v", e)
	}
	ev := id(e)
	for _, k := range []string{"commission_bp", "fee_during_value", "max_recharge_cents", "refund_window_hours", "pin_threshold_cents"} {
		must(t, 403, "PATCH", "/events/"+ev, tok, "", M{k: 1})
		b := eventBody("X")
		b[k] = 1
		must(t, 403, "POST", "/events", tok, "", b)
	}
	must(t, 200, "PATCH", "/events/"+ev, tok, "", M{"name": "Festival 2"})
	wantCode(t, "event_incomplete", must(t, 409, "POST", "/events/"+ev+"/submit", tok, "", nil))

	bar := id(must(t, 201, "POST", "/bars", tok, "", M{"name": "Bar", "event_id": ev, "terminals_wanted": 3}))
	product := id(must(t, 201, "POST", "/products", tok, "", M{"name": "Cerveja", "price_cents": 10000, "organizer_id": other}))
	must(t, 200, "PUT", "/bars/"+bar+"/products/"+product, tok, "", M{"price_cents": 12000})
	sellerName := uniq("vend")
	seller := id(must(t, 201, "POST", "/users", tok, "", M{"username": sellerName, "password": "password-1", "role": "seller"}))
	wantCode(t, "username_taken", must(t, 409, "POST", "/users", tok, "", M{"username": strings.ToUpper(sellerName), "password": "password-1", "role": "seller"}))
	must(t, 200, "PUT", "/bars/"+bar+"/users/"+seller, tok, "", nil)

	must(t, 200, "POST", "/events/"+ev+"/submit", tok, "", nil)
	wantCode(t, "invalid_state", must(t, 409, "PATCH", "/events/"+ev, tok, "", M{"name": "tarde"}))
	must(t, 403, "POST", "/events/"+ev+"/activate", tok, "", nil)
	r := must(t, 200, "POST", "/events/"+ev+"/return", admin, "", M{"note": "Falta o bar VIP"})
	if r["status"] != "draft" || r["review_note"] != "Falta o bar VIP" {
		t.Fatalf("devolvido: %v", r)
	}
	r = must(t, 200, "POST", "/events/"+ev+"/submit", tok, "", nil)
	if r["review_note"] != "" {
		t.Fatalf("a nota devia desaparecer: %v", r)
	}
	must(t, 400, "POST", "/events/"+ev+"/activate", admin, "", M{"commission_bp": 10001})
	r = must(t, 200, "POST", "/events/"+ev+"/activate", admin, "", M{"commission_bp": 333})
	if r["status"] != "active" || r["commission_bp"].(float64) != 333 {
		t.Fatalf("activado: %v", r)
	}
	must(t, 409, "POST", "/events/"+ev+"/return", admin, "", M{"note": "x"})

	// Com o evento a decorrer: preços sim, tirar o bar do evento não.
	must(t, 200, "PUT", "/bars/"+bar+"/products/"+product, tok, "", M{"price_cents": 10005})
	wantCode(t, "event_active", must(t, 409, "PATCH", "/bars/"+bar, tok, "", M{"remove_event": true}))
	must(t, 200, "PATCH", "/bars/"+bar, tok, "", M{"name": "Bar Central", "event_id": ev})

	// Vende-se com o vendedor do organizador; 3,33% de 100,05 = 3,33.
	w := world{event: ev, bar: bar, product: product}
	w.seller = must(t, 200, "POST", "/auth/login", "", "", M{"username": sellerName, "password": "password-1"})["token"].(string)
	_, _, w.cashier = user(t, "recharge_operator", nil)
	w.method = id(must(t, 201, "POST", "/payment-methods", admin, "", M{"name": uniq("Din")}))
	must(t, 200, "PUT", "/events/"+ev+"/payment-methods", admin, "", M{"payment_methods": []M{{"payment_method_id": w.method, "for_recharge": true}}})
	_, w.salesKey = terminal(t, M{"type": "sales", "bar_id": bar})
	_, w.rechargeKey = terminal(t, M{"type": "recharge", "event_id": ev})
	w.openCash(t, 0)
	k := newCard(t)
	ok2(t, 201)(w.recharge(k, 50000))
	ok2(t, 201)(w.buy(k.nfc(), 1, M{"expected_total_cents": 10005}))
	cancelled := ok2(t, 201)(w.buy(k.nfc(), 1, M{"expected_total_cents": 10005}))
	must(t, 201, "POST", "/pos/transactions/"+id(cancelled)+"/reverse", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "reason": "engano"})
	s := w.reconciles(t)["summary"].(M)
	if s["commission_cents"].(float64) != 333 || s["organizer_cents"].(float64) != 9672 {
		t.Fatalf("comissão: %v", s)
	}
	if n := len(must(t, 200, "GET", "/terminals", tok, "", nil)["terminals"].([]any)); n != 1 {
		t.Fatalf("o organizador devia ver só o terminal do seu bar, viu %d", n)
	}

	must(t, 200, "POST", "/events/"+ev+"/close", admin, "", nil)
	wantCode(t, "invalid_state", must(t, 409, "PATCH", "/events/"+ev, admin, "", M{"commission_bp": 1}))
	wantCode(t, "event_closed", must(t, 409, "POST", "/bars", tok, "", M{"name": "Tarde", "event_id": ev}))
	must(t, 200, "PATCH", "/bars/"+bar, tok, "", M{"remove_event": true}) // livre para o próximo evento
}

func TestOrganizerCannotTouchOthers(t *testing.T) {
	a := newWorld(t, nil)
	_, tok := organizer(t)
	myBar := id(must(t, 201, "POST", "/bars", tok, "", M{"name": "Meu"}))
	myProduct := id(must(t, 201, "POST", "/products", tok, "", M{"name": "Meu", "price_cents": 100}))
	_, tokA := organizer(t)
	theirs := id(must(t, 201, "POST", "/users", tokA, "", M{"username": uniq("v"), "password": "password-1", "role": "seller"}))

	for _, x := range []struct {
		method, path string
		body         M
	}{
		{"PATCH", "/events/" + a.event, M{"name": "x"}},
		{"POST", "/events/" + a.event + "/submit", nil},
		{"GET", "/events/" + a.event + "/payment-methods", nil},
		{"GET", "/events/" + a.event + "/report", nil},
		{"PATCH", "/products/" + a.product, M{"price_cents": 1}},
		{"PATCH", "/bars/" + a.bar, M{"name": "x"}},
		{"GET", "/bars/" + a.bar + "/products", nil},
		{"PUT", "/bars/" + a.bar + "/products/" + a.product, M{"price_cents": 1}},
		{"DELETE", "/bars/" + a.bar + "/products/" + a.product, nil},
		{"GET", "/bars/" + a.bar + "/users", nil},
		{"PUT", "/bars/" + a.bar + "/users/" + theirs, nil},
		{"DELETE", "/bars/" + a.bar + "/users/" + a.sellerID, nil},
		{"PUT", "/bars/" + myBar + "/users/" + theirs, nil},     // vendedor de outro organizador
		{"PUT", "/bars/" + myBar + "/users/" + a.sellerID, nil}, // vendedor da Etickets
		{"PATCH", "/users/" + theirs, M{"password": "roubada-123"}},
		{"PATCH", "/users/" + a.sellerID, M{"active": false}},
	} {
		if c, r := call(x.method, x.path, tok, "", x.body); c != 404 {
			t.Errorf("%s %s: esperava 404, veio %d %v", x.method, x.path, c, r)
		}
	}
	must(t, 400, "PUT", "/bars/"+myBar+"/products/"+a.product, tok, "", M{})
	must(t, 400, "POST", "/bars", tok, "", M{"name": "x", "event_id": a.event})
	must(t, 400, "PATCH", "/bars/"+myBar, tok, "", M{"event_id": a.event})
	must(t, 400, "PUT", "/bars/"+a.bar+"/users/"+theirs, admin, "", nil) // nem a Etickets os mistura
	for path, key := range map[string]string{"/bars": "bars", "/products": "products", "/users": "users", "/terminals": "terminals", "/events": "events"} {
		want := map[string]int{"bars": 1, "products": 1, "users": 1}[key]
		if n := len(must(t, 200, "GET", path+"?organizer_id="+a.org, tok, "", nil)[key].([]any)); n != want {
			t.Errorf("%s: viu %d, esperava %d", path, n, want)
		}
	}

	// Perfis: só vendedores e consulta.
	for _, role := range []string{"admin", "supervisor", "recharge_operator", "organizer"} {
		must(t, 403, "POST", "/users", tok, "", M{"username": uniq("u"), "password": "password-1", "role": role})
	}
	me := id(must(t, 200, "GET", "/auth/me", tok, "", nil))
	must(t, 403, "PATCH", "/users/"+me, tok, "", M{"password": "password-9"})
	must(t, 200, "PUT", "/bars/"+myBar+"/products/"+myProduct, tok, "", M{})
}

// Percorre todas as rotas: uma rota nova que altere dados fica fechada aqui até ser
// autorizada de propósito.
func TestRoutesClosedByDefault(t *testing.T) {
	_, tok := organizer(t)
	name := uniq("ver")
	must(t, 201, "POST", "/users", tok, "", M{"username": name, "password": "password-1", "role": "organizer_viewer"})
	viewer := must(t, 200, "POST", "/auth/login", "", "", M{"username": name, "password": "password-1"})["token"].(string)
	organizerMay := map[string]bool{}
	for _, r := range strings.Split("POST /users,PATCH /users/:id,POST /events,PATCH /events/:id,POST /events/:id/submit,POST /products,PATCH /products/:id,"+
		"POST /bars,PATCH /bars/:id,PUT /bars/:id/products/:product_id,DELETE /bars/:id/products/:product_id,PUT /bars/:id/users/:user_id,DELETE /bars/:id/users/:user_id,"+
		"GET /users,GET /terminals,GET /payment-methods,GET /events/:id/payment-methods,GET /bars/:id/users", ",") {
		organizerMay[r] = true
	}
	viewerMay := map[string]bool{"GET /auth/me": true, "GET /events": true, "GET /events/:id/report": true, "GET /events/:id/sales": true, "GET /products": true,
		"GET /bars": true, "GET /bars/:id/products": true, "GET /transactions": true}
	n := 0
	for _, r := range router.(*gin.Engine).Routes() {
		path := strings.TrimPrefix(r.Path, "/api/v2")
		if path == "/health" || path == "/auth/login" || path == "/terminals/activate" || path == "/auth/password" {
			continue
		}
		n++
		key := r.Method + " " + path
		url := path
		for _, p := range []string{":user_id", ":product_id", ":id", ":key"} {
			url = strings.ReplaceAll(url, p, uuid.NewString())
		}
		denied := func(token string) bool { c, _ := call(r.Method, url, token, "", M{}); return c == 403 || c == 401 }
		if got := !denied(viewer); got != viewerMay[key] {
			t.Errorf("consulta em %s: permitido=%v", key, got)
		}
		if got := !denied(tok); got != (viewerMay[key] || organizerMay[key]) {
			t.Errorf("organizador em %s: permitido=%v", key, got)
		}
	}
	if n < 40 {
		t.Fatalf("só %d rotas verificadas", n)
	}
}
