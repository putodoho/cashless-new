package tests

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func ownPlan(t *testing.T, extra M) M {
	b := pass(t, M{"self_managed": true, "plan_until": time.Now().AddDate(1, 0, 0), "commission_bp": 0})
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func login(t *testing.T, name string) string {
	t.Helper()
	return must(t, 200, "POST", "/auth/login", "", "", M{"username": name, "password": "password-1"})["token"].(string)
}

// member cria alguém da equipa do organizador, com o token dele.
func member(t *testing.T, tok, role string, extra M) (uid, name, token string) {
	t.Helper()
	name = uniq(role[:3])
	b := M{"username": name, "password": "password-1", "role": role}
	for k, v := range extra {
		b[k] = v
	}
	uid = id(must(t, 201, "POST", "/users", tok, "", b))
	return uid, name, login(t, name)
}

// selfManaged monta um evento de gestão própria só com o login do organizador; a Etickets
// apenas dá o plano e entrega os terminais.
func selfManaged(t *testing.T, plan M) (w world, tok string) {
	t.Helper()
	w.org, tok = organizer(t)
	must(t, 200, "PUT", "/organizers/"+w.org+"/free-pass", admin, "", ownPlan(t, plan))
	w.event = id(must(t, 201, "POST", "/events", tok, "", eventBody("Próprio")))
	w.bar = id(must(t, 201, "POST", "/bars", tok, "", M{"name": "Bar", "event_id": w.event}))
	w.product = id(must(t, 201, "POST", "/products", tok, "", M{"name": "Cerveja", "price_cents": 10000}))
	must(t, 200, "PUT", "/bars/"+w.bar+"/products/"+w.product, tok, "", M{})
	w.sellerID, _, w.seller = member(t, tok, "seller", nil)
	must(t, 200, "PUT", "/bars/"+w.bar+"/users/"+w.sellerID, tok, "", nil)
	_, _, w.cashier = member(t, tok, "recharge_operator", nil)
	_, w.superName, w.super = member(t, tok, "supervisor", M{"pin": "4321"})
	w.method = cashMethod(t)
	activate := func(typ string, place M) (string, string) {
		tid := id(must(t, 201, "POST", "/terminals", admin, "", M{"code": uniq("T"), "type": typ, "organizer_id": w.org}))
		must(t, 200, "PATCH", "/terminals/"+tid, tok, "", place)
		code := must(t, 201, "POST", "/terminals/"+tid+"/activation-code", tok, "", nil)["activation_code"]
		return tid, must(t, 200, "POST", "/terminals/activate", "", "", M{"activation_code": code})["terminal_key"].(string)
	}
	w.salesTerminal, w.salesKey = activate("sales", M{"bar_id": w.bar})
	w.rechargeTerminalRef, w.rechargeKey = activate("recharge", M{"event_id": w.event})
	return w, tok
}

func TestSelfManagedDay(t *testing.T) {
	w, tok := selfManaged(t, nil)
	me := must(t, 200, "GET", "/auth/me", tok, "", nil)
	if me["self_managed"] != true || me["sees_money"] != true || me["plan_until"] == nil {
		t.Fatalf("eu: %v", me)
	}

	// Recarga, venda, cancelamento com o seu supervisor e devolução.
	w.openCash(t, 5000)
	k, k2 := newCard(t), newCard(t)
	ok2(t, 201)(w.recharge(k, 50000))
	ok2(t, 201)(w.recharge(k2, 20000))
	ok2(t, 201)(w.buy(k.nfc(), 3, nil))
	big := id(ok2(t, 201)(w.recharge(k2, 150000)))
	reverse := func(super string) (int, M) {
		return call("POST", "/pos/transactions/"+big+"/reverse", w.cashier, w.rechargeKey,
			M{"idempotency_key": uuid.NewString(), "reason": "engano", "supervisor_username": super, "supervisor_pin": "4321"})
	}
	_, etSuper, _ := user(t, "supervisor", M{"pin": "4321"})
	wantCode(t, "pin_wrong", ok2(t, 403)(reverse(etSuper))) // o supervisor da Etickets não aprova aqui
	ok2(t, 201)(reverse(w.superName))
	q := must(t, 200, "POST", "/pos/refunds/quote", w.cashier, w.rechargeKey, M{"card": k.nfc()})
	wantMoney(t, q, M{"fee_cents": 2000, "payout_cents": 18000})
	must(t, 201, "POST", "/pos/refunds", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "card": k.nfc(),
		"payment_method_id": w.method, "expected_payout_cents": 18000})

	// O organizador, o supervisor e a consulta dele vêem o dinheiro; fecham e explicam caixas.
	_, _, viewer := member(t, tok, "organizer_viewer", nil)
	for _, token := range []string{tok, w.super, viewer, admin} {
		r := must(t, 200, "GET", "/events/"+w.event+"/report", token, "", nil)
		if r["by_payment_method"] == nil {
			t.Fatal("relatório sem dinheiro por método")
		}
		wantMoney(t, r["summary"].(M), M{"recharges_cents": 70000, "sales_cents": 30000, "refund_paid_cents": 18000, "refund_fees_cents": 2000,
			"wallets_cents": 20000, "difference_cents": 0, "commission_cents": 0, "organizer_cents": 32000, "etickets_cents": 0})
		if n := must(t, 200, "GET", "/transactions?type=recharge&event_id="+w.event, token, "", nil)["total"]; n != 3.0 {
			t.Fatalf("recargas visíveis: %v", n)
		}
		if n := must(t, 200, "GET", "/cash-sessions?event_id="+w.event, token, "", nil)["total"]; n != 1.0 {
			t.Fatalf("caixas visíveis: %v", n)
		}
	}
	cash := must(t, 200, "GET", "/cash-sessions", tok, "", nil)["cash_sessions"].([]any)[0].(M)["id"].(string)
	b := counts(M{w.method: 57000})
	b["note"] = "saiu sem fechar"
	must(t, 403, "POST", "/cash-sessions/"+cash+"/close", viewer, "", b)
	wantMoney(t, must(t, 200, "POST", "/cash-sessions/"+cash+"/close", tok, "", b), M{"missing_cents": 0, "extra_cents": 0})
	must(t, 200, "POST", "/cash-sessions/"+cash+"/review", w.super, "", M{"note": "conferido"})

	// Ele fecha o evento; passado o prazo, o saldo que sobra é dele.
	must(t, 403, "POST", "/events/"+w.event+"/close", w.super, "", nil)
	must(t, 200, "POST", "/events/"+w.event+"/close", tok, "", nil)
	must(t, 409, "PATCH", "/events/"+w.event, tok, "", M{"fee_after_value": 0})
	if err := db.Exec("UPDATE events SET closed_at = now() - interval '7 hours' WHERE id = ?", w.event).Error; err != nil {
		t.Fatal(err)
	}
	wantMoney(t, w.reconciles(t)["summary"].(M), M{"expired_cents": 20000, "organizer_cents": 52000, "etickets_cents": 0})
}

