// Testes de integração contra um PostgreSQL real e temporário.
// Nunca usam DATABASE_URL nem o ficheiro .env.
package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cashless-system/config"
	"cashless-system/database"
	"cashless-system/handlers"
	"cashless-system/routes"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	db     *gorm.DB
	router http.Handler
	admin  string
	dsn    string
)

const adminPass = "admin-password-123"

type M = map[string]any

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	gin.SetMode(gin.TestMode)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	dir, err := os.MkdirTemp("", "cashless-pg")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().Version(embeddedpostgres.V14).
		Port(uint32(port)).RuntimePath(filepath.Join(dir, "run")).DataPath(filepath.Join(dir, "data")).
		Encoding("UTF8").Locale("C").StartTimeout(time.Minute).Logger(nil))
	if err := pg.Start(); err != nil {
		panic(err)
	}
	defer pg.Stop()
	dsn = fmt.Sprintf("postgres://postgres:postgres@127.0.0.1:%d/postgres?sslmode=disable", port)
	if db, err = database.Connect(dsn); err != nil {
		panic(err)
	}
	for i := 0; i < 2; i++ { // a segunda vez não pode fazer nada
		if err := database.Migrate(db); err != nil {
			panic(err)
		}
	}
	cfg := &config.Config{JWTSecret: strings.Repeat("s", 40), JWTExpiration: time.Hour, AdminUsername: "admin", AdminPassword: adminPass}
	if _, err := handlers.EnsureAdmin(db, cfg); err != nil {
		panic(err)
	}
	if router, err = routes.New(db, cfg); err != nil {
		panic(err)
	}
	_, r := call("POST", "/auth/login", "", "", M{"username": "admin", "password": adminPass})
	admin = r["token"].(string)
	return m.Run()
}

func call(method, path, token, terminal string, body any) (int, M) {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api/v2"+path, bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if terminal != "" {
		req.Header.Set("X-Terminal-Key", terminal)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	out := M{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func must(t *testing.T, want int, method, path, token, terminal string, body any) M {
	t.Helper()
	code, r := call(method, path, token, terminal, body)
	if code != want {
		t.Fatalf("%s %s: esperava %d, veio %d: %v", method, path, want, code, r)
	}
	return r
}

func wantCode(t *testing.T, want string, r M) {
	t.Helper()
	if r["code"] != want {
		t.Fatalf("esperava código %q, veio %v", want, r)
	}
}

func id(r M) string { return r["id"].(string) }

// world é um evento completo: bar, produto (100 MZN), vendedor, caixa e terminais.
type world struct {
	org, event, bar, product, method   string
	seller, sellerID, cashier, super   string
	superName, salesKey, rechargeKey   string
	salesTerminal, rechargeTerminalRef string
}

func uniq(p string) string { return p + strings.ReplaceAll(uuid.NewString(), "-", "")[:12] }

func user(t *testing.T, role string, extra M) (string, string, string) {
	t.Helper()
	name := uniq(role[:3])
	b := M{"username": name, "password": "password-1", "role": role}
	for k, v := range extra {
		b[k] = v
	}
	uid := id(must(t, 201, "POST", "/users", admin, "", b))
	return uid, name, must(t, 200, "POST", "/auth/login", "", "", M{"username": name, "password": "password-1"})["token"].(string)
}

func terminal(t *testing.T, body M) (string, string) {
	t.Helper()
	body["code"] = uniq("T")
	tid := id(must(t, 201, "POST", "/terminals", admin, "", body))
	code := must(t, 201, "POST", "/terminals/"+tid+"/activation-code", admin, "", nil)["activation_code"]
	key := must(t, 200, "POST", "/terminals/activate", "", "", M{"activation_code": code})["terminal_key"].(string)
	if c, _ := call("POST", "/terminals/activate", "", "", M{"activation_code": code}); c != 400 {
		t.Fatal("código de activação usado duas vezes")
	}
	return tid, key
}

func newWorld(t *testing.T, settings M) world {
	t.Helper()
	w := world{}
	w.org = id(must(t, 201, "POST", "/organizers", admin, "", M{"name": uniq("Org")}))
	ev := M{"organizer_id": w.org, "name": "Festa", "starts_at": time.Now(), "ends_at": time.Now().Add(8 * time.Hour)}
	for k, v := range settings {
		ev[k] = v
	}
	w.event = id(must(t, 201, "POST", "/events", admin, "", ev))
	must(t, 200, "POST", "/events/"+w.event+"/activate", admin, "", nil)
	w.product = id(must(t, 201, "POST", "/products", admin, "", M{"organizer_id": w.org, "name": "Cerveja", "price_cents": 10000}))
	w.bar = id(must(t, 201, "POST", "/bars", admin, "", M{"organizer_id": w.org, "event_id": w.event, "name": "Bar"}))
	must(t, 200, "PUT", "/bars/"+w.bar+"/products/"+w.product, admin, "", M{})
	w.sellerID, _, w.seller = user(t, "seller", nil)
	must(t, 200, "PUT", "/bars/"+w.bar+"/users/"+w.sellerID, admin, "", nil)
	_, _, w.cashier = user(t, "recharge_operator", nil)
	_, w.superName, w.super = user(t, "supervisor", M{"pin": "4321"})
	w.method = id(must(t, 201, "POST", "/payment-methods", admin, "", M{"name": uniq("Dinheiro")}))
	must(t, 200, "PUT", "/events/"+w.event+"/payment-methods", admin, "",
		M{"payment_methods": []M{{"payment_method_id": w.method, "for_recharge": true, "for_refund": true}}})
	w.salesTerminal, w.salesKey = terminal(t, M{"type": "sales", "bar_id": w.bar})
	w.rechargeTerminalRef, w.rechargeKey = terminal(t, M{"type": "recharge", "event_id": w.event})
	w.openCash(t, 0)
	return w
}

type card struct{ id, number, uid, qr string }

func newCard(t *testing.T) card {
	t.Helper()
	uid := "1A" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:6])
	r := must(t, 201, "POST", "/cards", admin, "", M{"nfc_uid": uid})
	return card{id(r), r["card_number"].(string), uid, r["qr_code"].(string)}
}

