package handlers

import (
	"slices"
	"time"

	"cashless-system/middleware"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── Organizadores ──

func (h *Handler) ListOrganizers(c *gin.Context) {
	rows := []models.Organizer{}
	err := h.DB.Preload("PaymentMethods").Order("name").Find(&rows).Error
	send(c, 200, gin.H{"organizers": rows}, err)
}

func (h *Handler) CreateOrganizer(c *gin.Context) {
	var in struct {
		Name string `json:"name" binding:"required,max=150"`
	}
	if !bind(c, &in) {
		return
	}
	o := models.Organizer{Name: in.Name, Active: true}
	err := h.change(c, "organizer.created", func() string { return o.ID.String() }, in, func(tx *gorm.DB) error { return tx.Create(&o).Error })
	send(c, 201, o, err)
}

// ── Eventos ──

type eventInput struct {
	Name                  *string    `json:"name" binding:"omitempty,min=1,max=150"`
	StartsAt              *time.Time `json:"starts_at"`
	EndsAt                *time.Time `json:"ends_at"`
	MaxRechargeCents      *int64     `json:"max_recharge_cents" binding:"omitempty,min=1"`
	RefundWindowHours     *int       `json:"refund_window_hours" binding:"omitempty,min=0,max=8760"`
	FeeDuringType         *string    `json:"fee_during_type" binding:"omitempty,oneof=percent fixed"`
	FeeDuringValue        *int64     `json:"fee_during_value" binding:"omitempty,min=0"`
	FeeAfterType          *string    `json:"fee_after_type" binding:"omitempty,oneof=percent fixed"`
	FeeAfterValue         *int64     `json:"fee_after_value" binding:"omitempty,min=0"`
	PinThresholdCents     *int64     `json:"pin_threshold_cents" binding:"omitempty,min=0"`
	NoPinDailyLimitCents  *int64     `json:"no_pin_daily_limit_cents" binding:"omitempty,min=0"`
	CancelApprovalCents   *int64     `json:"cancel_approval_cents" binding:"omitempty,min=0"`
	CancelApprovalMinutes *int       `json:"cancel_approval_minutes" binding:"omitempty,min=0"`
	CommissionBP          *int64     `json:"commission_bp" binding:"omitempty,min=0,max=10000"`
}

func (in eventInput) fields() map[string]any {
	f := map[string]any{}
	set(f, "name", in.Name)
	set(f, "starts_at", in.StartsAt)
	set(f, "ends_at", in.EndsAt)
	set(f, "max_recharge_cents", in.MaxRechargeCents)
	set(f, "refund_window_hours", in.RefundWindowHours)
	set(f, "fee_during_type", in.FeeDuringType)
	set(f, "fee_during_value", in.FeeDuringValue)
	set(f, "fee_after_type", in.FeeAfterType)
	set(f, "fee_after_value", in.FeeAfterValue)
	set(f, "pin_threshold_cents", in.PinThresholdCents)
	set(f, "no_pin_daily_limit_cents", in.NoPinDailyLimitCents)
	set(f, "cancel_approval_cents", in.CancelApprovalCents)
	set(f, "cancel_approval_minutes", in.CancelApprovalMinutes)
	set(f, "commission_bp", in.CommissionBP)
	return f
}

// allowed impede um organizador de mexer na comissão e, sem gestão própria, nas taxas e limites.
func (in eventInput) allowed(c *gin.Context, selfManaged bool) error {
	if !isOrganizer(c) {
		return nil
	}
	for k := range in.fields() {
		if k == "commission_bp" || (!selfManaged && k != "name" && k != "starts_at" && k != "ends_at") {
			return bad(403, "forbidden", "taxas, limites e comissão são definidos pela Etickets")
		}
	}
	return nil
}

func (h *Handler) ListEvents(c *gin.Context) {
	rows := []models.Event{}
	q, err := scope(c, h.DB.Order("starts_at DESC"), "organizer_id")
	if err == nil {
		err = q.Find(&rows).Error
	}
	send(c, 200, gin.H{"events": rows}, err)
}

func (h *Handler) CreateEvent(c *gin.Context) {
	var in struct {
		OrganizerID *uuid.UUID `json:"organizer_id"`
		eventInput
	}
	if !bind(c, &in) {
		return
	}
	org, err := ownerOf(c, in.OrganizerID)
	if err != nil {
		respondError(c, err)
		return
	}
	if in.Name == nil || in.StartsAt == nil || in.EndsAt == nil {
		respondError(c, bad(400, "missing", "name, starts_at e ends_at são obrigatórios"))
		return
	}
	// Valores iniciais prudentes; todos configuráveis.
	e := models.Event{OrganizerID: org, Name: *in.Name, StartsAt: *in.StartsAt, EndsAt: *in.EndsAt,
		Status: models.EventDraft, MaxRechargeCents: 1000000, RefundWindowHours: 12,
		FeeDuringType: "percent", FeeAfterType: "percent",
		PinThresholdCents: 50000, NoPinDailyLimitCents: 100000,
		CancelApprovalCents: 100000, CancelApprovalMinutes: 15}
	err = h.change(c, "event.created", func() string { return e.ID.String() }, in.fields(), func(tx *gorm.DB) error {
		if err := checkPlan(tx, c, e.StartsAt); err != nil {
			return err
		}
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		// Com livre passe, o evento nasce aberto, com as condições acordadas.
		pass, err := hasPass(tx, c)
		if err == nil && pass {
			err = openWithPass(tx, c, e.ID)
		}
		if err != nil {
			return err
		}
		// Só depois se aplica o que foi pedido: em gestão própria, as taxas são escolhidas por ele.
		if err := tx.First(&e, "id = ?", e.ID).Error; err != nil {
			return err
		}
		if err := in.allowed(c, e.SelfManaged); err != nil {
			return err
		}
		if err := tx.Model(&models.Event{}).Where("id = ?", e.ID).Updates(in.fields()).Error; err != nil {
			return err
		}
		id := e.ID
		e = models.Event{}
		return tx.First(&e, "id = ?", id).Error
	})
	send(c, 201, e, err)
}

func (h *Handler) UpdateEvent(c *gin.Context) {
	var in eventInput
	if !bind(c, &in) {
		return
	}
	update(h, c, "event.updated", in.fields(), func(tx *gorm.DB, e models.Event) error {
		if err := in.allowed(c, e.SelfManaged); err != nil {
			return err
		}
		if in.StartsAt != nil && in.StartsAt.After(e.StartsAt) { // adiar conta como evento novo
			if err := checkPlan(tx, c, *in.StartsAt); err != nil {
				return err
			}
		}
		if isOrganizer(c) && e.Status != models.EventDraft {
			pass, err := hasPass(tx, c)
			if err != nil {
				return err
			}
			if !pass || e.Status == models.EventClosed {
				return bad(409, "invalid_state", "o evento já não pode ser alterado aqui; peça a alteração à Etickets")
			}
		}
		if e.Status == models.EventClosed && in.CommissionBP != nil && *in.CommissionBP != e.CommissionBP {
			return bad(409, "invalid_state", "a comissão não pode mudar depois do fecho")
		}
		return nil
	})
}

// moveEvent muda o estado: draft → submitted → active → closed. A Etickets pode devolver
// um evento enviado ao rascunho e activar directamente um rascunho seu.
func (h *Handler) moveEvent(c *gin.Context, from []string, to string, extra map[string]any, check func(tx *gorm.DB, e models.Event) error) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	f := map[string]any{"status": to}
	for k, v := range extra {
		f[k] = v
	}
	var e models.Event
	details := gin.H{}
	for _, k := range []string{"review_note", "commission_bp"} {
		if v, ok := extra[k]; ok && v != "" {
			details[k] = v
		}
	}
	err := h.change(c, "event."+to, id.String, details, func(tx *gorm.DB) error {
		if err := own(c, tx, "organizer_id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&e, "id = ?", id).Error; err != nil {
			return err
		}
		if !slices.Contains(from, e.Status) {
			return bad(409, "invalid_state", "o evento está no estado "+e.Status)
		}
		if check != nil {
			if err := check(tx, e); err != nil {
				return err
			}
		}
		if err := tx.Model(&models.Event{}).Where("id = ?", id).Updates(f).Error; err != nil {
			return err
		}
		e = models.Event{}
		return tx.First(&e, "id = ?", id).Error
	})
	send(c, 200, e, err)
}

