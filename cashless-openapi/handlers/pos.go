package handlers

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"cashless-system/middleware"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── Terminais ──

func (h *Handler) ListTerminals(c *gin.Context) {
	rows := []models.Terminal{}
	q := h.DB.Order("code")
	var err error
	if u := middleware.User(c); u.OrganizerID != nil {
		var o models.Organizer
		err = h.DB.First(&o, "id = ?", *u.OrganizerID).Error
		q = own(c, q, "organizer_id").Where("(type = ? OR (? AND "+ownRecharge+"))", models.TerminalSales, o.SelfManaged)
	}
	if err == nil {
		err = q.Find(&rows).Error
	}
	send(c, 200, gin.H{"terminals": rows}, err)
}

// ownRecharge exclui os terminais de recarga que a Etickets usa num evento deste organizador.
const ownRecharge = "(event_id IS NULL OR EXISTS (SELECT 1 FROM events e WHERE e.id = event_id AND e.self_managed))"

// theirTerminal confirma que o organizador pode mexer no terminal, já limitado aos seus:
// os de venda sempre; os de recarga só em gestão própria.
func theirTerminal(tx *gorm.DB, c *gin.Context, t models.Terminal) error {
	if !isOrganizer(c) || t.Type == models.TerminalSales {
		return nil
	}
	o, err := lockOrganizer(tx, *middleware.User(c).OrganizerID)
	if err == nil && !o.SelfManaged {
		err = gorm.ErrRecordNotFound
	}
	if err == nil {
		err = tx.Where(ownRecharge).First(&models.Terminal{}, "id = ?", t.ID).Error
	}
	return err
}

func (h *Handler) CreateTerminal(c *gin.Context) {
	var in struct {
		Code        string     `json:"code" binding:"required,max=30"`
		Type        string     `json:"type" binding:"required,oneof=sales recharge"`
		OrganizerID *uuid.UUID `json:"organizer_id"`
		BarID       *uuid.UUID `json:"bar_id"`
		EventID     *uuid.UUID `json:"event_id"`
	}
	if !bind(c, &in) {
		return
	}
	t := models.Terminal{Code: strings.ToUpper(strings.TrimSpace(in.Code)), Type: in.Type, OrganizerID: in.OrganizerID, BarID: in.BarID, EventID: in.EventID, Active: true}
	err := h.change(c, "terminal.created", func() string { return t.ID.String() }, in, func(tx *gorm.DB) error {
		org, err := placeOwner(tx, in.BarID, in.EventID)
		if err != nil {
			return err
		}
		if org != nil {
			t.OrganizerID = org
		}
		return tx.Create(&t).Error
	})
	send(c, 201, t, err)
}

// placeOwner devolve o organizador do bar ou do evento onde o terminal vai trabalhar.
func placeOwner(tx *gorm.DB, bar, event *uuid.UUID) (*uuid.UUID, error) {
	var table string
	id := bar
	switch {
	case bar != nil:
		table = "bars"
	case event != nil:
		table, id = "events", event
	default:
		return nil, nil
	}
	var orgs []uuid.UUID
	if err := tx.Table(table).Where("id = ?", *id).Pluck("organizer_id", &orgs).Error; err != nil {
		return nil, err
	}
	if len(orgs) == 0 {
		return nil, bad(400, "invalid_relation", "bar ou evento inexistente")
	}
	return &orgs[0], nil
}