func (k card) nfc() M { return M{"by": "nfc", "value": k.uid} }

func (w world) recharge(k card, cents int) (int, M) {
	return call("POST", "/pos/recharges", w.cashier, w.rechargeKey,
		M{"idempotency_key": uuid.NewString(), "card": k.nfc(), "amount_cents": cents, "payment_method_id": w.method})
}

func (w world) buy(ref M, qty int, extra M) (int, M) {
	b := M{"idempotency_key": uuid.NewString(), "card": ref, "expected_total_cents": qty * 10000,
		"items": []M{{"product_id": w.product, "quantity": qty}}}
	for k, v := range extra {
		b[k] = v
	}
	return call("POST", "/pos/purchases", w.seller, w.salesKey, b)
}

func (w world) openCash(t *testing.T, cents int) M {
	t.Helper()
	return must(t, 201, "POST", "/pos/cash/open", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "opening_cents": cents})["cash"].(M)
}

func (w world) balance(t *testing.T, k card) float64 {
	t.Helper()
	return must(t, 200, "POST", "/pos/cards/lookup", w.cashier, w.rechargeKey, k.nfc())["balance_cents"].(float64)
}

func (w world) reconciles(t *testing.T) M {
	t.Helper()
	r := must(t, 200, "GET", "/events/"+w.event+"/report", admin, "", nil)
	s := r["summary"].(M)
	if s["difference_cents"].(float64) != 0 || s["wallets_with_difference"].(float64) != 0 {
		t.Fatalf("o relatório não bate certo: %v", s)
	}
	return r
}

func ok(t *testing.T, want, code int, r M) M {
	t.Helper()
	if code != want {
		t.Fatalf("esperava %d, veio %d: %v", want, code, r)
	}
	return r
}

