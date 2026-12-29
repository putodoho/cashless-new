package handlers

import (
	"strings"

	"cashless-system/middleware"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const cashColumns = `s.*, t.code AS terminal_code, e.name AS event_name,
	COALESCE(NULLIF(o.name, ''), o.username) AS operator_name,
	COALESCE(NULLIF(cb.name, ''), cb.username, '') AS closed_by_name,
	COALESCE(NULLIF(rb.name, ''), rb.username, '') AS reviewed_by_name,
	k.missing_cents, k.extra_cents`

// Falta e sobra ficam separadas: uma falta em dinheiro não se esconde numa sobra em M-Pesa.
const cashFrom = `cash_sessions s JOIN terminals t ON t.id = s.terminal_id JOIN events e ON e.id = s.event_id
	JOIN users o ON o.id = s.operator_id LEFT JOIN users cb ON cb.id = s.closed_by LEFT JOIN users rb ON rb.id = s.reviewed_by
	CROSS JOIN LATERAL (SELECT
		COALESCE(SUM(expected_cents - counted_cents) FILTER (WHERE counted_cents < expected_cents), 0) AS missing_cents,
		COALESCE(SUM(counted_cents - expected_cents) FILTER (WHERE counted_cents > expected_cents), 0) AS extra_cents
		FROM cash_counts WHERE cash_session_id = s.id) k`

type cashRow struct {
	models.CashSession
	TerminalCode   string              `json:"terminal_code"`
	EventName      string              `json:"event_name"`
	OperatorName   string              `json:"operator_name"`
	ClosedByName   string              `json:"closed_by_name"`
	ReviewedByName string              `json:"reviewed_by_name"`
	MissingCents   int64               `json:"missing_cents"`
	ExtraCents     int64               `json:"extra_cents"`
	Lines          []services.CashLine `json:"lines,omitempty" gorm:"-"`
}

// cashDetail devolve uma caixa com o acerto por método.
func (h *Handler) cashDetail(id uuid.UUID) (*cashRow, error) {
	var r cashRow
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY").Error; err != nil {
			return err
		}
		q := tx.Table(cashFrom).Select(cashColumns).Where("s.id = ?", id).Scan(&r)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 {
			return bad(404, "cash_not_found", "caixa não encontrada")
		}
		var err error
		r.Lines, err = services.CashLines(tx, id)
		return err
	})
	return &r, err
}

// ── No terminal ──

// openCash descreve a caixa aberta no terminal. Nunca inclui o valor esperado:
// o operador conta primeiro e só depois vê a diferença.
func (h *Handler) openCash(a services.Actor) (any, error) {
	var r []cashRow
	if err := h.DB.Table(cashFrom).Select(cashColumns).
		Where("s.terminal_id = ? AND s.closed_at IS NULL", a.Terminal.ID).Scan(&r).Error; err != nil || len(r) == 0 {
		return nil, err
	}
	lines, err := services.CashLines(h.DB, r[0].ID)
	if err != nil {
		return nil, err
	}
	methods := []gin.H{}
	for _, l := range lines {
		methods = append(methods, gin.H{"id": l.PaymentMethodID, "name": l.Name, "is_cash": l.IsCash})
	}
	return gin.H{"id": r[0].ID, "mine": r[0].OperatorID == a.User.ID, "operator_name": r[0].OperatorName,
		"opening_cents": r[0].OpeningCents, "opened_at": r[0].OpenedAt, "methods": methods}, nil
}