// SubmitEvent envia o evento à Etickets para aprovação.
func (h *Handler) SubmitEvent(c *gin.Context) {
	h.moveEvent(c, []string{models.EventDraft}, models.EventSubmitted, map[string]any{"review_note": ""}, func(tx *gorm.DB, e models.Event) error {
		var n int64
		err := tx.Raw(`SELECT COUNT(*) FROM bars b JOIN bar_products bp ON bp.bar_id = b.id AND bp.active
			JOIN products p ON p.id = bp.product_id AND p.active WHERE b.event_id = ? AND b.active`, e.ID).Scan(&n).Error
		if err == nil && n == 0 {
			err = bad(409, "event_incomplete", "antes de enviar, associe ao evento pelo menos um bar com produtos à venda")
		}
		return err
	})
}

// ReturnEvent devolve o evento ao organizador, com a razão.
func (h *Handler) ReturnEvent(c *gin.Context) {
	var in struct {
		Note string `json:"note" binding:"required,max=500"`
	}
	if bind(c, &in) {
		h.moveEvent(c, []string{models.EventSubmitted}, models.EventDraft, map[string]any{"review_note": in.Note}, nil)
	}
}

// ActivateEvent aprova o evento. A comissão pode ser fixada no mesmo passo.
// Um organizador com livre passe abre os seus, com as condições acordadas.
func (h *Handler) ActivateEvent(c *gin.Context) {
	var in struct {
		CommissionBP *int64 `json:"commission_bp" binding:"omitempty,min=0,max=10000"`
	}
	if c.Request.ContentLength != 0 && !bind(c, &in) {
		return
	}
	if isOrganizer(c) {
		h.activateWithPass(c, in.CommissionBP != nil)
		return
	}
	f := map[string]any{"review_note": ""}
	set(f, "commission_bp", in.CommissionBP)
	// O evento guarda o plano que o organizador tem neste momento.
	f["self_managed"] = gorm.Expr("(SELECT o.self_managed FROM organizers o WHERE o.id = events.organizer_id)")
	h.moveEvent(c, []string{models.EventDraft, models.EventSubmitted}, models.EventActive, f, func(tx *gorm.DB, e models.Event) error {
		_, err := lockOrganizer(tx, e.OrganizerID)
		return err
	})
}