func TestSelfManagedTerms(t *testing.T) {
	org, tok := organizer(t)
	path := "/organizers/" + org + "/free-pass"
	wantCode(t, "missing", must(t, 400, "PUT", path, admin, "", ownPlan(t, M{"plan_until": nil})))
	wantCode(t, "missing", must(t, 400, "PUT", path, admin, "", M{"free_pass": false, "self_managed": true, "plan_until": time.Now()}))
	must(t, 403, "PUT", path, tok, "", ownPlan(t, nil))

	// Um acordo misto: anuidade e comissão. A comissão continua a ser só da Etickets.
	must(t, 200, "PUT", path, admin, "", ownPlan(t, M{"commission_bp": 200}))
	b := eventBody("Com taxas")
	b["commission_bp"] = 0
	must(t, 403, "POST", "/events", tok, "", b)
	delete(b, "commission_bp")
	b["fee_during_value"], b["max_recharge_cents"], b["refund_window_hours"] = 300, 70000, 24
	e := must(t, 201, "POST", "/events", tok, "", b)
	wantMoney(t, e, M{"commission_bp": 200, "fee_during_value": 300, "fee_after_value": 2500, "max_recharge_cents": 70000, "refund_window_hours": 24})
	ev := id(e)
	wantMoney(t, must(t, 200, "PATCH", "/events/"+ev, tok, "", M{"pin_threshold_cents": 7}), M{"pin_threshold_cents": 7})
	must(t, 403, "PATCH", "/events/"+ev, tok, "", M{"commission_bp": 0})
	mpesa := id(must(t, 201, "POST", "/payment-methods", admin, "", M{"name": uniq("MP")}))
	r := must(t, 200, "PUT", "/events/"+ev+"/payment-methods", tok, "", M{"payment_methods": []M{{"payment_method_id": mpesa, "for_recharge": true}}})
	if len(r["payment_methods"].([]any)) != 1 {
		t.Fatalf("métodos: %v", r)
	}
	must(t, 403, "POST", "/payment-methods", tok, "", M{"name": "x"})

	// Fim da anuidade: nada de novo, mas o que está aberto funciona até ao fim.
	b = eventBody("Tarde demais")
	b["starts_at"], b["ends_at"] = time.Now().AddDate(2, 0, 0), time.Now().AddDate(2, 0, 1)
	wantCode(t, "plan_expired", must(t, 409, "POST", "/events", tok, "", b))
	wantCode(t, "plan_expired", must(t, 409, "PATCH", "/events/"+ev, tok, "", M{"starts_at": b["starts_at"], "ends_at": b["ends_at"]}))
	draft := id(must(t, 201, "POST", "/events", admin, "", M{"organizer_id": org, "name": "Rascunho", "starts_at": time.Now(), "ends_at": time.Now().Add(time.Hour)}))
	must(t, 200, "PUT", path, admin, "", ownPlan(t, M{"plan_until": time.Now().Add(-time.Minute)}))
	wantCode(t, "plan_expired", must(t, 409, "POST", "/events", tok, "", eventBody("Novo")))
	wantCode(t, "plan_expired", must(t, 409, "POST", "/events/"+draft+"/activate", tok, "", nil))
	must(t, 200, "PATCH", "/events/"+ev, tok, "", M{"name": "Continua", "starts_at": time.Now().Add(-time.Hour)})
	member(t, tok, "recharge_operator", nil)

	// Não se retira a gestão própria com dinheiro a circular.
	wantCode(t, "events_running", must(t, 409, "PUT", path, admin, "", M{"free_pass": false}))
	wantCode(t, "events_running", must(t, 409, "PUT", path, admin, "", pass(t, nil)))
	must(t, 200, "POST", "/events/"+ev+"/close", tok, "", nil)
	wantCode(t, "events_running", must(t, 409, "PUT", path, admin, "", M{"free_pass": false}))
	if err := db.Exec("UPDATE events SET closed_at = now() - interval '25 hours' WHERE id = ?", ev).Error; err != nil {
		t.Fatal(err)
	}
	uid, _, _ := member(t, tok, "recharge_operator", nil)
	must(t, 200, "PUT", path, admin, "", pass(t, nil))
	must(t, 200, "PATCH", "/users/"+uid, tok, "", M{"active": false}) // ainda pode dispensar a equipa
	must(t, 403, "POST", "/users", tok, "", M{"username": uniq("x"), "password": "password-1", "role": "recharge_operator"})
	must(t, 200, "GET", "/cash-sessions", tok, "", nil) // o histórico continua a ser dele
	if must(t, 201, "POST", "/events", tok, "", eventBody("Normal"))["self_managed"] != false {
		t.Fatal("evento novo ficou com o plano antigo")
	}
	if err := db.Exec("UPDATE events SET self_managed = false WHERE id = ?", ev).Error; err == nil {
		t.Fatal("a base de dados deixou mudar o plano de um evento aberto")
	}
}