// UpdateTerminal muda o terminal de sítio. A Etickets entrega-o a um organizador
// (organizer_id, sem bar) ou põe-no logo num bar ou evento. Um organizador com livre passe
// só muda de bar os terminais de venda que lhe foram entregues; em gestão própria, também
// põe os de recarga nos seus eventos.
func (h *Handler) UpdateTerminal(c *gin.Context) {
	var in struct {
		OrganizerID *uuid.UUID `json:"organizer_id"`
		BarID       *uuid.UUID `json:"bar_id"`
		EventID     *uuid.UUID `json:"event_id"`
		RemoveBar   bool       `json:"remove_bar"`
		RemoveEvent bool       `json:"remove_event"`
		Active      *bool      `json:"active"`
	}
	if err := needPass(h.DB, c); err != nil {
		respondError(c, err)
		return
	}
	if !bind(c, &in) {
		return
	}
	if isOrganizer(c) && (in.OrganizerID != nil || in.Active != nil) {
		respondError(c, bad(403, "forbidden", "só pode escolher onde o terminal trabalha"))
		return
	}
	f := map[string]any{}
	if in.OrganizerID != nil {
		f["organizer_id"], f["bar_id"], f["event_id"] = *in.OrganizerID, nil, nil
	}
	if in.RemoveBar {
		f["bar_id"] = nil
	}
	if in.RemoveEvent {
		f["event_id"] = nil
	}
	set(f, "bar_id", in.BarID)
	set(f, "event_id", in.EventID)
	set(f, "active", in.Active)
	if in.Active != nil && !*in.Active {
		// Revogar é definitivo para este aparelho: voltar a usá-lo exige novo código.
		f["key_hash"], f["activation_hash"], f["activation_expires_at"] = nil, nil, nil
	}
	update(h, c, "terminal.updated", f, func(tx *gorm.DB, t models.Terminal) error {
		if err := needPass(tx, c); err != nil {
			return err
		}
		if isOrganizer(c) {
			if err := theirTerminal(tx, c, t); err != nil {
				return err
			}
			if t.Type == models.TerminalSales && (in.EventID != nil || in.RemoveEvent) {
				return bad(403, "forbidden", "num terminal de vendas escolhe-se o bar")
			}
			if in.EventID != nil { // só eventos seus, com recargas suas
				var e models.Event
				if err := own(c, tx, "organizer_id").First(&e, "id = ?", *in.EventID).Error; err != nil {
					return err
				}
				if err := needSelfManaged(c, e); err != nil {
					return err
				}
			}
			if in.BarID != nil { // só bares seus
				if err := own(c, tx, "organizer_id").First(&models.Bar{}, "id = ?", *in.BarID).Error; err != nil {
					return err
				}
			}
		}
		org, err := placeOwner(tx, in.BarID, in.EventID)
		if err != nil {
			return err
		}
		if org != nil {
			f["organizer_id"] = *org
		}
		next, moving := f["event_id"]
		if !moving || (t.EventID == nil && next == nil) || (t.EventID != nil && next == *t.EventID) {
			return nil
		}
		var open int64
		err = tx.Model(&models.CashSession{}).Where("terminal_id = ? AND closed_at IS NULL", t.ID).Count(&open).Error
		if err == nil && open > 0 {
			err = bad(409, "cash_open", "este terminal tem a caixa aberta; feche-a antes de o mudar de evento")
		}
		return err
	})
}

// NewActivationCode gera um código de uso único. A chave actual só é trocada
// quando o código for usado. Em gestão própria, o organizador activa os que recebeu.
func (h *Handler) NewActivationCode(c *gin.Context) {
	if err := needOwnPlan(h.DB, c); err != nil {
		respondError(c, err)
		return
	}
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	code := services.RandomFrom("ABCDEFGHJKLMNPQRSTUVWXYZ23456789", 10)
	expires := time.Now().Add(time.Hour)
	err := h.change(c, "terminal.activation_code", id.String, gin.H{}, func(tx *gorm.DB) error {
		var t models.Terminal
		if err := own(c, tx, "organizer_id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&t, "id = ?", id).Error; err != nil {
			return err
		}
		if err := theirTerminal(tx, c, t); err != nil {
			return err
		}
		r := tx.Exec("UPDATE terminals SET activation_hash = ?, activation_expires_at = ? WHERE id = ? AND active",
			services.SHA256(code), expires, id)
		if r.Error == nil && r.RowsAffected == 0 {
			return bad(404, "not_found", "terminal inexistente ou inactivo")
		}
		return r.Error
	})
	send(c, 201, gin.H{"activation_code": code, "expires_at": expires}, err)
}

