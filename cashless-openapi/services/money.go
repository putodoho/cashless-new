package services

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"cashless-system/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Money contém todas as operações que alteram saldos.
//
// Ordem dos bloqueios, igual em todas: evento (partilhado), caixa (partilhado), cartão
// (partilhado), carteira (exclusivo). O fecho do evento, o fecho da caixa e o bloqueio do
// cartão esperam pelas operações em curso e impedem as seguintes.
type Money struct{ DB *gorm.DB }

// Actor identifica quem opera e em que terminal; vem sempre da autenticação.
type Actor struct {
	User     models.User
	Terminal models.Terminal
}

type RechargeInput struct {
	IdempotencyKey  uuid.UUID `json:"idempotency_key" binding:"required"`
	Card            CardRef   `json:"card" binding:"required"`
	AmountCents     int64     `json:"amount_cents" binding:"required,min=1"`
	PaymentMethodID uuid.UUID `json:"payment_method_id" binding:"required"`
	Reference       string    `json:"reference" binding:"max=100"`
	// Regista o cartão nesta recarga se ainda não existir. Só com leitura NFC.
	RegisterIfNew bool `json:"register_if_new"`
}

type PurchaseItem struct {
	ProductID uuid.UUID `json:"product_id" binding:"required"`
	Quantity  int       `json:"quantity" binding:"required,min=1,max=1000"`
}

type PurchaseInput struct {
	IdempotencyKey uuid.UUID      `json:"idempotency_key" binding:"required"`
	Card           CardRef        `json:"card" binding:"required"`
	Items          []PurchaseItem `json:"items" binding:"required,min=1,max=100,dive"`
	// Total que o cliente viu; se o preço mudou entretanto a venda é recusada.
	ExpectedTotalCents int64  `json:"expected_total_cents" binding:"required,min=1"`
	PIN                string `json:"pin"`
}

type RefundInput struct {
	IdempotencyKey  uuid.UUID `json:"idempotency_key" binding:"required"`
	Card            CardRef   `json:"card" binding:"required"`
	PaymentMethodID uuid.UUID `json:"payment_method_id" binding:"required"`
	Reference       string    `json:"reference" binding:"max=100"`
	// Valor a entregar mostrado ao cliente na simulação.
	ExpectedPayoutCents int64 `json:"expected_payout_cents" binding:"required,min=1"`
}

type ReverseInput struct {
	IdempotencyKey     uuid.UUID `json:"idempotency_key" binding:"required"`
	Reason             string    `json:"reason" binding:"required,min=3,max=300"`
	SupervisorUsername string    `json:"supervisor_username"`
	SupervisorPIN      string    `json:"supervisor_pin"`
}

func requestHash(kind string, v any) string {
	b, _ := json.Marshal(v)
	return SHA256(kind + ":" + string(b))
}

// replay devolve a transação já criada com esta chave, se existir.
func replay(db *gorm.DB, terminalID, key uuid.UUID, hash string) (*models.Transaction, error) {
	var found []models.Transaction
	if err := db.Preload("Items").Where("terminal_id = ? AND idempotency_key = ?", terminalID, key).
		Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	if found[0].RequestHash != hash {
		return nil, fail(409, "idempotency_conflict", "esta chave já foi usada noutra operação")
	}
	return &found[0], nil
}