func (h *Handler) activateWithPass(c *gin.Context, triesCommission bool) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	var e models.Event
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := needPass(tx, c); err != nil {
			return err
		}
		if triesCommission {
			return bad(403, "forbidden", "a comissão é definida pela Etickets")
		}
		if err := own(c, tx, "organizer_id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&e, "id = ?", id).Error; err != nil {
			return err
		}
		if e.Status != models.EventDraft && e.Status != models.EventSubmitted {
			return bad(409, "invalid_state", "o evento está no estado "+e.Status)
		}
		if err := checkPlan(tx, c, e.StartsAt); err != nil {
			return err
		}
		if err := openWithPass(tx, c, id); err != nil {
			return err
		}
		e = models.Event{}
		return tx.First(&e, "id = ?", id).Error
	})
	send(c, 200, e, err)
}

// CloseEvent termina as vendas e começa a contar o prazo de devolução. Fecha quem
// responde pelas devoluções: a Etickets ou, em gestão própria, o organizador.
func (h *Handler) CloseEvent(c *gin.Context) {
	if err := needOwnPlan(h.DB, c); err != nil {
		respondError(c, err)
		return
	}
	h.moveEvent(c, []string{models.EventActive}, models.EventClosed, map[string]any{"closed_at": gorm.Expr("clock_timestamp()")},
		func(tx *gorm.DB, e models.Event) error { return needSelfManaged(c, e) })
}

// needSelfManaged impede um organizador de gerir o dinheiro de um evento que abriu com a Etickets.
func needSelfManaged(c *gin.Context, e models.Event) error {
	if isOrganizer(c) && !e.SelfManaged {
		return bad(403, "forbidden", "neste evento as recargas e o fecho são da Etickets")
	}
	return nil
}

// ── Produtos ──