func TestLoginAndSessions(t *testing.T) {
	wantCode(t, "invalid_credentials", must(t, 401, "POST", "/auth/login", "", "", M{"username": "admin", "password": "qualquer"}))
	must(t, 401, "GET", "/users", "", "", nil)
	uid, name, tok := user(t, "supervisor", nil)
	must(t, 200, "GET", "/auth/me", tok, "", nil)
	must(t, 403, "POST", "/organizers", tok, "", M{"name": "x"})
	must(t, 200, "PATCH", "/users/"+uid, admin, "", M{"active": false})
	must(t, 401, "GET", "/auth/me", tok, "", nil)
	must(t, 200, "PATCH", "/users/"+uid, admin, "", M{"active": true, "password": "password-2"})
	must(t, 401, "GET", "/auth/me", tok, "", nil) // password nova invalida a sessão
	for i := 0; i < 9; i++ {
		call("POST", "/auth/login", "", "", M{"username": name, "password": "errada"})
	}
	call("POST", "/auth/login", "", "", M{"username": name, "password": "errada"})
	must(t, 429, "POST", "/auth/login", "", "", M{"username": name, "password": "password-2"})
}

func TestNoDoubleSpend(t *testing.T) {
	w, k := newWorld(t, nil), newCard(t)
	ok2(t, 201)(w.recharge(k, 50000)) // chega para 5 cervejas
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _ := w.buy(k.nfc(), 1, nil)
			mu.Lock()
			codes[c]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if codes[201] != 5 || codes[409] != 25 || w.balance(t, k) != 0 {
		t.Fatalf("resultado: %v, saldo %v", codes, w.balance(t, k))
	}
	w.reconciles(t)
}

func ok2(t *testing.T, want int) func(int, M) M {
	return func(code int, r M) M { t.Helper(); return ok(t, want, code, r) }
}

func TestConcurrentRechargesAndRetries(t *testing.T) {
	w, k := newWorld(t, nil), newCard(t)
	var wg sync.WaitGroup
	key := uuid.NewString()
	ids := make([]string, 20)
	for i := range ids {
		wg.Add(2)
		go func() { // mesma chave: conta uma só vez
			defer wg.Done()
			_, r := call("POST", "/pos/recharges", w.cashier, w.rechargeKey, M{"idempotency_key": key, "card": k.nfc(), "amount_cents": 1000, "payment_method_id": w.method})
			ids[i], _ = r["id"].(string)
		}()
		go func() { defer wg.Done(); w.recharge(k, 100) }() // chaves diferentes: contam todas
	}
	wg.Wait()
	for _, x := range ids {
		if x == "" || x != ids[0] {
			t.Fatalf("repetições devolveram transacções diferentes: %v", ids)
		}
	}
	if b := w.balance(t, k); b != 1000+20*100 {
		t.Fatalf("saldo %v", b)
	}
	c, r := call("POST", "/pos/recharges", w.cashier, w.rechargeKey, M{"idempotency_key": key, "card": k.nfc(), "amount_cents": 9999, "payment_method_id": w.method})
	wantCode(t, "idempotency_conflict", ok(t, 409, c, r))
	w.reconciles(t)
}

func TestBalanceIsPerEvent(t *testing.T) {
	a, b, k := newWorld(t, nil), newWorld(t, nil), newCard(t)
	ok2(t, 201)(a.recharge(k, 50000))
	c, r := b.buy(k.nfc(), 1, nil)
	wantCode(t, "no_wallet", ok(t, 409, c, r))
	ok2(t, 201)(b.recharge(k, 10000))
	ok2(t, 201)(b.buy(k.nfc(), 1, nil))
	if a.balance(t, k) != 50000 || b.balance(t, k) != 0 {
		t.Fatal("os saldos misturaram-se")
	}
	// O caixa de um evento não vê nem cancela transacções do outro.
	tx := ok2(t, 201)(a.recharge(k, 100))
	c, r = call("POST", "/pos/transactions/"+id(tx)+"/reverse", b.cashier, b.rechargeKey, M{"idempotency_key": uuid.NewString(), "reason": "engano"})
	wantCode(t, "transaction_not_found", ok(t, 404, c, r))
}