// run executa fn no máximo uma vez por chave, mesmo com pedidos simultâneos.
func (m Money) run(a Actor, key uuid.UUID, hash string, fn func(tx *gorm.DB) (*models.Transaction, error)) (*models.Transaction, error) {
	if key == uuid.Nil {
		return nil, fail(400, "invalid_key", "idempotency_key é obrigatório")
	}
	var out *models.Transaction
	err := m.DB.Transaction(func(tx *gorm.DB) error {
		// Serializa repetições da mesma operação até ao fim desta transação.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))",
			a.Terminal.ID.String()+key.String()).Error; err != nil {
			return err
		}
		prev, err := replay(tx, a.Terminal.ID, key, hash)
		if err != nil {
			return err
		}
		if prev != nil {
			out = prev
			return nil
		}
		t, err := fn(tx)
		if err != nil {
			return err
		}
		t.TerminalID, t.OperatorID, t.IdempotencyKey, t.RequestHash = a.Terminal.ID, a.User.ID, key, hash
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		out = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func lockEvent(tx *gorm.DB, id *uuid.UUID) (*models.Event, error) {
	if id == nil {
		return nil, fail(409, "no_event", "o terminal não está associado a um evento")
	}
	var e models.Event
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&e, "id = ?", *id).Error; err != nil {
		return nil, err
	}
	return &e, nil
}

// RequireTeam impede que a equipa de um mexa no dinheiro de outro: num evento de gestão
// própria só opera a equipa do organizador; nos restantes, só a da Etickets.
func RequireTeam(u models.User, e *models.Event) error {
	if e.SelfManaged {
		if u.OrganizerID == nil || *u.OrganizerID != e.OrganizerID {
			return fail(403, "wrong_team", "as recargas deste evento são feitas pela equipa do organizador")
		}
	} else if u.OrganizerID != nil {
		return fail(403, "wrong_team", "as recargas deste evento são feitas pela equipa da Etickets")
	}
	return nil
}

// lockTeamEvent é lockEvent para operações de recarga, que exigem a equipa certa.
func lockTeamEvent(tx *gorm.DB, a Actor) (*models.Event, error) {
	e, err := lockEvent(tx, a.Terminal.EventID)
	if err == nil {
		err = RequireTeam(a.User, e)
	}
	return e, err
}

func requireActive(e *models.Event) error {
	if e.Status != models.EventActive {
		return fail(409, "event_not_active", "o evento não está activo")
	}
	return nil
}

func lockActiveCard(tx *gorm.DB, id uuid.UUID) error {
	var c models.Card
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&c, "id = ?", id).Error; err != nil {
		return err
	}
	if c.Status != "active" {
		return fail(403, "card_blocked", "cartão bloqueado")
	}
	return nil
}

func lockWallet(tx *gorm.DB, cardID, eventID uuid.UUID) (*models.Wallet, error) {
	var ws []models.Wallet
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("card_id = ? AND event_id = ?", cardID, eventID).Find(&ws).Error; err != nil {
		return nil, err
	}
	if len(ws) == 0 {
		return nil, fail(409, "no_wallet", "sem saldo neste evento")
	}
	return &ws[0], nil
}

// apply altera o saldo de uma carteira já bloqueada e prepara o movimento.
func apply(tx *gorm.DB, w *models.Wallet, kind string, delta int64) (*models.Transaction, error) {
	after := w.BalanceCents + delta
	if after < 0 {
		return nil, fail(409, "insufficient_balance", "saldo insuficiente")
	}
	if err := tx.Model(&models.Wallet{}).Where("id = ?", w.ID).Update("balance_cents", after).Error; err != nil {
		return nil, err
	}
	amount := delta
	if amount < 0 {
		amount = -amount
	}
	return &models.Transaction{Type: kind, WalletID: w.ID, EventID: w.EventID,
		AmountCents: amount, DeltaCents: delta, BalanceAfterCents: after}, nil
}

func checkMethod(tx *gorm.DB, eventID, methodID uuid.UUID, column, reference string) error {
	var ms []models.PaymentMethod
	err := tx.Joins("JOIN event_payment_methods em ON em.payment_method_id = payment_methods.id").
		Where("em.event_id = ? AND payment_methods.id = ? AND payment_methods.active AND em."+column, eventID, methodID).
		Find(&ms).Error
	if err != nil {
		return err
	}
	if len(ms) == 0 {
		return fail(400, "method_not_allowed", "método de pagamento não disponível para esta operação")
	}
	if ms[0].RequiresReference && reference == "" {
		return fail(400, "reference_required", "%s exige uma referência", ms[0].Name)
	}
	return nil
}

func requireOperator(a Actor, terminalType string, roles ...string) error {
	if a.Terminal.Type != terminalType {
		return fail(403, "wrong_terminal", "operação não permitida neste tipo de terminal")
	}
	for _, r := range roles {
		if a.User.Role == r {
			return nil
		}
	}
	return fail(403, "forbidden", "sem permissão para esta operação")
}