func (h *Handler) ActivateTerminal(c *gin.Context) {
	var in struct {
		Code string `json:"activation_code" binding:"required,max=30"`
	}
	if !bind(c, &in) {
		return
	}
	limitKey := "activate:" + c.ClientIP()
	if !h.Limiter.Take(limitKey) {
		respondError(c, bad(429, "too_many_attempts", "demasiadas tentativas; tente dentro de 15 minutos"))
		return
	}
	key := services.RandomHex(32)
	var t []models.Terminal
	err := h.DB.Raw(`UPDATE terminals SET key_hash = ?, activation_hash = NULL, activation_expires_at = NULL
		WHERE activation_hash = ? AND activation_expires_at > now() AND active RETURNING *`,
		services.SHA256(key), services.SHA256(strings.ToUpper(strings.TrimSpace(in.Code)))).Scan(&t).Error
	if err == nil && len(t) == 0 {
		err = bad(400, "invalid_code", "código inválido ou expirado")
	}
	if err != nil {
		respondError(c, err)
		return
	}
	h.Limiter.Reset(limitKey)
	c.JSON(200, gin.H{"terminal_key": key, "terminal": t[0]})
}

// ── Cartões ──

// cardView mostra ao administrador os códigos que normalmente ficam ocultos.
type cardView struct {
	models.Card
	QRCodeValue string  `json:"qr_code"`
	NFC         *string `json:"nfc_uid"`
	HasPIN      bool    `json:"has_pin"`
}

func viewCard(k models.Card) cardView { return cardView{k, k.QRCode, k.NFCUID, k.PinHash != nil} }

func (h *Handler) ListCards(c *gin.Context) {
	limit, offset := page(c)
	q := h.DB.Model(&models.Card{})
	if s := c.Query("status"); s != "" {
		q = q.Where("status = ?", s)
	}
	if n := c.Query("card_number"); n != "" {
		q = q.Where("card_number = ?", n)
	}
	q = q.Session(&gorm.Session{})
	var total int64
	rows, out := []models.Card{}, []cardView{}
	err := q.Count(&total).Error
	if err == nil {
		err = q.Order("created_at DESC, id").Limit(limit).Offset(offset).Find(&rows).Error
	}
	for _, k := range rows {
		out = append(out, viewCard(k))
	}
	send(c, 200, gin.H{"cards": out, "total": total}, err)
}

var numberFormat = regexp.MustCompile(`^[0-9]{6,20}$`)

type cardInput struct {
	CardNumber string  `json:"card_number"`
	QRCode     string  `json:"qr_code" binding:"max=200"`
	NFCUID     *string `json:"nfc_uid"`
	Technology string  `json:"technology" binding:"max=50"`
}

// card valida os dados; número e QR podem vir impressos no cartão ou ser gerados.
func (in cardInput) card() (k models.Card, err error) {
	k = models.Card{CardNumber: strings.ReplaceAll(in.CardNumber, " ", ""), QRCode: strings.TrimSpace(in.QRCode),
		Technology: in.Technology, Status: "active"}
	if k.CardNumber == "" {
		k.CardNumber = services.NewCardNumber()
	}
	if !numberFormat.MatchString(k.CardNumber) {
		return k, bad(400, "invalid_number", "o número do cartão deve ter 6 a 20 dígitos")
	}
	if k.QRCode == "" {
		k.QRCode = services.NewQRCode()
	}
	if k.Technology == "" {
		k.Technology = "mifare_classic_1k"
	}
	if in.NFCUID != nil {
		uid, err := services.NormalizeUID(*in.NFCUID)
		if err != nil {
			return k, err
		}
		k.NFCUID = &uid
	}
	return k, nil
}

func (h *Handler) CreateCard(c *gin.Context) {
	var in cardInput
	if !bind(c, &in) {
		return
	}
	k, err := in.card()
	if err != nil {
		respondError(c, err)
		return
	}
	err = h.change(c, "card.created", func() string { return k.ID.String() }, gin.H{"card_number": k.CardNumber},
		func(tx *gorm.DB) error { return tx.Create(&k).Error })
	send(c, 201, viewCard(k), err)
}