func (h *Handler) ListProducts(c *gin.Context) {
	rows := []models.Product{}
	q, err := scope(c, h.DB.Order("category, name"), "organizer_id")
	if err == nil {
		err = q.Find(&rows).Error
	}
	send(c, 200, gin.H{"products": rows}, err)
}

func (h *Handler) CreateProduct(c *gin.Context) {
	var in struct {
		OrganizerID *uuid.UUID `json:"organizer_id"`
		Name        string     `json:"name" binding:"required,max=150"`
		Description string     `json:"description"`
		Category    string     `json:"category"`
		ImageURL    string     `json:"image_url"`
		PriceCents  int64      `json:"price_cents" binding:"required,min=1,max=1000000000"`
	}
	if !bind(c, &in) {
		return
	}
	org, err := ownerOf(c, in.OrganizerID)
	if err != nil {
		respondError(c, err)
		return
	}
	p := models.Product{OrganizerID: org, Name: in.Name, Description: in.Description,
		Category: in.Category, ImageURL: in.ImageURL, PriceCents: in.PriceCents, Active: true}
	err = h.change(c, "product.created", func() string { return p.ID.String() }, in, func(tx *gorm.DB) error { return tx.Create(&p).Error })
	send(c, 201, p, err)
}

func (h *Handler) UpdateProduct(c *gin.Context) {
	var in struct {
		Name        *string `json:"name" binding:"omitempty,min=1,max=150"`
		Description *string `json:"description"`
		Category    *string `json:"category"`
		ImageURL    *string `json:"image_url"`
		PriceCents  *int64  `json:"price_cents" binding:"omitempty,min=1,max=1000000000"`
		Active      *bool   `json:"active"`
	}
	if !bind(c, &in) {
		return
	}
	f := map[string]any{}
	set(f, "name", in.Name)
	set(f, "description", in.Description)
	set(f, "category", in.Category)
	set(f, "image_url", in.ImageURL)
	set(f, "price_cents", in.PriceCents)
	set(f, "active", in.Active)
	update[models.Product](h, c, "product.updated", f)
}

// ── Bares ──

func (h *Handler) ListBars(c *gin.Context) {
	rows := []models.Bar{}
	q, err := scope(c, h.DB.Order("name"), "organizer_id")
	if err == nil {
		q, err = filter(c, q, "event_id", "event_id")
	}
	if err == nil {
		err = q.Find(&rows).Error
	}
	send(c, 200, gin.H{"bars": rows}, err)
}

func (h *Handler) CreateBar(c *gin.Context) {
	var in struct {
		OrganizerID     *uuid.UUID `json:"organizer_id"`
		EventID         *uuid.UUID `json:"event_id"`
		Name            string     `json:"name" binding:"required,max=100"`
		TerminalsWanted int        `json:"terminals_wanted" binding:"min=0,max=100"`
	}
	if !bind(c, &in) {
		return
	}
	org, err := ownerOf(c, in.OrganizerID)
	if err != nil {
		respondError(c, err)
		return
	}
	b := models.Bar{OrganizerID: org, EventID: in.EventID, Name: in.Name, Active: true, TerminalsWanted: in.TerminalsWanted}
	err = h.change(c, "bar.created", func() string { return b.ID.String() }, in, func(tx *gorm.DB) error {
		if err := openEvent(tx, b.EventID); err != nil {
			return err
		}
		return tx.Create(&b).Error
	})
	send(c, 201, b, err)
}

// openEvent recusa associar bares a um evento que já fechou.
func openEvent(tx *gorm.DB, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	var n int64
	err := tx.Model(&models.Event{}).Where("id = ? AND status = ?", *id, models.EventClosed).Count(&n).Error
	if err == nil && n > 0 {
		err = bad(409, "event_closed", "esse evento já fechou")
	}
	return err
}