func TestBarPricesAndPermissions(t *testing.T) {
	w, k := newWorld(t, nil), newCard(t)
	ok2(t, 201)(w.recharge(k, 100000))
	must(t, 200, "PUT", "/bars/"+w.bar+"/products/"+w.product, admin, "", M{"price_cents": 15000})
	c, r := w.buy(k.nfc(), 1, nil)
	wantCode(t, "price_changed", ok(t, 409, c, r))
	r = ok2(t, 201)(w.buy(k.nfc(), 1, M{"expected_total_cents": 15000}))
	must(t, 200, "PATCH", "/products/"+w.product, admin, "", M{"price_cents": 99900})
	if r["balance_after_cents"].(float64) != 85000 {
		t.Fatalf("saldo: %v", r)
	}
	must(t, 200, "DELETE", "/bars/"+w.bar+"/products/"+w.product, admin, "", nil)
	c, r = w.buy(k.nfc(), 1, M{"expected_total_cents": 15000})
	wantCode(t, "product_unavailable", ok(t, 409, c, r))

	_, _, other := user(t, "seller", nil)
	body := M{"idempotency_key": uuid.NewString(), "card": k.nfc(), "expected_total_cents": 1, "items": []M{{"product_id": w.product, "quantity": 1}}}
	c, r = call("POST", "/pos/purchases", other, w.salesKey, body)
	wantCode(t, "not_assigned", ok(t, 403, c, r))
	must(t, 403, "POST", "/pos/purchases", w.cashier, w.salesKey, body)
	must(t, 401, "POST", "/pos/purchases", w.seller, "", body)
	must(t, 200, "PATCH", "/terminals/"+w.salesTerminal, admin, "", M{"active": false})
	must(t, 401, "POST", "/pos/purchases", w.seller, w.salesKey, body)

	// Produto de outro organizador não entra no bar.
	x := newWorld(t, nil)
	r = must(t, 400, "PUT", "/bars/"+w.bar+"/products/"+x.product, admin, "", M{})
	wantCode(t, "invalid_relation", r)
}

func TestQRNumberAndPIN(t *testing.T) {
	w, k := newWorld(t, M{"pin_threshold_cents": 20000, "no_pin_daily_limit_cents": 30000}), newCard(t)
	ok2(t, 201)(w.recharge(k, 200000))
	qr, num := M{"by": "qr", "value": k.qr}, M{"by": "number", "value": k.number}
	c, r := w.buy(qr, 3, nil)
	wantCode(t, "pin_required", ok(t, 403, c, r))
	ok2(t, 201)(w.buy(qr, 2, nil))
	c, r = w.buy(num, 2, nil) // 200 + 200 passa o limite diário de 300
	wantCode(t, "pin_required", ok(t, 403, c, r))
	must(t, 400, "POST", "/pos/cards/pin", w.cashier, w.rechargeKey, M{"card": qr, "pin": "1234"})
	must(t, 200, "POST", "/pos/cards/pin", w.cashier, w.rechargeKey, M{"card": k.nfc(), "pin": "1234"})
	ok2(t, 201)(w.buy(num, 5, M{"pin": "1234"}))
	for i := 0; i < 5; i++ {
		c, r = w.buy(num, 1, M{"pin": "9999"})
		wantCode(t, "pin_wrong", ok(t, 403, c, r))
	}
	c, r = w.buy(num, 1, M{"pin": "1234"})
	wantCode(t, "pin_locked", ok(t, 429, c, r))
	ok2(t, 201)(w.buy(k.nfc(), 1, nil)) // o cartão físico continua a funcionar
	must(t, 200, "PATCH", "/cards/"+k.id, admin, "", M{"status": "blocked"})
	c, r = w.buy(k.nfc(), 1, nil)
	wantCode(t, "card_blocked", ok(t, 403, c, r))
}

