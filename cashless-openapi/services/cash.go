package services

import (
	"errors"
	"strings"
	"time"

	"cashless-system/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// maxCash limita o troco e os valores contados (100 milhões de MZN).
const maxCash = 10_000_000_000

type CashCount struct {
	PaymentMethodID uuid.UUID `json:"payment_method_id" binding:"required"`
	CountedCents    int64     `json:"counted_cents"`
}

// CashLine é o acerto da caixa num método de pagamento.
type CashLine struct {
	PaymentMethodID uuid.UUID `json:"payment_method_id"`
	Name            string    `json:"name"`
	IsCash          bool      `json:"is_cash"`
	OpeningCents    int64     `json:"opening_cents"`
	RechargedCents  int64     `json:"recharged_cents"`
	RefundedCents   int64     `json:"refunded_cents"`
	ReversedCents   int64     `json:"reversed_cents"`
	Movements       int64     `json:"movements"`
	ExpectedCents   int64     `json:"expected_cents"`
	CountedCents    *int64    `json:"counted_cents"`
}

// lockCash devolve a caixa aberta do operador neste terminal. O bloqueio partilhado faz
// o fecho esperar pelas operações em curso, e impede as que cheguem depois.
func lockCash(tx *gorm.DB, a Actor, eventID uuid.UUID) (*uuid.UUID, error) {
	var s []models.CashSession
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
		Where("terminal_id = ? AND event_id = ? AND closed_at IS NULL", a.Terminal.ID, eventID).Find(&s).Error; err != nil {
		return nil, err
	}
	if len(s) == 0 {
		return nil, fail(409, "cash_closed", "a caixa está fechada; abra a caixa primeiro")
	}
	if s[0].OperatorID != a.User.ID {
		return nil, fail(409, "cash_other_operator", "a caixa deste terminal foi aberta por outro operador")
	}
	return &s[0].ID, nil
}

// OpenCash abre a caixa com o troco inicial.
func (m Money) OpenCash(a Actor, key uuid.UUID, openingCents int64) (*models.CashSession, error) {
	if err := requireOperator(a, models.TerminalRecharge, models.RoleRecharge, models.RoleSuper); err != nil {
		return nil, err
	}
	if key == uuid.Nil || openingCents < 0 || openingCents > maxCash {
		return nil, fail(400, "invalid_amount", "troco inicial inválido")
	}
	s := models.CashSession{TerminalID: a.Terminal.ID, OperatorID: a.User.ID, OpeningCents: openingCents, IdempotencyKey: key}
	err := m.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "cash"+a.Terminal.ID.String()).Error; err != nil {
			return err
		}
		var prev []models.CashSession
		if err := tx.Where("terminal_id = ? AND idempotency_key = ?", a.Terminal.ID, key).Find(&prev).Error; err != nil {
			return err
		}
		if len(prev) == 1 {
			if prev[0].OperatorID != a.User.ID || prev[0].OpeningCents != openingCents {
				return fail(409, "idempotency_conflict", "esta chave já foi usada noutra operação")
			}
			s = prev[0]
			return nil
		}
		e, err := lockEvent(tx, a.Terminal.EventID)
		if err != nil {
			return err
		}
		if e.Status != models.EventActive && (e.Status != models.EventClosed || time.Now().After(*e.RefundDeadline())) {
			return fail(409, "event_not_active", "só é possível abrir a caixa com o evento activo ou dentro do prazo de devolução")
		}
		var open []models.CashSession
		if err := tx.Where("closed_at IS NULL AND (terminal_id = ? OR operator_id = ?)", a.Terminal.ID, a.User.ID).Find(&open).Error; err != nil {
			return err
		}
		for _, o := range open {
			if o.TerminalID == a.Terminal.ID {
				return fail(409, "cash_already_open", "este terminal já tem uma caixa aberta")
			}
			var t models.Terminal
			if err := tx.First(&t, "id = ?", o.TerminalID).Error; err != nil {
				return err
			}
			return fail(409, "cash_open_elsewhere", "já tem a caixa aberta no terminal %s; feche-a primeiro", t.Code)
		}
		s.EventID = e.ID
		if err := tx.Create(&s).Error; err != nil {
			return err
		}
		return Audit(tx, a.User.ID, "cash.opened", s.ID.String(), map[string]any{"terminal": a.Terminal.Code, "opening_cents": openingCents})
	})
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// CashLines calcula o acerto por método: troco + recargas − devoluções pagas − recargas canceladas.
func CashLines(db *gorm.DB, sessionID uuid.UUID) ([]CashLine, error) {
	lines := []CashLine{}
	err := db.Raw(`SELECT m.id AS payment_method_id, m.name, m.is_cash,
			CASE WHEN m.is_cash THEN s.opening_cents ELSE 0 END AS opening_cents,
			COALESCE(SUM(t.amount_cents) FILTER (WHERE t.type = 'recharge'), 0) AS recharged_cents,
			COALESCE(SUM(t.amount_cents - t.fee_cents) FILTER (WHERE t.type = 'refund'), 0) AS refunded_cents,
			COALESCE(SUM(t.amount_cents) FILTER (WHERE t.type = 'reversal'), 0) AS reversed_cents,
			COUNT(t.id) AS movements, k.counted_cents
		FROM cash_sessions s CROSS JOIN payment_methods m
		LEFT JOIN transactions t ON t.cash_session_id = s.id AND t.payment_method_id = m.id
		LEFT JOIN cash_counts k ON k.cash_session_id = s.id AND k.payment_method_id = m.id
		WHERE s.id = ? AND (t.id IS NOT NULL OR k.counted_cents IS NOT NULL OR (m.is_cash AND s.opening_cents > 0)
			OR (s.closed_at IS NULL AND m.active AND EXISTS (SELECT 1 FROM event_payment_methods em
				WHERE em.event_id = s.event_id AND em.payment_method_id = m.id AND (em.for_recharge OR em.for_refund))))
		GROUP BY m.id, s.id, k.counted_cents ORDER BY m.is_cash DESC, m.name`, sessionID).Scan(&lines).Error
	for i := range lines {
		l := &lines[i]
		l.ExpectedCents = l.OpeningCents + l.RechargedCents - l.RefundedCents - l.ReversedCents
	}
	return lines, err
}

