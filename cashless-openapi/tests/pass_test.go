package tests

import (
	"testing"

	"github.com/google/uuid"
)

func pass(t *testing.T, extra M) M {
	b := M{"free_pass": true, "commission_bp": 700, "refund_window_hours": 6, "fee_during_type": "percent", "fee_during_value": 1000,
		"fee_after_type": "fixed", "fee_after_value": 2500,
		"payment_methods": []M{{"payment_method_id": cashMethod(t), "for_recharge": true, "for_refund": true}}}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func TestFreePass(t *testing.T) {
	org, tok := organizer(t)
	pre := id(must(t, 201, "POST", "/events", tok, "", eventBody("Antes do passe")))
	must(t, 403, "POST", "/events/"+pre+"/activate", tok, "", nil)

	path := "/organizers/" + org + "/free-pass"
	must(t, 403, "PUT", path, tok, "", pass(t, nil)) // ninguém dá o passe a si próprio
	wantCode(t, "missing", must(t, 400, "PUT", path, admin, "", M{"free_pass": true}))
	wantCode(t, "missing", must(t, 400, "PUT", path, admin, "", pass(t, M{"payment_methods": []M{}})))
	must(t, 400, "PUT", path, admin, "", pass(t, M{"fee_during_value": 10001}))
	o := must(t, 200, "PUT", path, admin, "", pass(t, nil))
	if o["free_pass"] != true || len(o["payment_methods"].([]any)) != 1 {
		t.Fatalf("passe: %v", o)
	}
	if must(t, 200, "GET", "/auth/me", tok, "", nil)["free_pass"] != true {
		t.Fatal("o painel não sabe do passe")
	}

	// O evento nasce aberto, com as condições acordadas; ele continua sem as poder escolher.
	b := eventBody("Com passe")
	b["commission_bp"] = 0
	must(t, 403, "POST", "/events", tok, "", b)
	e := must(t, 201, "POST", "/events", tok, "", eventBody("Com passe"))
	if e["status"] != "active" || e["fee_after_type"] != "fixed" {
		t.Fatalf("evento: %v", e)
	}
	wantMoney(t, e, M{"commission_bp": 700, "refund_window_hours": 6, "fee_during_value": 1000, "fee_after_value": 2500})
	ev := id(e)
	if n := len(must(t, 200, "GET", "/events/"+ev+"/payment-methods", tok, "", nil)["payment_methods"].([]any)); n != 1 {
		t.Fatalf("métodos: %d", n)
	}
	must(t, 200, "PATCH", "/events/"+ev, tok, "", M{"name": "Novo nome"})
	must(t, 403, "PATCH", "/events/"+ev, tok, "", M{"commission_bp": 0})
	must(t, 403, "POST", "/events/"+ev+"/close", tok, "", nil)
	must(t, 403, "POST", "/events/"+pre+"/activate", tok, "", M{"commission_bp": 1})
	wantMoney(t, must(t, 200, "POST", "/events/"+pre+"/activate", tok, "", nil), M{"commission_bp": 700})
	wantCode(t, "invalid_state", must(t, 409, "POST", "/events/"+pre+"/activate", tok, "", nil))

	// Com terminais entregues pela Etickets, monta o bar e vende sem mais ninguém.
	bar := id(must(t, 201, "POST", "/bars", tok, "", M{"name": "Bar", "event_id": ev}))
	bar2 := id(must(t, 201, "POST", "/bars", tok, "", M{"name": "Bar 2", "event_id": ev}))
	product := id(must(t, 201, "POST", "/products", tok, "", M{"name": "Cerveja", "price_cents": 10000}))
	must(t, 200, "PUT", "/bars/"+bar+"/products/"+product, tok, "", M{})
	name := uniq("vend")
	seller := id(must(t, 201, "POST", "/users", tok, "", M{"username": name, "password": "password-1", "role": "seller"}))
	must(t, 200, "PUT", "/bars/"+bar+"/users/"+seller, tok, "", nil)
	tid, key := terminal(t, M{"type": "sales", "organizer_id": org})
	w := world{event: ev, bar: bar, product: product, method: cashMethod(t), salesKey: key}
	w.seller = must(t, 200, "POST", "/auth/login", "", "", M{"username": name, "password": "password-1"})["token"].(string)
	must(t, 403, "GET", "/pos/session", w.seller, key, nil) // ainda sem bar
	must(t, 200, "PATCH", "/terminals/"+tid, tok, "", M{"bar_id": bar2})
	must(t, 200, "PATCH", "/terminals/"+tid, tok, "", M{"bar_id": bar})
	_, _, w.cashier = user(t, "recharge_operator", nil)
	rid, rkey := terminal(t, M{"type": "recharge", "event_id": ev})
	w.rechargeKey = rkey
	w.openCash(t, 0)
	k := newCard(t)
	ok2(t, 201)(w.recharge(k, 50000))
	ok2(t, 201)(w.buy(k.nfc(), 1, nil))
	wantMoney(t, w.reconciles(t)["summary"].(M), M{"sales_cents": 10000, "commission_cents": 700})

	// Limites: só o bar, só os seus, só vendas.
	other := newWorld(t, nil)
	must(t, 404, "PATCH", "/terminals/"+tid, tok, "", M{"bar_id": other.bar})
	must(t, 404, "PATCH", "/terminals/"+other.salesTerminal, tok, "", M{"bar_id": bar})
	must(t, 404, "PATCH", "/terminals/"+rid, tok, "", M{"remove_bar": true})
	for _, x := range []M{{"active": false}, {"event_id": ev}, {"organizer_id": other.org}} {
		must(t, 403, "PATCH", "/terminals/"+tid, tok, "", x)
	}
	must(t, 403, "POST", "/terminals/"+tid+"/activation-code", tok, "", nil)
	free, _ := terminal(t, M{"type": "sales"})
	must(t, 404, "PATCH", "/terminals/"+free, tok, "", M{"bar_id": bar}) // não lhe foi entregue
	if n := len(must(t, 200, "GET", "/terminals", tok, "", nil)["terminals"].([]any)); n != 1 {
		t.Fatalf("viu %d terminais", n)
	}
	must(t, 200, "PATCH", "/terminals/"+tid, tok, "", M{"remove_bar": true})

	// A Etickets entrega-o a outro: deixa de ser deste.
	must(t, 200, "PATCH", "/terminals/"+tid, admin, "", M{"organizer_id": other.org})
	must(t, 404, "PATCH", "/terminals/"+tid, tok, "", M{"bar_id": bar})
	wantCode(t, "cash_open", must(t, 409, "PATCH", "/terminals/"+rid, admin, "", M{"organizer_id": other.org}))
	if err := db.Exec("UPDATE terminals SET bar_id = ? WHERE id = ?", bar, tid).Error; err == nil {
		t.Fatal("a base de dados aceitou um terminal no bar de outro organizador")
	}

	// Quem só consulta não ganha nada com o passe; retirá-lo tem efeito imediato.
	viewer := uniq("ver")
	must(t, 201, "POST", "/users", tok, "", M{"username": viewer, "password": "password-1", "role": "organizer_viewer"})
	vt := must(t, 200, "POST", "/auth/login", "", "", M{"username": viewer, "password": "password-1"})["token"].(string)
	must(t, 403, "POST", "/events", vt, "", eventBody("x"))
	must(t, 403, "PATCH", "/terminals/"+uuid.NewString(), vt, "", M{"bar_id": bar})
	must(t, 200, "PUT", path, admin, "", M{"free_pass": false})
	if e := must(t, 201, "POST", "/events", tok, "", eventBody("Depois")); e["status"] != "draft" {
		t.Fatalf("sem passe devia ficar em rascunho: %v", e)
	}
	must(t, 409, "PATCH", "/events/"+ev, tok, "", M{"name": "x"})
	if r := w.reconciles(t); r["event"].(M)["status"] != "active" {
		t.Fatal("retirar o passe mexeu num evento aberto")
	}
}
