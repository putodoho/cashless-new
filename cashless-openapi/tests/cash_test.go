package tests

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

// cashMethod é o método "dinheiro vivo" que a migração garante existir.
func cashMethod(t *testing.T) string {
	t.Helper()
	found := ""
	for _, m := range must(t, 200, "GET", "/payment-methods", admin, "", nil)["payment_methods"].([]any) {
		if m.(M)["is_cash"] == true {
			if found != "" {
				t.Fatal("há mais do que um método em dinheiro vivo")
			}
			found = id(m.(M))
		}
	}
	if found == "" {
		t.Fatal("falta o método em dinheiro vivo")
	}
	return found
}

// withCash dá ao evento Dinheiro e um método electrónico, com a caixa ainda fechada.
func withCash(t *testing.T, settings M) (w world, mpesa string) {
	t.Helper()
	w = newWorld(t, settings)
	s := must(t, 200, "GET", "/pos/session", w.cashier, w.rechargeKey, nil)["cash"].(M)
	mpesa = w.method
	w.closeCash(t, id(s), M{mpesa: 0})
	w.method = cashMethod(t)
	must(t, 200, "PUT", "/events/"+w.event+"/payment-methods", admin, "", M{"payment_methods": []M{
		{"payment_method_id": w.method, "for_recharge": true, "for_refund": true},
		{"payment_method_id": mpesa, "for_recharge": true, "for_refund": true}}})
	return w, mpesa
}

func counts(v M) M {
	rows := []M{}
	for k, n := range v {
		rows = append(rows, M{"payment_method_id": k, "counted_cents": n})
	}
	return M{"counts": rows}
}

func (w world) closeCash(t *testing.T, session string, v M) M {
	t.Helper()
	return must(t, 200, "POST", "/pos/cash/"+session+"/close", w.cashier, w.rechargeKey, counts(v))
}

func (w world) pay(k card, cents int, method string) (int, M) {
	return call("POST", "/pos/recharges", w.cashier, w.rechargeKey,
		M{"idempotency_key": uuid.NewString(), "card": k.nfc(), "amount_cents": cents, "payment_method_id": method})
}

func line(t *testing.T, r M, method string) M {
	t.Helper()
	for _, l := range r["lines"].([]any) {
		if l.(M)["payment_method_id"] == method {
			return l.(M)
		}
	}
	t.Fatalf("sem linha para o método: %v", r)
	return nil
}

func wantMoney(t *testing.T, r M, want M) {
	t.Helper()
	for k, v := range want {
		if r[k] != float64(v.(int)) {
			t.Fatalf("%s: esperava %v, veio %v em %v", k, v, r[k], r)
		}
	}
}