func TestReversals(t *testing.T) {
	w, k := newWorld(t, M{"cancel_approval_cents": 10000}), newCard(t)
	recharge := ok2(t, 201)(w.recharge(k, 30000))
	sale := ok2(t, 201)(w.buy(k.nfc(), 1, nil))
	reverse := func(tx M, extra M) (int, M) {
		b := M{"idempotency_key": uuid.NewString(), "reason": "engano do operador"}
		for x, v := range extra {
			b[x] = v
		}
		return call("POST", "/pos/transactions/"+id(tx)+"/reverse", w.cashier, w.rechargeKey, b)
	}
	sup := M{"supervisor_username": w.superName, "supervisor_pin": "4321"}
	c, r := reverse(recharge, nil)
	wantCode(t, "approval_required", ok(t, 403, c, r))
	c, r = reverse(recharge, sup)
	wantCode(t, "already_spent", ok(t, 409, c, r))
	ok2(t, 201)(reverse(sale, nil))
	c, r = reverse(sale, nil)
	wantCode(t, "already_reversed", ok(t, 409, c, r))
	ok2(t, 201)(reverse(recharge, sup))
	if w.balance(t, k) != 0 {
		t.Fatal("saldo devia ser zero")
	}
	s := w.reconciles(t)["summary"].(M)
	if s["sales_cents"].(float64) != 0 || s["recharges_cents"].(float64) != 0 {
		t.Fatalf("totais: %v", s)
	}
	// Vendedores não cancelam.
	must(t, 403, "POST", "/pos/transactions/"+id(sale)+"/reverse", w.seller, w.salesKey, M{"idempotency_key": uuid.NewString(), "reason": "abc"})
	// O histórico é imutável, mesmo com acesso directo à base de dados.
	if db.Exec("DELETE FROM transactions WHERE id = ?", id(sale)).Error == nil ||
		db.Exec("UPDATE transactions SET reason = 'x' WHERE id = ?", id(sale)).Error == nil {
		t.Fatal("a base de dados permitiu alterar o histórico")
	}
}

func TestRefunds(t *testing.T) {
	w := newWorld(t, M{"fee_during_type": "percent", "fee_during_value": 1000, "fee_after_type": "fixed", "fee_after_value": 2500})
	k, k2, k3 := newCard(t), newCard(t), newCard(t)
	for _, x := range []card{k, k2, k3} {
		ok2(t, 201)(w.recharge(x, 50000))
	}
	refund := func(ref M, payout int) (int, M) {
		return call("POST", "/pos/refunds", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "card": ref, "payment_method_id": w.method, "expected_payout_cents": payout})
	}
	q := must(t, 200, "POST", "/pos/refunds/quote", w.cashier, w.rechargeKey, M{"card": k.nfc()})
	if q["fee_cents"].(float64) != 5000 || q["payout_cents"].(float64) != 45000 {
		t.Fatalf("simulação: %v", q)
	}
	c, r := refund(M{"by": "qr", "value": k.qr}, 45000)
	wantCode(t, "card_required", ok(t, 400, c, r))
	c, r = refund(k.nfc(), 50000)
	wantCode(t, "payout_changed", ok(t, 409, c, r))
	ok2(t, 201)(refund(k.nfc(), 45000))
	c, r = refund(k.nfc(), 45000)
	wantCode(t, "nothing_to_refund", ok(t, 409, c, r))

	must(t, 200, "POST", "/events/"+w.event+"/close", admin, "", nil)
	c, r = w.buy(k2.nfc(), 1, nil)
	wantCode(t, "event_not_active", ok(t, 409, c, r))
	c, r = w.recharge(k2, 100)
	wantCode(t, "event_not_active", ok(t, 409, c, r))
	ok2(t, 201)(refund(k2.nfc(), 47500))

	db.Exec("UPDATE events SET closed_at = now() - interval '13 hours' WHERE id = ?", w.event)
	c, r = refund(k3.nfc(), 47500)
	wantCode(t, "refund_expired", ok(t, 409, c, r))
	s := w.reconciles(t)["summary"].(M)
	if s["expired_cents"].(float64) != 50000 || s["refund_fees_cents"].(float64) != 7500 {
		t.Fatalf("totais: %v", s)
	}
}