// Dois organizadores em gestão própria e a Etickets: ninguém toca no dinheiro dos outros.
func TestSelfManagedIsolation(t *testing.T) {
	a, _ := selfManaged(t, nil)
	b, tokB := selfManaged(t, nil)
	et := newWorld(t, nil)
	a.openCash(t, 0)
	b.openCash(t, 0)
	k := newCard(t)
	ok2(t, 201)(a.recharge(k, 50000))
	ok2(t, 201)(b.recharge(k, 20000))
	ok2(t, 201)(et.recharge(k, 10000))

	// O mesmo cartão tem um saldo em cada evento.
	for _, x := range []struct {
		w    world
		want float64
	}{{a, 50000}, {b, 20000}, {et, 10000}} {
		if got := x.w.balance(t, k); got != x.want {
			t.Fatalf("saldo %v, esperava %v", got, x.want)
		}
	}

	// Equipa errada no terminal: nem recargas, nem saldo, nem PIN, nem códigos, nem caixa.
	for _, x := range []struct{ user, key, method string }{
		{b.cashier, a.rechargeKey, a.method}, {et.cashier, a.rechargeKey, a.method}, {et.super, a.rechargeKey, a.method},
		{a.cashier, et.rechargeKey, et.method}, {a.super, et.rechargeKey, et.method}} {
		key := func() string { return uuid.NewString() }
		for _, r := range []struct {
			method, path string
			body         any
		}{
			{"GET", "/pos/session", nil},
			{"POST", "/pos/cards/lookup", k.nfc()},
			{"POST", "/pos/cards/codes", k.nfc()},
			{"POST", "/pos/cards/pin", M{"card": k.nfc(), "pin": "1234"}},
			{"POST", "/pos/recharges", M{"idempotency_key": key(), "card": k.nfc(), "amount_cents": 1000, "payment_method_id": x.method}},
			{"POST", "/pos/refunds/quote", M{"card": k.nfc()}},
			{"POST", "/pos/refunds", M{"idempotency_key": key(), "card": k.nfc(), "payment_method_id": x.method, "expected_payout_cents": 1}},
			{"POST", "/pos/transactions/" + uuid.NewString() + "/reverse", M{"idempotency_key": key(), "reason": "engano"}},
			{"POST", "/pos/cash/open", M{"idempotency_key": key(), "opening_cents": 0}},
		} {
			code, out := call(r.method, r.path, x.user, x.key, r.body)
			if code != 403 || out["code"] != "wrong_team" {
				t.Fatalf("%s %s: %d %v", r.method, r.path, code, out)
			}
		}
	}

	// No painel, cada um só vê e mexe no seu.
	cashOf := func(w world) string {
		return must(t, 200, "GET", "/cash-sessions?event_id="+w.event, admin, "", nil)["cash_sessions"].([]any)[0].(M)["id"].(string)
	}
	note := counts(M{b.method: 0})
	note["note"] = "tentativa"
	for _, token := range []string{tokB, b.super} {
		for _, other := range []world{a, et} {
			must(t, 404, "GET", "/cash-sessions/"+cashOf(other), token, "", nil)
			must(t, 404, "POST", "/cash-sessions/"+cashOf(other)+"/close", token, "", note)
			must(t, 404, "POST", "/cash-sessions/"+cashOf(other)+"/review", token, "", M{"note": "tentativa"})
			must(t, 404, "GET", "/events/"+other.event+"/report", token, "", nil)
			for _, p := range []string{"/cash-sessions?event_id=", "/transactions?event_id="} {
				if n := must(t, 200, "GET", p+other.event, token, "", nil)["total"]; n != 0.0 {
					t.Fatalf("viu %v em %s", n, p)
				}
			}
		}
		if n := must(t, 200, "GET", "/cash-sessions?organizer_id="+a.org, token, "", nil)["total"]; n != 0.0 {
			t.Fatalf("viu %v caixas", n)
		}
	}
	must(t, 404, "POST", "/events/"+a.event+"/close", tokB, "", nil)
	must(t, 404, "PUT", "/events/"+a.event+"/payment-methods", tokB, "", M{"payment_methods": []M{}})
	must(t, 404, "PATCH", "/terminals/"+a.rechargeTerminalRef, tokB, "", M{"event_id": b.event})
	must(t, 404, "POST", "/terminals/"+a.rechargeTerminalRef+"/activation-code", tokB, "", nil)
	must(t, 404, "PATCH", "/terminals/"+b.rechargeTerminalRef, tokB, "", M{"event_id": a.event})
	must(t, 403, "PATCH", "/terminals/"+b.salesTerminal, tokB, "", M{"event_id": b.event})
	wantCode(t, "cash_open", must(t, 409, "PATCH", "/terminals/"+b.rechargeTerminalRef, tokB, "", M{"remove_event": true}))
	must(t, 403, "POST", "/terminals", tokB, "", M{"code": "X", "type": "recharge"})
	for _, role := range []string{"admin", "organizer"} {
		must(t, 403, "POST", "/users", tokB, "", M{"username": uniq("x"), "password": "password-1", "role": role})
	}
	must(t, 400, "POST", "/users", admin, "", M{"username": uniq("x"), "password": "password-1", "role": "admin", "organizer_id": a.org})
	must(t, 403, "POST", "/users", admin, "", M{"username": uniq("x"), "password": "password-1", "role": "supervisor", "organizer_id": et.org})
}