func TestCashDay(t *testing.T) {
	w, mpesa := withCash(t, M{"fee_during_type": "percent", "fee_during_value": 1000})
	k := newCard(t)

	// Com a caixa fechada nada mexe em dinheiro.
	c, r := w.recharge(k, 1000)
	wantCode(t, "cash_closed", ok(t, 409, c, r))
	if s := must(t, 200, "GET", "/pos/session", w.cashier, w.rechargeKey, nil); s["cash"] != nil {
		t.Fatalf("caixa devia estar fechada: %v", s["cash"])
	}

	s := id(w.openCash(t, 200000))
	ok2(t, 201)(w.recharge(k, 50000))
	ok2(t, 201)(w.pay(k, 30000, mpesa))
	wrong := ok2(t, 201)(w.recharge(k, 7000))
	reverse := func(tx M) {
		must(t, 201, "POST", "/pos/transactions/"+id(tx)+"/reverse", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "reason": "engano"})
	}
	reverse(wrong)
	// Cancelar uma compra devolve saldo ao cartão, não dinheiro: não mexe na caixa.
	reverse(ok2(t, 201)(w.buy(k.nfc(), 1, nil)))
	must(t, 201, "POST", "/pos/refunds", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "card": k.nfc(),
		"payment_method_id": w.method, "expected_payout_cents": 72000}) // 800,00 menos 10%

	// Antes do fecho o terminal nunca recebe o valor esperado.
	raw, _ := json.Marshal(must(t, 200, "GET", "/pos/session", w.cashier, w.rechargeKey, nil)["cash"])
	for _, secret := range []string{"expected", "recharged", "refunded", "movements"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("a sessão revela %s: %s", secret, raw)
		}
	}
	post := func(v M) (int, M) { return call("POST", "/pos/cash/"+s+"/close", w.cashier, w.rechargeKey, counts(v)) }
	c, r = post(M{w.method: 100})
	wantCode(t, "count_missing", ok(t, 400, c, r))
	if strings.ContainsAny(r["error"].(string), "0123456789") && !strings.Contains(r["error"].(string), "Dinheiro") {
		t.Fatalf("a recusa não pode mostrar valores: %v", r)
	}
	c, r = post(M{w.method: -1, mpesa: 0})
	wantCode(t, "invalid_count", ok(t, 400, c, r))
	c, r = post(M{w.method: 1, mpesa: 0, uuid.NewString(): 5})
	wantCode(t, "invalid_count", ok(t, 400, c, r))

	// Dinheiro: 2000 + 500 + 70 − 70 − 720 = 1780. M-Pesa: 300.
	r = w.closeCash(t, s, M{w.method: 177000, mpesa: 30500})
	wantMoney(t, line(t, r, w.method), M{"opening_cents": 200000, "recharged_cents": 57000, "reversed_cents": 7000,
		"refunded_cents": 72000, "expected_cents": 178000, "counted_cents": 177000})
	wantMoney(t, line(t, r, mpesa), M{"opening_cents": 0, "expected_cents": 30000, "counted_cents": 30500})
	wantMoney(t, r, M{"missing_cents": 1000, "extra_cents": 500}) // uma não esconde a outra

	// Repetir o fecho dá o mesmo resultado; emendar os valores não é possível.
	w.closeCash(t, s, M{w.method: 177000, mpesa: 30500})
	c, r = post(M{w.method: 178000, mpesa: 30000})
	wantCode(t, "cash_already_closed", ok(t, 409, c, r))
	if last := must(t, 200, "GET", "/pos/cash/last", w.cashier, w.rechargeKey, nil); id(last) != s {
		t.Fatalf("último fecho errado: %v", last)
	}
	c, r = w.recharge(k, 1000)
	wantCode(t, "cash_closed", ok(t, 409, c, r))

	// Painel: diferenças por operador, e explicação sem mudar valores.
	list := must(t, 200, "GET", "/cash-sessions?status=different&event_id="+w.event, w.super, "", nil)
	if list["total"].(float64) != 1 {
		t.Fatalf("lista: %v", list)
	}
	wantMoney(t, list["operators"].([]any)[0].(M), M{"sessions": 1, "open": 0, "missing_cents": 1000, "extra_cents": 500})
	r = must(t, 200, "POST", "/cash-sessions/"+s+"/review", w.super, "", M{"note": "troco mal dado"})
	if r["review_note"] != "troco mal dado" || r["missing_cents"].(float64) != 1000 {
		t.Fatalf("revisão: %v", r)
	}
	w.reconciles(t)
}