func TestOrganizerSeesOnlyOwnData(t *testing.T) {
	a, b, k := newWorld(t, nil), newWorld(t, nil), newCard(t)
	ok2(t, 201)(a.recharge(k, 20000))
	ok2(t, 201)(a.buy(k.nfc(), 1, nil))
	_, _, tok := user(t, "organizer", M{"organizer_id": b.org})
	must(t, 404, "GET", "/events/"+a.event+"/report", tok, "", nil)
	must(t, 200, "GET", "/events/"+b.event+"/report", tok, "", nil)
	must(t, 404, "GET", "/bars/"+a.bar+"/products", tok, "", nil)
	if n := len(must(t, 200, "GET", "/events?organizer_id="+a.org, tok, "", nil)["events"].([]any)); n != 1 {
		t.Fatalf("eventos visíveis: %d", n)
	}
	if n := must(t, 200, "GET", "/transactions?event_id="+a.event, tok, "", nil)["total"].(float64); n != 0 {
		t.Fatalf("viu %v transacções alheias", n)
	}
	if n := must(t, 200, "GET", "/transactions?event_id="+a.event+"&type=purchase", admin, "", nil)["total"].(float64); n != 1 {
		t.Fatalf("admin viu %v", n)
	}
	r := a.reconciles(t)
	for _, g := range []string{"by_bar", "by_seller", "by_terminal", "by_product"} {
		rows := r[g].([]any)
		if len(rows) != 1 || rows[0].(M)["amount_cents"].(float64) != 10000 {
			t.Fatalf("%s: %v", g, rows)
		}
	}
}

func TestSessionAndLookup(t *testing.T) {
	w, k := newWorld(t, nil), newCard(t)
	ok2(t, 201)(w.recharge(k, 20000))
	ok2(t, 201)(w.buy(k.nfc(), 1, nil))
	s := must(t, 200, "GET", "/pos/session", w.seller, w.salesKey, nil)
	if len(s["products"].([]any)) != 1 || s["event"].(M)["id"] != w.event {
		t.Fatalf("sessão: %v", s)
	}
	s = must(t, 200, "GET", "/pos/session", w.cashier, w.rechargeKey, nil)
	if pm := s["payment_methods"].([]any); len(pm) != 1 || pm[0].(M)["for_refund"] != true {
		t.Fatalf("métodos: %v", s)
	}
	// O UID é aceite com separadores e minúsculas.
	spaced := strings.ToLower(k.uid[:2] + ":" + k.uid[2:4] + ":" + k.uid[4:6] + ":" + k.uid[6:])
	r := must(t, 200, "POST", "/pos/cards/lookup", w.seller, w.salesKey, M{"by": "nfc", "value": spaced})
	if len(r["transactions"].([]any)) != 2 || r["balance_cents"].(float64) != 10000 {
		t.Fatalf("consulta: %v", r)
	}
	must(t, 409, "POST", "/cards", admin, "", M{"nfc_uid": k.uid})
	must(t, 400, "POST", "/cards", admin, "", M{"nfc_uid": "08AABBCC"})
	if n := must(t, 200, "GET", "/cards?card_number="+k.number, admin, "", nil)["total"].(float64); n != 1 {
		t.Fatal("cartão não listado")
	}
	must(t, 200, "GET", "/audit", admin, "", nil)
}

func TestImportCardsAndNames(t *testing.T) {
	n := func() string { return "77" + fmt.Sprint(time.Now().UnixNano())[5:] }
	a, b := n(), n()+"1"
	r := must(t, 409, "POST", "/cards/import", admin, "", M{"cards": []M{{"card_number": a}, {"card_number": a}}})
	if !strings.HasPrefix(r["error"].(string), "linha 2:") {
		t.Fatalf("erro: %v", r)
	}
	// A tentativa falhada não gravou nada, por isso o número continua livre.
	must(t, 201, "POST", "/cards/import", admin, "", M{"cards": []M{{"card_number": a}, {"card_number": b}}})
	w, k := newWorld(t, nil), newCard(t)
	ok2(t, 201)(w.recharge(k, 20000))
	ok2(t, 201)(w.buy(k.nfc(), 1, nil))
	x := must(t, 200, "GET", "/transactions?type=purchase&event_id="+w.event, admin, "", nil)["transactions"].([]any)[0].(M)
	if x["bar_name"] != "Bar" || x["card_last4"] != k.number[len(k.number)-4:] || x["operator_name"] == nil || x["terminal_code"] == nil {
		t.Fatalf("nomes: %v", x)
	}
}