func (m Money) Recharge(a Actor, in RechargeInput) (*models.Transaction, error) {
	if err := requireOperator(a, models.TerminalRecharge, models.RoleRecharge, models.RoleSuper); err != nil {
		return nil, err
	}
	in.Reference = strings.TrimSpace(in.Reference)
	return m.run(a, in.IdempotencyKey, requestHash("recharge", in), func(tx *gorm.DB) (*models.Transaction, error) {
		event, err := lockTeamEvent(tx, a)
		if err != nil {
			return nil, err
		}
		if err := requireActive(event); err != nil {
			return nil, err
		}
		cash, err := lockCash(tx, a, event.ID)
		if err != nil {
			return nil, err
		}
		if in.AmountCents > event.MaxRechargeCents {
			return nil, fail(400, "over_limit", "valor acima do limite de recarga")
		}
		if err := checkMethod(tx, event.ID, in.PaymentMethodID, "for_recharge", in.Reference); err != nil {
			return nil, err
		}
		card, err := FindCard(tx, in.Card)
		var notFound *Error
		if errors.As(err, &notFound) && notFound.Code == "card_not_found" && in.RegisterIfNew && in.Card.By == "nfc" {
			card, err = registerCard(tx, a, in.Card)
		}
		if err != nil {
			return nil, err
		}
		if err := lockActiveCard(tx, card.ID); err != nil {
			return nil, err
		}
		// A primeira recarga em cada evento cria a carteira.
		if err := tx.Exec("INSERT INTO wallets (card_id, event_id) VALUES (?, ?) ON CONFLICT DO NOTHING",
			card.ID, event.ID).Error; err != nil {
			return nil, err
		}
		w, err := lockWallet(tx, card.ID, event.ID)
		if err != nil {
			return nil, err
		}
		t, err := apply(tx, w, models.TxRecharge, in.AmountCents)
		if err != nil {
			return nil, err
		}
		t.PaymentMethodID, t.Reference, t.IdentifiedBy, t.CashSessionID = &in.PaymentMethodID, in.Reference, in.Card.By, cash
		return t, nil
	})
}

// registerCard cria o cartão na mesma transação da recarga: ou ficam os dois, ou nenhum.
func registerCard(tx *gorm.DB, a Actor, ref CardRef) (*models.Card, error) {
	uid, err := NormalizeUID(ref.Value)
	if err != nil {
		return nil, err
	}
	// Dois terminais podem ler o mesmo cartão novo ao mesmo tempo; só um o cria.
	r := tx.Exec(`INSERT INTO cards (card_number, qr_code, nfc_uid) VALUES (?, ?, ?)
		ON CONFLICT (nfc_uid) DO NOTHING`, NewCardNumber(), NewQRCode(), uid)
	if r.Error != nil {
		return nil, r.Error
	}
	card, err := FindCard(tx, ref)
	if err == nil && r.RowsAffected == 1 {
		err = Audit(tx, a.User.ID, "card.registered", card.ID.String(), map[string]string{"terminal": a.Terminal.Code})
	}
	return card, err
}