func TestCashOpeningRules(t *testing.T) {
	w, mpesa := withCash(t, nil)
	key := uuid.NewString()
	open := func(token, terminal string, cents any, key string) (int, M) {
		return call("POST", "/pos/cash/open", token, terminal, M{"idempotency_key": key, "opening_cents": cents})
	}
	ok2(t, 400)(open(w.cashier, w.rechargeKey, -1, uuid.NewString()))
	ok2(t, 400)(open(w.cashier, w.rechargeKey, nil, uuid.NewString()))
	ok2(t, 403)(open(w.seller, w.salesKey, 0, uuid.NewString()))

	// Resposta perdida: repetir a abertura não abre outra.
	var wg sync.WaitGroup
	ids := make([]string, 10)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, r := open(w.cashier, w.rechargeKey, 5000, key); c == 201 {
				ids[i] = id(r["cash"].(M))
			}
		}()
	}
	wg.Wait()
	for _, x := range ids {
		if x == "" || x != ids[0] {
			t.Fatalf("aberturas repetidas: %v", ids)
		}
	}
	c, r := open(w.cashier, w.rechargeKey, 5000, uuid.NewString())
	wantCode(t, "cash_already_open", ok(t, 409, c, r))
	_, key2 := terminal(t, M{"type": "recharge", "event_id": w.event})
	c, r = open(w.cashier, key2, 0, uuid.NewString())
	wantCode(t, "cash_open_elsewhere", ok(t, 409, c, r))

	// Outro operador não usa nem fecha a caixa alheia.
	_, _, other := user(t, "recharge_operator", nil)
	k := newCard(t)
	c, r = call("POST", "/pos/recharges", other, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "card": k.nfc(), "amount_cents": 100, "payment_method_id": w.method})
	wantCode(t, "cash_other_operator", ok(t, 409, c, r))
	if s := must(t, 200, "GET", "/pos/session", other, w.rechargeKey, nil)["cash"].(M); s["mine"] != false {
		t.Fatalf("a caixa não é deste operador: %v", s)
	}
	must(t, 404, "POST", "/pos/cash/"+ids[0]+"/close", other, w.rechargeKey, counts(M{w.method: 5000, mpesa: 0}))
	must(t, 403, "GET", "/cash-sessions", w.cashier, "", nil)
	must(t, 403, "GET", "/cash-sessions/"+ids[0], w.cashier, "", nil)

	// O terminal não muda de evento com dinheiro lá dentro.
	next := newWorld(t, nil)
	wantCode(t, "cash_open", must(t, 409, "PATCH", "/terminals/"+w.rechargeTerminalRef, admin, "", M{"event_id": next.event}))
	wantCode(t, "cash_not_closed", must(t, 409, "POST", "/cash-sessions/"+ids[0]+"/review", admin, "", M{"note": "antes do fecho"}))

	// O operador foi embora: a Etickets fecha no painel, com motivo.
	b := counts(M{w.method: 5000, mpesa: 0})
	must(t, 400, "POST", "/cash-sessions/"+ids[0]+"/close", w.super, "", b)
	b["note"] = "terminal avariado"
	r = must(t, 200, "POST", "/cash-sessions/"+ids[0]+"/close", w.super, "", b)
	wantMoney(t, r, M{"missing_cents": 0, "extra_cents": 0})
	must(t, 200, "PATCH", "/terminals/"+w.rechargeTerminalRef, admin, "", M{"event_id": next.event})
}

// Fechar enquanto entram recargas: cada recarga ou está no fecho, ou é recusada.
func TestCashCloseDuringRecharges(t *testing.T) {
	w, mpesa := withCash(t, nil)
	s := id(w.openCash(t, 0))
	cards := make([]card, 8)
	for i := range cards {
		cards[i] = newCard(t)
	}
	var wg sync.WaitGroup
	var in atomic.Int64
	started := make(chan struct{}, 200)
	for _, k := range cards {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				if c, r := w.recharge(k, 100); c == 201 {
					in.Add(100)
				} else if r["code"] != "cash_closed" {
					t.Errorf("recusa inesperada: %d %v", c, r)
				}
				started <- struct{}{}
			}
		}()
	}
	for range 40 {
		<-started
	}
	r := w.closeCash(t, s, M{w.method: 0, mpesa: 0})
	wg.Wait()
	if got := line(t, r, w.method)["expected_cents"].(float64); got != float64(in.Load()) || got == 0 || got == 20000 {
		t.Fatalf("o fecho tem %v, entraram %v", got, in.Load())
	}
	after := must(t, 200, "GET", "/cash-sessions/"+s, admin, "", nil)
	if line(t, after, w.method)["expected_cents"] != line(t, r, w.method)["expected_cents"] {
		t.Fatal("entrou dinheiro depois do fecho")
	}
	w.reconciles(t)
}

