package tests

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSalesReportAndMoneyPrivacy(t *testing.T) {
	w, k := newWorld(t, M{"commission_bp": 1000, "fee_during_type": "percent", "fee_during_value": 1000}), newCard(t)
	_, _, tok := user(t, "organizer", M{"organizer_id": w.org})
	ok2(t, 201)(w.recharge(k, 100000))
	ok2(t, 201)(w.buy(k.nfc(), 2, nil))
	time.Sleep(20 * time.Millisecond) // o relógio do Windows pode vir atrasado em relação ao da base de dados
	middle := time.Now()
	time.Sleep(20 * time.Millisecond)
	// O preço sobe a meio: vêem-se as duas linhas.
	must(t, 200, "PUT", "/bars/"+w.bar+"/products/"+w.product, admin, "", M{"price_cents": 15000})
	ok2(t, 201)(w.buy(k.nfc(), 1, M{"expected_total_cents": 15000}))
	cancelled := ok2(t, 201)(w.buy(k.nfc(), 1, M{"expected_total_cents": 15000}))
	must(t, 201, "POST", "/pos/transactions/"+id(cancelled)+"/reverse", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "reason": "engano"})

	get := func(q string) M { return must(t, 200, "GET", "/events/"+w.event+"/sales?"+q, tok, "", nil) }
	r := get("")
	wantMoney(t, r["totals"].(M), M{"count": 2, "items": 3, "amount_cents": 35000})
	rows := r["by_bar_product"].([]any)
	if len(rows) != 2 {
		t.Fatalf("produtos: %v", rows)
	}
	wantMoney(t, rows[0].(M), M{"unit_price_cents": 10000, "quantity": 2, "total_cents": 20000})
	wantMoney(t, rows[1].(M), M{"unit_price_cents": 15000, "quantity": 1, "total_cents": 15000})
	for _, table := range []string{"by_hour", "by_bar", "by_seller"} {
		sum := 0.0
		for _, x := range r[table].([]any) {
			sum += x.(M)["amount_cents"].(float64)
		}
		if sum != 35000 {
			t.Fatalf("%s soma %v", table, sum)
		}
	}
	at := url.QueryEscape(middle.Format(time.RFC3339Nano))
	wantMoney(t, get("to=" + at)["totals"].(M), M{"count": 1, "amount_cents": 20000})
	wantMoney(t, get("from=" + at)["totals"].(M), M{"count": 1, "amount_cents": 15000})
	wantMoney(t, get("bar_id=" + w.bar + "&seller_id=" + w.sellerID)["totals"].(M), M{"count": 2})
	empty := get("bar_id=" + uuid.NewString())
	wantMoney(t, empty["totals"].(M), M{"count": 0, "items": 0, "amount_cents": 0})
	if len(empty["bars"].([]any)) != 1 || len(empty["sellers"].([]any)) != 1 {
		t.Fatalf("as opções não podem depender do filtro: %v", empty)
	}
	must(t, 400, "GET", "/events/"+w.event+"/sales?from=ontem", tok, "", nil)
	_, other := organizer(t)
	must(t, 404, "GET", "/events/"+w.event+"/sales", other, "", nil)

	// O organizador recebe vendas e comissão; nada de recargas, carteiras ou métodos.
	rep := must(t, 200, "GET", "/events/"+w.event+"/report", tok, "", nil)
	wantMoney(t, rep["summary"].(M), M{"sales_cents": 35000, "reversed_sales_cents": 15000, "commission_cents": 3500, "organizer_cents": 31500})
	raw, _ := json.Marshal(rep)
	for _, secret := range []string{"recharges_cents", "wallets", "refund_paid", "refund_fees", "expired", "by_payment_method", "etickets_cents", "difference"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("o organizador recebeu %s", secret)
		}
	}
	list := must(t, 200, "GET", "/transactions", tok, "", nil)
	if list["total"].(float64) != 4 { // três compras e um cancelamento
		t.Fatalf("transacções: %v", list)
	}
	for _, typ := range []string{"recharge", "refund"} {
		if n := must(t, 200, "GET", "/transactions?type="+typ, tok, "", nil)["total"].(float64); n != 0 {
			t.Errorf("o organizador vê %v do tipo %s", n, typ)
		}
	}
	// O cancelamento de uma recarga também não lhe aparece.
	x := ok2(t, 201)(w.recharge(k, 1000))
	must(t, 201, "POST", "/pos/transactions/"+id(x)+"/reverse", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "reason": "engano"})
	if n := must(t, 200, "GET", "/transactions?type=reversal", tok, "", nil)["total"].(float64); n != 1 {
		t.Fatalf("cancelamentos visíveis: %v", n)
	}

	// Etickets: comissão + taxas; depois do prazo, também o saldo por levantar.
	must(t, 201, "POST", "/pos/refunds", w.cashier, w.rechargeKey, M{"idempotency_key": uuid.NewString(), "card": k.nfc(), "payment_method_id": w.method, "expected_payout_cents": 58500})
	ok2(t, 201)(w.recharge(newCard(t), 7000))
	wantMoney(t, w.reconciles(t)["summary"].(M), M{"refund_fees_cents": 6500, "expired_cents": 0, "etickets_cents": 10000})
	must(t, 200, "POST", "/events/"+w.event+"/close", admin, "", nil)
	if err := db.Exec("UPDATE events SET closed_at = now() - interval '30 days' WHERE id = ?", w.event).Error; err != nil {
		t.Fatal(err)
	}
	wantMoney(t, w.reconciles(t)["summary"].(M), M{"expired_cents": 7000, "etickets_cents": 17000, "organizer_cents": 31500})
}