func TestRegisterOnRecharge(t *testing.T) {
	w := newWorld(t, nil)
	k := card{uid: "2B" + strings.ToUpper(uuid.NewString()[:6])}
	wantCode(t, "card_not_found", must(t, 404, "POST", "/pos/cards/lookup", w.cashier, w.rechargeKey, k.nfc()))
	c, r := w.recharge(k, 1000)
	wantCode(t, "card_not_found", ok(t, 404, c, r))
	body := func(ref M, cents int) M {
		return M{"idempotency_key": uuid.NewString(), "card": ref, "amount_cents": cents, "payment_method_id": w.method, "register_if_new": true}
	}
	must(t, 404, "POST", "/pos/recharges", w.cashier, w.rechargeKey, body(M{"by": "qr", "value": "inventado"}, 1000))
	// Uma recarga recusada não deixa o cartão registado.
	must(t, 400, "POST", "/pos/recharges", w.cashier, w.rechargeKey, body(k.nfc(), 999999999))
	must(t, 404, "POST", "/pos/cards/lookup", w.cashier, w.rechargeKey, k.nfc())

	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, r := call("POST", "/pos/recharges", w.cashier, w.rechargeKey, body(k.nfc(), 1000)); c != 201 {
				t.Errorf("recarga: %d %v", c, r)
			}
		}()
	}
	wg.Wait()
	if b := w.balance(t, k); b != 10000 {
		t.Fatalf("saldo %v", b)
	}
	codes := must(t, 200, "POST", "/pos/cards/codes", w.cashier, w.rechargeKey, k.nfc())
	n := codes["card_number"].(string)
	sum := 0
	for i := range n { // Luhn, calculado aqui de forma independente
		d := int(n[len(n)-1-i] - '0')
		if i%2 == 1 {
			d = d*2/10 + d*2%10
		}
		sum += d
	}
	if len(n) != 12 || sum%10 != 0 || strings.Contains(codes["qr_code"].(string), n) {
		t.Fatalf("códigos: %v", codes)
	}
	must(t, 403, "POST", "/pos/cards/codes", w.cashier, w.rechargeKey, M{"by": "number", "value": n})
	must(t, 403, "POST", "/pos/cards/codes", w.seller, w.salesKey, k.nfc())
}

func TestOperationStatusAndMine(t *testing.T) {
	w, k := newWorld(t, nil), newCard(t)
	key := uuid.NewString()
	if r := must(t, 200, "GET", "/pos/operations/"+key, w.cashier, w.rechargeKey, nil); r["transaction"] != nil {
		t.Fatal("não devia existir")
	}
	must(t, 201, "POST", "/pos/recharges", w.cashier, w.rechargeKey, M{"idempotency_key": key, "card": k.nfc(), "amount_cents": 1000, "payment_method_id": w.method})
	if r := must(t, 200, "GET", "/pos/operations/"+key, w.cashier, w.rechargeKey, nil); r["transaction"] == nil {
		t.Fatal("devia existir")
	}
	if r := must(t, 200, "GET", "/pos/operations/"+key, w.seller, w.salesKey, nil); r["transaction"] != nil {
		t.Fatal("outro terminal não pode ver")
	}
	if r := must(t, 200, "GET", "/pos/transactions", w.cashier, w.rechargeKey, nil); len(r["transactions"].([]any)) != 1 {
		t.Fatalf("lista: %v", r)
	}
}

func TestRefusesOldDatabase(t *testing.T) {
	if err := db.Exec("CREATE DATABASE antiga").Error; err != nil {
		t.Fatal(err)
	}
	old, err := database.Connect(strings.Replace(dsn, "/postgres?", "/antiga?", 1))
	if err != nil {
		t.Fatal(err)
	}
	old.Exec("CREATE TABLE transactions (id int)")
	if err := database.Migrate(old); err == nil || old.Migrator().HasTable("wallets") {
		t.Fatalf("devia recusar a base de dados antiga: %v", err)
	}
	if s, err := old.DB(); err == nil {
		s.Close()
	}
}