// Quem passa a gestão própria com um evento aberto pela Etickets não ganha acesso a esse dinheiro.
func TestPlanChangeKeepsOpenEvents(t *testing.T) {
	w := newWorld(t, nil)
	_, _, tok := user(t, "organizer", M{"organizer_id": w.org})
	must(t, 403, "GET", "/cash-sessions", tok, "", nil)
	must(t, 403, "POST", "/terminals/"+w.salesTerminal+"/activation-code", tok, "", nil)
	must(t, 200, "PUT", "/organizers/"+w.org+"/free-pass", admin, "", ownPlan(t, nil))
	k := newCard(t)
	ok2(t, 201)(w.recharge(k, 10000)) // a Etickets continua a trabalhar nele

	r := must(t, 200, "GET", "/events/"+w.event+"/report", tok, "", nil)
	if _, seen := r["summary"].(M)["recharges_cents"]; seen || r["by_payment_method"] != nil {
		t.Fatalf("viu o dinheiro da Etickets: %v", r)
	}
	if n := must(t, 200, "GET", "/transactions", tok, "", nil)["total"]; n != 0.0 {
		t.Fatalf("viu %v recargas", n)
	}
	if n := must(t, 200, "GET", "/cash-sessions", tok, "", nil)["total"]; n != 0.0 {
		t.Fatalf("viu %v caixas", n)
	}
	must(t, 403, "POST", "/events/"+w.event+"/close", tok, "", nil)
	must(t, 403, "PUT", "/events/"+w.event+"/payment-methods", tok, "", M{"payment_methods": []M{}})
	must(t, 403, "PATCH", "/events/"+w.event, tok, "", M{"fee_during_value": 1})
	must(t, 404, "PATCH", "/terminals/"+w.rechargeTerminalRef, tok, "", M{"remove_event": true})
	must(t, 404, "POST", "/terminals/"+w.rechargeTerminalRef+"/activation-code", tok, "", nil)
	if n := len(must(t, 200, "GET", "/terminals", tok, "", nil)["terminals"].([]any)); n != 1 {
		t.Fatalf("viu %d terminais", n)
	}
	// Um terminal seu também não pode ir para esse evento.
	mine := id(must(t, 201, "POST", "/terminals", admin, "", M{"code": uniq("T"), "type": "recharge", "organizer_id": w.org}))
	must(t, 403, "PATCH", "/terminals/"+mine, tok, "", M{"event_id": w.event})

	// Um rascunho aprovado pela Etickets segue o plano actual.
	e := id(must(t, 201, "POST", "/events", admin, "", M{"organizer_id": w.org, "name": "Novo", "starts_at": time.Now(), "ends_at": time.Now().Add(time.Hour)}))
	if must(t, 200, "POST", "/events/"+e+"/activate", admin, "", nil)["self_managed"] != true {
		t.Fatal("o evento não ficou em gestão própria")
	}
}