func (m Money) Purchase(a Actor, in PurchaseInput) (*models.Transaction, error) {
	if err := requireOperator(a, models.TerminalSales, models.RoleSeller); err != nil {
		return nil, err
	}
	if a.Terminal.BarID == nil {
		return nil, fail(409, "no_bar", "o terminal não está associado a um bar")
	}
	in.Items = mergeItems(in.Items)
	pin := in.PIN
	in.PIN = "" // nunca entra no hash guardado
	hash := requestHash("purchase", in)

	// Repetição de uma venda concluída: responde sem gastar tentativas de PIN.
	if prev, err := replay(m.DB, a.Terminal.ID, in.IdempotencyKey, hash); err != nil || prev != nil {
		return prev, err
	}
	card, err := FindCard(m.DB, in.Card)
	if err != nil {
		return nil, err
	}
	pinOK := false
	if pin != "" && in.Card.By != "nfc" {
		if err := verifyPIN(m.DB, "cards", card.ID, pin); err != nil {
			return nil, err
		}
		pinOK = true
	}

	return m.run(a, in.IdempotencyKey, hash, func(tx *gorm.DB) (*models.Transaction, error) {
		var bar models.Bar
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&bar, "id = ?", *a.Terminal.BarID).Error; err != nil {
			return nil, err
		}
		if !bar.Active {
			return nil, fail(409, "bar_inactive", "o bar está inactivo")
		}
		var assigned int64
		if err := tx.Table("bar_users").Where("bar_id = ? AND user_id = ?", bar.ID, a.User.ID).Count(&assigned).Error; err != nil {
			return nil, err
		}
		if assigned == 0 {
			return nil, fail(403, "not_assigned", "não está associado a este bar")
		}
		event, err := lockEvent(tx, bar.EventID)
		if err != nil {
			return nil, err
		}
		if err := requireActive(event); err != nil {
			return nil, err
		}
		if err := lockActiveCard(tx, card.ID); err != nil {
			return nil, err
		}

		menu, err := BarMenu(tx, bar.ID, true)
		if err != nil {
			return nil, err
		}
		byID := map[uuid.UUID]models.BarMenuItem{}
		for _, p := range menu {
			byID[p.ProductID] = p
		}
		var total int64
		var items []models.TransactionItem
		for _, it := range in.Items {
			p, ok := byID[it.ProductID]
			if !ok {
				return nil, fail(409, "product_unavailable", "um dos produtos não está disponível neste bar")
			}
			line := p.PriceCents * int64(it.Quantity)
			total += line
			items = append(items, models.TransactionItem{ProductID: p.ProductID, ProductName: p.Name,
				Quantity: it.Quantity, UnitPriceCents: p.PriceCents, TotalCents: line})
		}
		if total != in.ExpectedTotalCents {
			return nil, fail(409, "price_changed", "os preços mudaram; actualize os produtos e confirme o novo total")
		}

		w, err := lockWallet(tx, card.ID, event.ID)
		if err != nil {
			return nil, err
		}
		if in.Card.By != "nfc" && !pinOK {
			// Já com a carteira bloqueada, para o limite resistir a vendas simultâneas.
			var used int64
			if err := tx.Raw(`SELECT COALESCE(SUM(amount_cents), 0) FROM transactions
				WHERE wallet_id = ? AND type = 'purchase' AND identified_by <> 'nfc'
				AND NOT pin_verified AND created_at > now() - interval '24 hours'`, w.ID).Scan(&used).Error; err != nil {
				return nil, err
			}
			if total > event.PinThresholdCents || used+total > event.NoPinDailyLimitCents {
				return nil, fail(403, "pin_required", "esta compra exige PIN ou leitura NFC")
			}
		}
		t, err := apply(tx, w, models.TxPurchase, -total)
		if err != nil {
			return nil, err
		}
		t.BarID, t.IdentifiedBy, t.PinVerified, t.Items = &bar.ID, in.Card.By, pinOK, items
		return t, nil
	})
}