func (h *Handler) UpdateBar(c *gin.Context) {
	var in struct {
		Name            *string    `json:"name" binding:"omitempty,min=1,max=100"`
		Active          *bool      `json:"active"`
		EventID         *uuid.UUID `json:"event_id"`
		RemoveEvent     bool       `json:"remove_event"`
		TerminalsWanted *int       `json:"terminals_wanted" binding:"omitempty,min=0,max=100"`
	}
	if !bind(c, &in) {
		return
	}
	f := map[string]any{}
	set(f, "name", in.Name)
	set(f, "active", in.Active)
	set(f, "event_id", in.EventID)
	set(f, "terminals_wanted", in.TerminalsWanted)
	if in.RemoveEvent {
		f["event_id"] = nil
	}
	update(h, c, "bar.updated", f, func(tx *gorm.DB, b models.Bar) error {
		next, moving := f["event_id"]
		if !moving || (b.EventID == nil && next == nil) || (b.EventID != nil && next == *b.EventID) {
			return nil
		}
		if isOrganizer(c) && b.EventID != nil {
			var n int64
			if err := tx.Model(&models.Event{}).Where("id = ? AND status = ?", *b.EventID, models.EventActive).Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return bad(409, "event_active", "o evento deste bar está a decorrer; peça a mudança à Etickets")
			}
		}
		if next == nil {
			return nil
		}
		return openEvent(tx, in.EventID)
	})
}

// bar carrega o bar do URL, respeitando o organizador do utilizador.
func (h *Handler) bar(c *gin.Context) (*models.Bar, bool) {
	id, ok := paramID(c, "id")
	if !ok {
		return nil, false
	}
	var b models.Bar
	q, err := scope(c, h.DB, "organizer_id")
	if err == nil {
		err = q.First(&b, "id = ?", id).Error
	}
	if err != nil {
		respondError(c, err)
		return nil, false
	}
	return &b, true
}

func (h *Handler) ListBarProducts(c *gin.Context) {
	if b, ok := h.bar(c); ok {
		items, err := services.BarMenu(h.DB, b.ID, false)
		send(c, 200, gin.H{"products": items}, err)
	}
}

