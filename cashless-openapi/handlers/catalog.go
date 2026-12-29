package handlers

import (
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
	err := h.DB.Order("name").Find(&rows).Error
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
	return f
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
		OrganizerID uuid.UUID `json:"organizer_id" binding:"required"`
		eventInput
	}
	if !bind(c, &in) {
		return
	}
	if in.Name == nil || in.StartsAt == nil || in.EndsAt == nil {
		respondError(c, bad(400, "missing", "name, starts_at e ends_at são obrigatórios"))
		return
	}
	// Valores iniciais prudentes; todos configuráveis.
	e := models.Event{OrganizerID: in.OrganizerID, Name: *in.Name, StartsAt: *in.StartsAt, EndsAt: *in.EndsAt,
		Status: models.EventDraft, MaxRechargeCents: 1000000, RefundWindowHours: 12,
		FeeDuringType: "percent", FeeAfterType: "percent",
		PinThresholdCents: 50000, NoPinDailyLimitCents: 100000,
		CancelApprovalCents: 100000, CancelApprovalMinutes: 15}
	err := h.change(c, "event.created", func() string { return e.ID.String() }, in.fields(), func(tx *gorm.DB) error {
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Event{}).Where("id = ?", e.ID).Updates(in.fields()).Error; err != nil {
			return err
		}
		return tx.First(&e, "id = ?", e.ID).Error
	})
	send(c, 201, e, err)
}

func (h *Handler) UpdateEvent(c *gin.Context) {
	var in eventInput
	if bind(c, &in) {
		update[models.Event](h, c, "event.updated", in.fields())
	}
}

// moveEvent muda o estado: draft → active → closed. Não há caminho de volta.
func (h *Handler) moveEvent(c *gin.Context, from, to string, extra map[string]any) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	f := map[string]any{"status": to}
	for k, v := range extra {
		f[k] = v
	}
	var e models.Event
	err := h.change(c, "event."+to, id.String, gin.H{}, func(tx *gorm.DB) error {
		r := tx.Model(&models.Event{}).Where("id = ? AND status = ?", id, from).Updates(f)
		if r.Error != nil {
			return r.Error
		}
		if err := tx.First(&e, "id = ?", id).Error; err != nil {
			return err
		}
		if r.RowsAffected == 0 {
			return bad(409, "invalid_state", "o evento está no estado "+e.Status)
		}
		return nil
	})
	send(c, 200, e, err)
}

func (h *Handler) ActivateEvent(c *gin.Context) {
	h.moveEvent(c, models.EventDraft, models.EventActive, nil)
}

func (h *Handler) CloseEvent(c *gin.Context) {
	h.moveEvent(c, models.EventActive, models.EventClosed, map[string]any{"closed_at": gorm.Expr("clock_timestamp()")})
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
		OrganizerID uuid.UUID `json:"organizer_id" binding:"required"`
		Name        string    `json:"name" binding:"required,max=150"`
		Description string    `json:"description"`
		Category    string    `json:"category"`
		ImageURL    string    `json:"image_url"`
		PriceCents  int64     `json:"price_cents" binding:"required,min=1,max=1000000000"`
	}
	if !bind(c, &in) {
		return
	}
	p := models.Product{OrganizerID: in.OrganizerID, Name: in.Name, Description: in.Description,
		Category: in.Category, ImageURL: in.ImageURL, PriceCents: in.PriceCents, Active: true}
	err := h.change(c, "product.created", func() string { return p.ID.String() }, in, func(tx *gorm.DB) error { return tx.Create(&p).Error })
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
		OrganizerID uuid.UUID  `json:"organizer_id" binding:"required"`
		EventID     *uuid.UUID `json:"event_id"`
		Name        string     `json:"name" binding:"required,max=100"`
	}
	if !bind(c, &in) {
		return
	}
	b := models.Bar{OrganizerID: in.OrganizerID, EventID: in.EventID, Name: in.Name, Active: true}
	err := h.change(c, "bar.created", func() string { return b.ID.String() }, in, func(tx *gorm.DB) error { return tx.Create(&b).Error })
	send(c, 201, b, err)
}

func (h *Handler) UpdateBar(c *gin.Context) {
	var in struct {
		Name        *string    `json:"name" binding:"omitempty,min=1,max=100"`
		Active      *bool      `json:"active"`
		EventID     *uuid.UUID `json:"event_id"`
		RemoveEvent bool       `json:"remove_event"`
	}
	if !bind(c, &in) {
		return
	}
	f := map[string]any{}
	set(f, "name", in.Name)
	set(f, "active", in.Active)
	set(f, "event_id", in.EventID)
	if in.RemoveEvent {
		f["event_id"] = nil
	}
	update[models.Bar](h, c, "bar.updated", f)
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
			if err := tx.First(&u, "id = ?", uid).Error; err != nil {
				return err
			}
			if u.Role != models.RoleSeller {
				return bad(400, "not_seller", "só vendedores podem ser associados a bares")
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
	err := h.DB.Where("event_id = ?", id).Find(&rows).Error
	send(c, 200, gin.H{"payment_methods": rows}, err)
}

// SetEventMethods substitui a lista de métodos aceites no evento.
func (h *Handler) SetEventMethods(c *gin.Context) {
	var in struct {
		Methods []models.EventPaymentMethod `json:"payment_methods" binding:"required"`
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	err := h.change(c, "event.payment_methods", id.String, in, func(tx *gorm.DB) error {
		var e models.Event
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&e, "id = ?", id).Error; err != nil {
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