func (h *Handler) OpenCash(c *gin.Context) {
	var in struct {
		IdempotencyKey uuid.UUID `json:"idempotency_key" binding:"required"`
		OpeningCents   *int64    `json:"opening_cents" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	a := actor(c)
	var out any
	_, err := h.Money.OpenCash(a, in.IdempotencyKey, *in.OpeningCents)
	if err == nil {
		out, err = h.openCash(a)
	}
	send(c, 201, gin.H{"cash": out}, err)
}

func (h *Handler) CloseMyCash(c *gin.Context) {
	var in struct {
		Counts []services.CashCount `json:"counts" binding:"required,max=50,dive"`
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	a := actor(c)
	err := h.checkOperator(a)
	if err == nil {
		err = h.Money.CloseCash(a.User, &a, id, in.Counts, "")
	}
	h.sendCash(c, id, err)
}

// LastCash devolve o último fecho deste operador neste terminal, para o voltar a imprimir.
func (h *Handler) LastCash(c *gin.Context) {
	a := actor(c)
	var ids []uuid.UUID
	err := h.DB.Model(&models.CashSession{}).Where("terminal_id = ? AND operator_id = ? AND closed_at IS NOT NULL", a.Terminal.ID, a.User.ID).
		Order("closed_at DESC").Limit(1).Pluck("id", &ids).Error
	if err == nil && len(ids) == 0 {
		err = bad(404, "cash_not_found", "ainda não fechou nenhuma caixa neste terminal")
	}
	if err != nil {
		respondError(c, err)
		return
	}
	h.sendCash(c, ids[0], nil)
}

func (h *Handler) sendCash(c *gin.Context, id uuid.UUID, err error) {
	var r *cashRow
	if err == nil {
		r, err = h.cashDetail(id)
	}
	send(c, 200, r, err)
}

// ── No painel, só Etickets ──

func (h *Handler) ListCash(c *gin.Context) {
	q := h.DB.Table(cashFrom)
	var err error
	for param, column := range map[string]string{"event_id": "s.event_id", "organizer_id": "e.organizer_id", "operator_id": "s.operator_id"} {
		if err == nil {
			q, err = filter(c, q, param, column)
		}
	}
	if err != nil {
		respondError(c, err)
		return
	}
	switch c.Query("status") {
	case "open":
		q = q.Where("s.closed_at IS NULL")
	case "closed":
		q = q.Where("s.closed_at IS NOT NULL")
	case "different":
		q = q.Where("k.missing_cents + k.extra_cents > 0")
	}
	q = q.Session(&gorm.Session{})
	type operatorRow struct {
		ID           uuid.UUID `json:"id"`
		Name         string    `json:"name"`
		Sessions     int64     `json:"sessions"`
		Open         int64     `json:"open"`
		MissingCents int64     `json:"missing_cents"`
		ExtraCents   int64     `json:"extra_cents"`
	}
	limit, offset := page(c)
	var total int64
	rows, operators := []cashRow{}, []operatorRow{}
	if err = q.Count(&total).Error; err == nil {
		err = q.Select(cashColumns).Order("s.closed_at IS NOT NULL, s.opened_at DESC, s.id").Limit(limit).Offset(offset).Scan(&rows).Error
	}
	if err == nil {
		err = q.Select(`o.id, COALESCE(NULLIF(o.name, ''), o.username) AS name, COUNT(*) AS sessions,
			COUNT(*) FILTER (WHERE s.closed_at IS NULL) AS open,
			SUM(k.missing_cents) AS missing_cents, SUM(k.extra_cents) AS extra_cents`).
			Group("o.id").Order("SUM(k.missing_cents) DESC, name").Limit(200).Scan(&operators).Error
	}
	send(c, 200, gin.H{"cash_sessions": rows, "total": total, "operators": operators}, err)
}

func (h *Handler) GetCash(c *gin.Context) {
	if id, ok := paramID(c, "id"); ok {
		h.sendCash(c, id, nil)
	}
}

// CloseCash fecha a caixa de um operador que saiu sem a fechar ou cujo terminal avariou.
func (h *Handler) CloseCash(c *gin.Context) {
	var in struct {
		Counts []services.CashCount `json:"counts" binding:"required,max=50,dive"`
		Note   string               `json:"note" binding:"required,max=300"`
	}
	id, ok := paramID(c, "id")
	if ok && bind(c, &in) {
		h.sendCash(c, id, h.Money.CloseCash(middleware.User(c), nil, id, in.Counts, in.Note))
	}
}

// ReviewCash regista a explicação de uma diferença. Os valores não mudam.
func (h *Handler) ReviewCash(c *gin.Context) {
	var in struct {
		Note string `json:"note" binding:"required,max=300"`
	}
	id, ok := paramID(c, "id")
	if !ok || !bind(c, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	err := h.change(c, "cash.reviewed", id.String, in, func(tx *gorm.DB) error {
		if in.Note == "" {
			return bad(400, "reason_required", "escreva a observação")
		}
		r := tx.Exec("UPDATE cash_sessions SET review_note = ?, reviewed_by = ?, reviewed_at = now() WHERE id = ? AND closed_at IS NOT NULL",
			in.Note, middleware.User(c).ID, id)
		if r.Error == nil && r.RowsAffected == 0 {
			return bad(409, "cash_not_closed", "a caixa ainda não foi fechada")
		}
		return r.Error
	})
	h.sendCash(c, id, err)
}