// SetBarProduct adiciona o produto ao bar ou altera o preço e o estado nesse bar.
func (h *Handler) SetBarProduct(c *gin.Context) {
	var in struct {
		PriceCents *int64 `json:"price_cents" binding:"omitempty,min=1,max=1000000000"` // null = preço do catálogo
		Active     *bool  `json:"active"`                                               // omitido = activo
	}
	pid, ok := paramID(c, "product_id")
	if !ok || !bind(c, &in) {
		return
	}
	b, ok := h.bar(c)
	if !ok {
		return
	}
	active := in.Active == nil || *in.Active
	err := h.change(c, "bar.product_set", b.ID.String,
		gin.H{"product_id": pid, "price_cents": in.PriceCents, "active": active}, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO bar_products (bar_id, product_id, organizer_id, price_cents, active)
				VALUES (?, ?, ?, ?, ?) ON CONFLICT (bar_id, product_id)
				DO UPDATE SET price_cents = EXCLUDED.price_cents, active = EXCLUDED.active`,
				b.ID, pid, b.OrganizerID, in.PriceCents, active).Error
		})
	if err != nil {
		respondError(c, err)
		return
	}
	h.ListBarProducts(c)
}

func (h *Handler) RemoveBarProduct(c *gin.Context) {
	pid, ok := paramID(c, "product_id")
	if !ok {
		return
	}
	if b, ok := h.bar(c); ok {
		err := h.change(c, "bar.product_removed", b.ID.String, gin.H{"product_id": pid}, func(tx *gorm.DB) error {
			return tx.Exec("DELETE FROM bar_products WHERE bar_id = ? AND product_id = ?", b.ID, pid).Error
		})
		send(c, 200, gin.H{"message": "produto removido do bar"}, err)
	}
}

func (h *Handler) ListBarUsers(c *gin.Context) {
	if b, ok := h.bar(c); ok {
		users := []models.User{}
		err := h.DB.Joins("JOIN bar_users bu ON bu.user_id = users.id").Where("bu.bar_id = ?", b.ID).
			Order("username").Find(&users).Error
		send(c, 200, gin.H{"users": users}, err)
	}
}

func (h *Handler) AddBarUser(c *gin.Context) {
	uid, ok := paramID(c, "user_id")
	if !ok {
		return
	}
	if b, ok := h.bar(c); ok {
		err := h.change(c, "bar.user_added", b.ID.String, gin.H{"user_id": uid}, func(tx *gorm.DB) error {
			var u models.User
			if err := own(c, tx, "organizer_id").First(&u, "id = ?", uid).Error; err != nil {
				return err
			}
			if u.Role != models.RoleSeller {
				return bad(400, "not_seller", "só vendedores podem ser associados a bares")
			}
			if u.OrganizerID != nil && *u.OrganizerID != b.OrganizerID {
				return bad(400, "other_organizer", "este vendedor é de outro organizador")
			}
			return tx.Exec("INSERT INTO bar_users (bar_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING", b.ID, uid).Error
		})
		send(c, 200, gin.H{"message": "vendedor associado"}, err)
	}
}

func (h *Handler) RemoveBarUser(c *gin.Context) {
	uid, ok := paramID(c, "user_id")
	if !ok {
		return
	}
	if b, ok := h.bar(c); ok {
		err := h.change(c, "bar.user_removed", b.ID.String, gin.H{"user_id": uid}, func(tx *gorm.DB) error {
			return tx.Exec("DELETE FROM bar_users WHERE bar_id = ? AND user_id = ?", b.ID, uid).Error
		})
		send(c, 200, gin.H{"message": "vendedor removido do bar"}, err)
	}
}

// ── Métodos de pagamento ──

func (h *Handler) ListPaymentMethods(c *gin.Context) {
	rows := []models.PaymentMethod{}
	err := h.DB.Order("name").Find(&rows).Error
	send(c, 200, gin.H{"payment_methods": rows}, err)
}

func (h *Handler) CreatePaymentMethod(c *gin.Context) {
	var in struct {
		Name              string `json:"name" binding:"required,max=50"`
		RequiresReference bool   `json:"requires_reference"`
	}
	if !bind(c, &in) {
		return
	}
	m := models.PaymentMethod{Name: in.Name, RequiresReference: in.RequiresReference, Active: true}
	err := h.change(c, "payment_method.created", func() string { return m.ID.String() }, in, func(tx *gorm.DB) error { return tx.Create(&m).Error })
	send(c, 201, m, err)
}

func (h *Handler) UpdatePaymentMethod(c *gin.Context) {
	var in struct {
		Name              *string `json:"name" binding:"omitempty,min=1,max=50"`
		RequiresReference *bool   `json:"requires_reference"`
		Active            *bool   `json:"active"`
	}
	if !bind(c, &in) {
		return
	}
	f := map[string]any{}
	set(f, "name", in.Name)
	set(f, "requires_reference", in.RequiresReference)
	set(f, "active", in.Active)
	update[models.PaymentMethod](h, c, "payment_method.updated", f)
}

func (h *Handler) ListEventMethods(c *gin.Context) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	rows := []models.EventPaymentMethod{}
	err := own(c, h.DB, "organizer_id").First(&models.Event{}, "id = ?", id).Error
	if err == nil {
		err = h.DB.Where("event_id = ?", id).Find(&rows).Error
	}
	send(c, 200, gin.H{"payment_methods": rows}, err)
}

// SetEventMethods substitui a lista de métodos aceites no evento.
func (h *Handler) SetEventMethods(c *gin.Context) {
	var in struct {
		Methods []models.EventPaymentMethod `json:"payment_methods" binding:"required"`
	}
	if err := needOwnPlan(h.DB, c); err != nil {
		respondError(c, err)
		return
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	err := h.change(c, "event.payment_methods", id.String, in, func(tx *gorm.DB) error {
		var e models.Event
		if err := own(c, tx, "organizer_id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&e, "id = ?", id).Error; err != nil {
			return err
		}
		if err := needSelfManaged(c, e); err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM event_payment_methods WHERE event_id = ?", id).Error; err != nil {
			return err
		}
		for _, m := range in.Methods {
			m.EventID = id
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		respondError(c, err)
		return
	}
	h.ListEventMethods(c)
}

func (h *Handler) ListAudit(c *gin.Context) {
	limit, offset := page(c)
	rows := []models.AuditLog{}
	err := h.DB.Order("id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	send(c, 200, gin.H{"audit": rows}, err)
}

func actor(c *gin.Context) services.Actor {
	return services.Actor{User: middleware.User(c), Terminal: c.MustGet("terminal").(models.Terminal)}
}