// CloseCash fecha a caixa com os valores contados. own limita ao operador e terminal que
// a abriram; a Etickets (own nil) pode fechar qualquer uma, com motivo.
//
// O valor esperado só é conhecido depois de o contado estar gravado. Repetir o mesmo
// fecho devolve o mesmo resultado.
func (m Money) CloseCash(by models.User, own *Actor, id uuid.UUID, counts []CashCount, note string) error {
	note = strings.TrimSpace(note)
	if own == nil && len(note) < 3 {
		return fail(400, "reason_required", "indique o motivo")
	}
	return m.DB.Transaction(func(tx *gorm.DB) error {
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"})
		if own != nil {
			q = q.Where("terminal_id = ? AND operator_id = ?", own.Terminal.ID, own.User.ID)
		}
		var s models.CashSession
		err := q.First(&s, "id = ?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fail(404, "cash_not_found", "caixa não encontrada")
		}
		if err != nil {
			return err
		}
		lines, err := CashLines(tx, id)
		if err != nil {
			return err
		}
		counted := map[uuid.UUID]int64{}
		for _, c := range counts {
			if _, twice := counted[c.PaymentMethodID]; twice {
				return fail(400, "invalid_count", "o mesmo método foi contado duas vezes")
			}
			counted[c.PaymentMethodID] = c.CountedCents
		}
		if s.ClosedAt != nil {
			for _, l := range lines {
				if v, ok := counted[l.PaymentMethodID]; !ok || l.CountedCents == nil || v != *l.CountedCents {
					return fail(409, "cash_already_closed", "esta caixa já foi fechada")
				}
			}
			return nil
		}
		rows := []models.CashCount{}
		for _, l := range lines {
			v, ok := counted[l.PaymentMethodID]
			if !ok {
				return fail(400, "count_missing", "falta contar: %s", l.Name)
			}
			// Num método electrónico pode ter saído mais do que entrou; em dinheiro vivo não.
			if v > maxCash || v < -maxCash || (l.IsCash && v < 0) {
				return fail(400, "invalid_count", "valor contado inválido em %s", l.Name)
			}
			rows = append(rows, models.CashCount{CashSessionID: id, PaymentMethodID: l.PaymentMethodID, ExpectedCents: l.ExpectedCents, CountedCents: v})
		}
		if len(rows) != len(counted) {
			return fail(400, "invalid_count", "foi contado um método que não pertence a esta caixa")
		}
		if len(rows) > 0 {
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&models.CashSession{}).Where("id = ?", id).
			Updates(map[string]any{"closed_at": gorm.Expr("clock_timestamp()"), "closed_by": by.ID, "close_note": note}).Error; err != nil {
			return err
		}
		return Audit(tx, by.ID, "cash.closed", id.String(), map[string]any{"counts": rows, "note": note})
	})
}