// ImportCards regista até 1000 cartões; se uma linha falhar, nenhuma é gravada.
func (h *Handler) ImportCards(c *gin.Context) {
	var in struct {
		Cards []cardInput `json:"cards" binding:"required,min=1,max=1000,dive"`
	}
	if !bind(c, &in) {
		return
	}
	err := h.change(c, "card.imported", func() string { return "" }, gin.H{"count": len(in.Cards)}, func(tx *gorm.DB) error {
		for i, row := range in.Cards {
			k, err := row.card()
			if err == nil {
				err = tx.Create(&k).Error
			}
			var e *services.Error
			switch {
			case errors.As(err, &e):
				return bad(e.Status, e.Code, fmt.Sprintf("linha %d: %s", i+1, e.Message))
			case errors.Is(err, gorm.ErrDuplicatedKey):
				return bad(409, "duplicate", fmt.Sprintf("linha %d: número, QR ou UID já registado", i+1))
			case err != nil:
				return err
			}
		}
		return nil
	})
	send(c, 201, gin.H{"imported": len(in.Cards)}, err)
}

func (h *Handler) UpdateCard(c *gin.Context) {
	var in struct {
		Status *string `json:"status" binding:"omitempty,oneof=active blocked"`
		NFCUID *string `json:"nfc_uid"`
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	f := map[string]any{}
	set(f, "status", in.Status)
	if in.NFCUID != nil {
		uid, err := services.NormalizeUID(*in.NFCUID)
		if err != nil {
			respondError(c, err)
			return
		}
		f["nfc_uid"] = uid
	}
	if len(f) == 0 {
		respondError(c, bad(400, "empty", "nada para alterar"))
		return
	}
	var k models.Card
	err := h.change(c, "card.updated", id.String, f, func(tx *gorm.DB) error {
		if err := tx.Model(&models.Card{}).Where("id = ?", id).Updates(f).Error; err != nil {
			return err
		}
		return tx.First(&k, "id = ?", id).Error
	})
	send(c, 200, viewCard(k), err)
}

// ── Terminal em operação ──

const txColumns = `transactions.*,
	(SELECT r.id FROM transactions r WHERE r.reverses_id = transactions.id) AS reversed_by_id,
	(SELECT u.username FROM users u WHERE u.id = transactions.operator_id) AS operator_name,
	(SELECT t.code FROM terminals t WHERE t.id = transactions.terminal_id) AS terminal_code,
	(SELECT b.name FROM bars b WHERE b.id = transactions.bar_id) AS bar_name,
	(SELECT m.name FROM payment_methods m WHERE m.id = transactions.payment_method_id) AS method_name,
	(SELECT right(k.card_number, 4) FROM wallets w JOIN cards k ON k.id = w.card_id WHERE w.id = transactions.wallet_id) AS card_last4`

// terminalEvent devolve o evento em que o terminal está a trabalhar.
func (h *Handler) terminalEvent(t models.Terminal) (*models.Event, error) {
	id := t.EventID
	if t.Type == models.TerminalSales && t.BarID != nil {
		var b models.Bar
		if err := h.DB.First(&b, "id = ?", *t.BarID).Error; err != nil {
			return nil, err
		}
		id = b.EventID
	}
	if id == nil {
		return nil, bad(409, "no_event", "o terminal não está associado a um evento")
	}
	var e models.Event
	err := h.DB.First(&e, "id = ?", *id).Error
	return &e, err
}

// checkOperator confirma que o utilizador pode trabalhar neste terminal.
func (h *Handler) checkOperator(a services.Actor) error {
	if a.Terminal.Type == models.TerminalRecharge {
		if a.User.Role != models.RoleRecharge && a.User.Role != models.RoleSuper {
			return bad(403, "forbidden", "este terminal ("+a.Terminal.Code+") é de recargas; entre com um operador de recargas")
		}
		e, err := h.terminalEvent(a.Terminal)
		if err != nil {
			return err
		}
		return services.RequireTeam(a.User, e)
	}
	if a.User.Role != models.RoleSeller {
		return bad(403, "forbidden", "este terminal ("+a.Terminal.Code+") é de vendas; entre com um vendedor")
	}
	var n int64
	if a.Terminal.BarID != nil {
		if err := h.DB.Table("bar_users").Where("bar_id = ? AND user_id = ?", *a.Terminal.BarID, a.User.ID).Count(&n).Error; err != nil {
			return err
		}
	}
	if n == 0 {
		return bad(403, "not_assigned", "o seu utilizador não está associado ao bar deste terminal; fale com o supervisor")
	}
	return nil
}

// Session dá à app tudo o que precisa ao abrir.
func (h *Handler) Session(c *gin.Context) {
	a := actor(c)
	if err := h.checkOperator(a); err != nil {
		respondError(c, err)
		return
	}
	e, err := h.terminalEvent(a.Terminal)
	if err != nil {
		respondError(c, err)
		return
	}
	out := gin.H{"user": a.User, "terminal": a.Terminal, "event": e}
	if a.Terminal.Type == models.TerminalSales {
		var b models.Bar
		if err = h.DB.First(&b, "id = ?", *a.Terminal.BarID).Error; err == nil {
			out["bar"] = b
			out["products"], err = services.BarMenu(h.DB, b.ID, true)
		}
	} else {
		type method struct {
			models.PaymentMethod
			ForRecharge bool `json:"for_recharge"`
			ForRefund   bool `json:"for_refund"`
		}
		ms := []method{}
		err = h.DB.Raw(`SELECT m.*, em.for_recharge, em.for_refund FROM payment_methods m
			JOIN event_payment_methods em ON em.payment_method_id = m.id
			WHERE em.event_id = ? AND m.active ORDER BY m.name`, e.ID).Scan(&ms).Error
		out["payment_methods"] = ms
		if err == nil {
			out["cash"], err = h.openCash(a)
		}
	}
	send(c, 200, out, err)
}

// LookupCard mostra saldo e últimas transacções do cartão, só no evento do terminal.
// É POST para o código do cartão não ficar nos registos de acesso.
func (h *Handler) LookupCard(c *gin.Context) {
	var ref services.CardRef
	if !bind(c, &ref) {
		return
	}
	a := actor(c)
	if err := h.checkOperator(a); err != nil {
		respondError(c, err)
		return
	}
	e, err := h.terminalEvent(a.Terminal)
	if err != nil {
		respondError(c, err)
		return
	}
	k, err := services.FindCard(h.DB, ref)
	if err != nil {
		respondError(c, err)
		return
	}
	var ws []models.Wallet
	txs := []models.Transaction{}
	err = h.DB.Where("card_id = ? AND event_id = ?", k.ID, e.ID).Find(&ws).Error
	var balance int64
	if err == nil && len(ws) == 1 {
		balance = ws[0].BalanceCents
		limit, offset := page(c)
		err = h.DB.Select(txColumns).Preload("Items").Where("wallet_id = ?", ws[0].ID).
			Order("created_at DESC").Limit(limit).Offset(offset).Find(&txs).Error
	}
	send(c, 200, gin.H{"card": k, "has_pin": k.PinHash != nil, "has_wallet": len(ws) == 1,
		"balance_cents": balance, "transactions": txs}, err)
}

// Operation diz se uma operação enviada chegou a ser registada, para quando a
// app ficou sem resposta. Nunca executa nada.
func (h *Handler) Operation(c *gin.Context) {
	key, ok := paramID(c, "key")
	if !ok {
		return
	}
	txs := []models.Transaction{}
	err := h.DB.Select(txColumns).Preload("Items").
		Where("terminal_id = ? AND idempotency_key = ?", actor(c).Terminal.ID, key).Find(&txs).Error
	if len(txs) == 0 {
		send(c, 200, gin.H{"transaction": nil}, err)
		return
	}
	send(c, 200, gin.H{"transaction": txs[0]}, err)
}

// MyTransactions lista o que este operador fez neste terminal.
func (h *Handler) MyTransactions(c *gin.Context) {
	a := actor(c)
	limit, offset := page(c)
	txs := []models.Transaction{}
	err := h.DB.Select(txColumns).Preload("Items").
		Where("terminal_id = ? AND operator_id = ?", a.Terminal.ID, a.User.ID).
		Order("created_at DESC").Limit(limit).Offset(offset).Find(&txs).Error
	send(c, 200, gin.H{"transactions": txs}, err)
}

// CardCodes devolve número e QR para imprimir. Exige o cartão físico num
// terminal de recarga, porque com o QR podem fazer-se compras.
func (h *Handler) CardCodes(c *gin.Context) {
	var ref services.CardRef
	if !bind(c, &ref) {
		return
	}
	a := actor(c)
	err := h.checkOperator(a)
	if err == nil && (a.Terminal.Type != models.TerminalRecharge || ref.By != "nfc") {
		err = bad(403, "card_required", "encoste o cartão num terminal de recarga")
	}
	var k *models.Card
	if err == nil {
		k, err = services.FindCard(h.DB, ref)
	}
	if err == nil && k.Status != "active" {
		err = bad(403, "card_blocked", "cartão bloqueado")
	}
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(200, gin.H{"card_number": k.CardNumber, "qr_code": k.QRCode})
}

func (h *Handler) SetCardPIN(c *gin.Context) {
	var in struct {
		Card services.CardRef `json:"card" binding:"required"`
		PIN  string           `json:"pin" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	a := actor(c)
	if err := h.checkOperator(a); err != nil || a.Terminal.Type != models.TerminalRecharge {
		if err == nil {
			err = bad(403, "wrong_terminal", "o PIN só pode ser definido num terminal de recarga")
		}
		respondError(c, err)
		return
	}
	k, err := services.FindCard(h.DB, in.Card)
	if err == nil && in.Card.By != "nfc" && !(in.Card.By == "qr" && k.NFCUID == nil) {
		err = bad(400, "card_required", "definir o PIN exige a leitura do cartão por NFC")
	}
	if err == nil && k.Status != "active" {
		err = bad(403, "card_blocked", "cartão bloqueado")
	}
	if err != nil {
		respondError(c, err)
		return
	}
	hash, err := services.HashPIN(in.PIN)
	if err == nil {
		err = h.change(c, "card.pin_set", k.ID.String, gin.H{"terminal_id": a.Terminal.ID}, func(tx *gorm.DB) error {
			return tx.Exec("UPDATE cards SET pin_hash = ?, pin_attempts = 0, pin_locked_until = NULL WHERE id = ?", hash, k.ID).Error
		})
	}
	send(c, 200, gin.H{"message": "PIN definido"}, err)
}

// sendTx responde com os nomes de que o recibo precisa. A operação já está gravada:
// se esta leitura falhar, responde na mesma com sucesso.
func (h *Handler) sendTx(c *gin.Context, t *models.Transaction, err error) {
	if err == nil {
		var full models.Transaction
		if h.DB.Select(txColumns).Preload("Items").First(&full, "id = ?", t.ID).Error == nil {
			t = &full
		}
	}
	send(c, 201, t, err)
}

func (h *Handler) Recharge(c *gin.Context) {
	var in services.RechargeInput
	if bind(c, &in) {
		t, err := h.Money.Recharge(actor(c), in)
		h.sendTx(c, t, err)
	}
}

func (h *Handler) Purchase(c *gin.Context) {
	var in services.PurchaseInput
	if bind(c, &in) {
		t, err := h.Money.Purchase(actor(c), in)
		h.sendTx(c, t, err)
	}
}

func (h *Handler) QuoteRefund(c *gin.Context) {
	var in struct {
		Card services.CardRef `json:"card" binding:"required"`
	}
	if bind(c, &in) {
		q, err := h.Money.QuoteRefund(actor(c), in.Card)
		send(c, 200, q, err)
	}
}

func (h *Handler) Refund(c *gin.Context) {
	var in services.RefundInput
	if bind(c, &in) {
		t, err := h.Money.Refund(actor(c), in)
		h.sendTx(c, t, err)
	}
}

func (h *Handler) Reverse(c *gin.Context) {
	var in services.ReverseInput
	id, ok := paramID(c, "id")
	if ok && bind(c, &in) {
		t, err := h.Money.Reverse(actor(c), id, in)
		h.sendTx(c, t, err)
	}
}