func TestCashAfterEventCloses(t *testing.T) {
	w, mpesa := withCash(t, nil)
	k := newCard(t)
	s := id(w.openCash(t, 10000))
	ok2(t, 201)(w.pay(k, 20000, mpesa))
	must(t, 200, "POST", "/events/"+w.event+"/close", admin, "", nil)
	refund := func(c card, cents int) {
		q := must(t, 200, "POST", "/pos/refunds/quote", w.cashier, w.rechargeKey, M{"card": c.nfc()})
		must(t, 201, "POST", "/pos/refunds", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "card": c.nfc(),
			"payment_method_id": mpesa, "expected_payout_cents": q["payout_cents"]})
	}
	// Fecha e volta a abrir para as devoluções das horas seguintes: sai mais do que entra.
	w.closeCash(t, s, M{w.method: 10000, mpesa: 20000})
	s = id(w.openCash(t, 0))
	refund(k, 20000)
	r := w.closeCash(t, s, M{w.method: 0, mpesa: -20000})
	wantMoney(t, r, M{"missing_cents": 0, "extra_cents": 0})
	// Passado o prazo já não se abre; mas fechar é sempre possível.
	s = id(w.openCash(t, 0))
	if err := db.Exec("UPDATE events SET closed_at = now() - interval '30 days' WHERE id = ?", w.event).Error; err != nil {
		t.Fatal(err)
	}
	w.closeCash(t, s, M{w.method: 0, mpesa: 0})
	wantCode(t, "event_not_active", must(t, 409, "POST", "/pos/cash/open", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "opening_cents": 0}))
}

// As garantias que não dependem do código da API.
func TestCashIsProtectedByDatabase(t *testing.T) {
	w, mpesa := withCash(t, nil)
	k := newCard(t)
	s := id(w.openCash(t, 100))
	tx := id(ok2(t, 201)(w.recharge(k, 100)))
	copyTx := `INSERT INTO transactions (type, wallet_id, event_id, terminal_id, operator_id, amount_cents, delta_cents, balance_after_cents,
		payment_method_id, identified_by, idempotency_key, request_hash, cash_session_id)
		SELECT type, wallet_id, event_id, terminal_id, ?, amount_cents, delta_cents, balance_after_cents,
		payment_method_id, identified_by, gen_random_uuid(), request_hash, ? FROM transactions WHERE id = ?`
	var operator string
	db.Raw("SELECT operator_id FROM cash_sessions WHERE id = ?", s).Scan(&operator)
	if err := db.Exec(copyTx, operator, nil, tx).Error; err == nil || !strings.Contains(err.Error(), "check") {
		t.Fatalf("recarga sem caixa: %v", err)
	}
	if err := db.Exec(copyTx, w.sellerID, s, tx).Error; err == nil || !strings.Contains(err.Error(), "foreign key") {
		t.Fatalf("recarga na caixa de outro operador: %v", err)
	}
	if db.Exec("UPDATE cash_sessions SET opening_cents = 0 WHERE id = ?", s).Error == nil {
		t.Fatal("o troco inicial foi alterado")
	}
	w.closeCash(t, s, M{w.method: 200, mpesa: 0})
	for _, q := range []string{"UPDATE cash_sessions SET closed_at = NULL, closed_by = NULL WHERE id = ?", "DELETE FROM cash_sessions WHERE id = ?",
		"UPDATE cash_counts SET counted_cents = 0 WHERE cash_session_id = ?", "DELETE FROM cash_counts WHERE cash_session_id = ?"} {
		if db.Exec(q, s).Error == nil {
			t.Errorf("a base de dados aceitou: %s", q)
		}
	}
}