func mergeItems(in []PurchaseItem) []PurchaseItem {
	q := map[uuid.UUID]int{}
	for _, i := range in {
		q[i.ProductID] += i.Quantity
	}
	out := make([]PurchaseItem, 0, len(q))
	for id, n := range q {
		out = append(out, PurchaseItem{id, n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProductID.String() < out[j].ProductID.String() })
	return out
}

type RefundQuote struct {
	BalanceCents int64      `json:"balance_cents"`
	FeeCents     int64      `json:"fee_cents"`
	PayoutCents  int64      `json:"payout_cents"`
	Deadline     *time.Time `json:"deadline"`
}

func quote(e *models.Event, balance int64) (*RefundQuote, error) {
	kind, value := e.FeeDuringType, e.FeeDuringValue
	switch e.Status {
	case models.EventActive:
	case models.EventClosed:
		if time.Now().After(*e.RefundDeadline()) {
			return nil, fail(409, "refund_expired", "o prazo de devolução terminou")
		}
		kind, value = e.FeeAfterType, e.FeeAfterValue
	default:
		return nil, fail(409, "event_not_active", "o evento ainda não começou")
	}
	fee := value
	if kind == "percent" {
		// Pontos base, arredondado ao centavo; dividido em partes para nunca exceder int64.
		fee = balance/10000*value + (balance%10000*value+5000)/10000
	}
	if fee > balance {
		fee = balance
	}
	return &RefundQuote{balance, fee, balance - fee, e.RefundDeadline()}, nil
}

// checkRefundCard exige o cartão físico: uma foto do QR não pode levantar dinheiro.
// O QR só serve para cartões que ainda não têm NFC associado.
func checkRefundCard(ref CardRef, card *models.Card) error {
	if ref.By == "nfc" || (ref.By == "qr" && card.NFCUID == nil) {
		return nil
	}
	return fail(400, "card_required", "a devolução exige a leitura do cartão por NFC")
}

// QuoteRefund simula a devolução, para mostrar a taxa antes de confirmar.
func (m Money) QuoteRefund(a Actor, ref CardRef) (*RefundQuote, error) {
	if err := requireOperator(a, models.TerminalRecharge, models.RoleRecharge, models.RoleSuper); err != nil {
		return nil, err
	}
	card, err := FindCard(m.DB, ref)
	if err != nil {
		return nil, err
	}
	if err := checkRefundCard(ref, card); err != nil {
		return nil, err
	}
	var q *RefundQuote
	err = m.DB.Transaction(func(tx *gorm.DB) error {
		event, err := lockTeamEvent(tx, a)
		if err != nil {
			return err
		}
		if err := lockActiveCard(tx, card.ID); err != nil {
			return err
		}
		w, err := lockWallet(tx, card.ID, event.ID)
		if err != nil {
			return err
		}
		q, err = quote(event, w.BalanceCents)
		return err
	})
	return q, err
}

// Refund devolve todo o saldo, descontando a taxa do evento.
func (m Money) Refund(a Actor, in RefundInput) (*models.Transaction, error) {
	if err := requireOperator(a, models.TerminalRecharge, models.RoleRecharge, models.RoleSuper); err != nil {
		return nil, err
	}
	in.Reference = strings.TrimSpace(in.Reference)
	return m.run(a, in.IdempotencyKey, requestHash("refund", in), func(tx *gorm.DB) (*models.Transaction, error) {
		event, err := lockTeamEvent(tx, a)
		if err != nil {
			return nil, err
		}
		cash, err := lockCash(tx, a, event.ID)
		if err != nil {
			return nil, err
		}
		if err := checkMethod(tx, event.ID, in.PaymentMethodID, "for_refund", in.Reference); err != nil {
			return nil, err
		}
		card, err := FindCard(tx, in.Card)
		if err != nil {
			return nil, err
		}
		if err := checkRefundCard(in.Card, card); err != nil {
			return nil, err
		}
		if err := lockActiveCard(tx, card.ID); err != nil {
			return nil, err
		}
		w, err := lockWallet(tx, card.ID, event.ID)
		if err != nil {
			return nil, err
		}
		q, err := quote(event, w.BalanceCents)
		if err != nil {
			return nil, err
		}
		if q.PayoutCents <= 0 {
			return nil, fail(409, "nothing_to_refund", "não há valor a devolver depois da taxa")
		}
		if q.PayoutCents != in.ExpectedPayoutCents {
			return nil, fail(409, "payout_changed", "o valor a devolver mudou; simule novamente")
		}
		t, err := apply(tx, w, models.TxRefund, -w.BalanceCents)
		if err != nil {
			return nil, err
		}
		t.FeeCents, t.PaymentMethodID, t.Reference, t.IdentifiedBy = q.FeeCents, &in.PaymentMethodID, in.Reference, in.Card.By
		t.CashSessionID = cash
		return t, nil
	})
}

// Reverse cancela uma compra ou recarga criando o movimento contrário.
func (m Money) Reverse(a Actor, txID uuid.UUID, in ReverseInput) (*models.Transaction, error) {
	if err := requireOperator(a, models.TerminalRecharge, models.RoleRecharge, models.RoleSuper); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if len(in.Reason) < 3 {
		return nil, fail(400, "reason_required", "indique o motivo")
	}
	hash := requestHash("reverse", []string{txID.String(), in.Reason})
	if prev, err := replay(m.DB, a.Terminal.ID, in.IdempotencyKey, hash); err != nil || prev != nil {
		return prev, err
	}

	var approver *uuid.UUID
	if a.User.Role == models.RoleSuper {
		approver = &a.User.ID
	} else if in.SupervisorPIN != "" {
		var s models.User
		// Só um supervisor da mesma equipa pode aprovar.
		err := m.DB.Where("organizer_id IS NOT DISTINCT FROM ?", a.User.OrganizerID).
			First(&s, "lower(username) = lower(?) AND role = ? AND active", in.SupervisorUsername, models.RoleSuper).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fail(403, "pin_wrong", "supervisor ou PIN incorrecto")
		}
		if err != nil {
			return nil, err
		}
		if err := verifyPIN(m.DB, "users", s.ID, in.SupervisorPIN); err != nil {
			return nil, err
		}
		approver = &s.ID
	}

	return m.run(a, in.IdempotencyKey, hash, func(tx *gorm.DB) (*models.Transaction, error) {
		event, err := lockTeamEvent(tx, a)
		if err != nil {
			return nil, err
		}
		if err := requireActive(event); err != nil {
			return nil, err
		}
		cash, err := lockCash(tx, a, event.ID)
		if err != nil {
			return nil, err
		}
		var orig models.Transaction
		err = tx.First(&orig, "id = ? AND event_id = ?", txID, event.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fail(404, "transaction_not_found", "transacção não encontrada neste evento")
		}
		if err != nil {
			return nil, err
		}
		if orig.Type != models.TxPurchase && orig.Type != models.TxRecharge {
			return nil, fail(409, "not_reversible", "só compras e recargas podem ser canceladas")
		}
		old := time.Since(orig.CreatedAt) > time.Duration(event.CancelApprovalMinutes)*time.Minute
		if approver == nil && (orig.AmountCents > event.CancelApprovalCents || old) {
			return nil, fail(403, "approval_required", "este cancelamento exige o PIN de um supervisor")
		}
		var w models.Wallet
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&w, "id = ?", orig.WalletID).Error; err != nil {
			return nil, err
		}
		var done int64
		if err := tx.Model(&models.Transaction{}).Where("reverses_id = ?", orig.ID).Count(&done).Error; err != nil {
			return nil, err
		}
		if done > 0 {
			return nil, fail(409, "already_reversed", "esta transacção já foi cancelada")
		}
		if w.BalanceCents-orig.DeltaCents < 0 {
			return nil, fail(409, "already_spent", "a recarga já foi gasta, total ou parcialmente, e não pode ser cancelada")
		}
		t, err := apply(tx, &w, models.TxReversal, -orig.DeltaCents)
		if err != nil {
			return nil, err
		}
		t.BarID, t.PaymentMethodID, t.ReversesID = orig.BarID, orig.PaymentMethodID, &orig.ID
		t.Reason, t.ApprovedBy, t.IdentifiedBy, t.CashSessionID = in.Reason, approver, "transaction", cash
		return t, nil
	})
}

// BarMenu devolve os produtos do bar com o preço efectivo.
func BarMenu(db *gorm.DB, barID uuid.UUID, onlyActive bool) ([]models.BarMenuItem, error) {
	items := []models.BarMenuItem{}
	q := db.Table("bar_products bp").
		Select(`p.id AS product_id, p.name, p.description, p.category, p.image_url,
			p.price_cents AS catalog_cents, bp.price_cents AS bar_cents,
			COALESCE(bp.price_cents, p.price_cents) AS price_cents, (bp.active AND p.active) AS active`).
		Joins("JOIN products p ON p.id = bp.product_id").
		Where("bp.bar_id = ?", barID).Order("p.category, p.name")
	if onlyActive {
		q = q.Where("bp.active AND p.active")
	}
	err := q.Scan(&items).Error
	return items, err
}
