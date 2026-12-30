package handlers

import (
	"fmt"
	"time"

	"cashless-system/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (h *Handler) ListTransactions(c *gin.Context) {
	q := h.DB.Model(&models.Transaction{}).Joins("JOIN events e ON e.id = transactions.event_id")
	q, err := scope(c, q, "e.organizer_id")
	for _, p := range []string{"event_id", "bar_id", "terminal_id", "operator_id", "wallet_id", "cash_session_id"} {
		if err == nil {
			q, err = filter(c, q, p, "transactions."+p)
		}
	}
	if err != nil {
		respondError(c, err)
		return
	}
	if t := c.Query("type"); t != "" {
		q = q.Where("transactions.type = ?", t)
	}
	if q, err = between(c, q, "transactions.created_at"); err != nil {
		respondError(c, err)
		return
	}
	if isOrganizer(c) { // o mesmo que seesMoney, evento a evento
		q = q.Where("(e.self_managed OR " + onlySales + ")")
	}
	q = q.Session(&gorm.Session{})
	limit, offset := page(c)
	var total int64
	rows := []models.Transaction{}
	err = q.Count(&total).Error
	if err == nil {
		err = q.Select(txColumns).Preload("Items").Order("transactions.created_at DESC, transactions.id").
			Limit(limit).Offset(offset).Find(&rows).Error
	}
	send(c, 200, gin.H{"transactions": rows, "total": total}, err)
}

type groupRow struct {
	ID          *uuid.UUID `json:"id"`
	Name        string     `json:"name"`
	Count       int64      `json:"count"`
	AmountCents int64      `json:"amount_cents"`
}

type methodRow struct {
	ID              *uuid.UUID `json:"id"`
	Name            string     `json:"name"`
	RechargedCents  int64      `json:"recharged_cents"`
	PaidOutCents    int64      `json:"paid_out_cents"`
	NetExpectedCent int64      `json:"net_cents"`
}

type summary struct {
	RechargesCents       int64      `json:"recharges_cents"`
	SalesCents           int64      `json:"sales_cents"`
	RefundPaidCents      int64      `json:"refund_paid_cents"`
	RefundFeesCents      int64      `json:"refund_fees_cents"`
	ReversedSales        int64      `json:"reversed_sales_cents"`
	ReversedRecharge     int64      `json:"reversed_recharges_cents"`
	WalletsCents         int64      `json:"wallets_cents"`
	ExpiredCents         int64      `json:"expired_cents"`
	DifferenceCents      int64      `json:"difference_cents"`
	WalletsWithDiffCount int64      `json:"wallets_with_difference"`
	CommissionCents      int64      `json:"commission_cents"`
	OrganizerCents       int64      `json:"organizer_cents"`
	EticketsCents        int64      `json:"etickets_cents"`
	RefundDeadline       *time.Time `json:"refund_deadline"`
}

// EventReport resume o evento. Vendas e recargas são líquidas de cancelamentos.
func (h *Handler) EventReport(c *gin.Context) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	var e models.Event
	q, err := scope(c, h.DB, "organizer_id")
	if err == nil {
		err = q.First(&e, "id = ?", id).Error
	}
	if err != nil {
		respondError(c, err)
		return
	}

	const valid = `FROM transactions t %s WHERE t.event_id = ? AND t.type = 'purchase'
		AND NOT EXISTS (SELECT 1 FROM transactions r WHERE r.reverses_id = t.id)`
	var s summary
	bars, sellers, products, terminals, methods := []groupRow{}, []groupRow{}, []groupRow{}, []groupRow{}, []methodRow{}

	// Uma só fotografia dos dados, para os totais baterem certo entre si.
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY").Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT
				COALESCE(SUM(t.delta_cents) FILTER (WHERE t.type = 'recharge' OR o.type = 'recharge'), 0) AS recharges_cents,
				COALESCE(-SUM(t.delta_cents) FILTER (WHERE t.type = 'purchase' OR o.type = 'purchase'), 0) AS sales_cents,
				COALESCE(SUM(t.amount_cents - t.fee_cents) FILTER (WHERE t.type = 'refund'), 0) AS refund_paid_cents,
				COALESCE(SUM(t.fee_cents), 0) AS refund_fees_cents,
				COALESCE(SUM(t.amount_cents) FILTER (WHERE o.type = 'purchase'), 0) AS reversed_sales,
				COALESCE(SUM(t.amount_cents) FILTER (WHERE o.type = 'recharge'), 0) AS reversed_recharge
			FROM transactions t LEFT JOIN transactions o ON o.id = t.reverses_id
			WHERE t.event_id = ?`, id).Scan(&s).Error; err != nil {
			return err
		}
		if err := tx.Raw("SELECT COALESCE(SUM(balance_cents), 0) FROM wallets WHERE event_id = ?", id).Scan(&s.WalletsCents).Error; err != nil {
			return err
		}
		// Cada carteira tem de ser igual à soma dos seus movimentos.
		if err := tx.Raw(`SELECT COUNT(*) FROM wallets w WHERE w.event_id = ? AND w.balance_cents <>
			(SELECT COALESCE(SUM(delta_cents), 0) FROM transactions t WHERE t.wallet_id = w.id)`, id).Scan(&s.WalletsWithDiffCount).Error; err != nil {
			return err
		}
		groups := []struct {
			out  *[]groupRow
			sql  string
			join string
		}{
			{&bars, "SELECT b.id, b.name, COUNT(*) AS count, SUM(t.amount_cents) AS amount_cents ", "JOIN bars b ON b.id = t.bar_id"},
			{&sellers, "SELECT b.id, b.username AS name, COUNT(*) AS count, SUM(t.amount_cents) AS amount_cents ", "JOIN users b ON b.id = t.operator_id"},
			{&terminals, "SELECT b.id, b.code AS name, COUNT(*) AS count, SUM(t.amount_cents) AS amount_cents ", "JOIN terminals b ON b.id = t.terminal_id"},
			{&products, "SELECT b.id, b.name, SUM(i.quantity) AS count, SUM(i.total_cents) AS amount_cents ", "JOIN transaction_items i ON i.transaction_id = t.id JOIN products b ON b.id = i.product_id"},
		}
		for _, g := range groups {
			name := "b.name"
			switch g.out {
			case &sellers:
				name = "b.username"
			case &terminals:
				name = "b.code"
			}
			sql := g.sql + fmt.Sprintf(valid, g.join) + " GROUP BY b.id, " + name + " ORDER BY amount_cents DESC"
			if err := tx.Raw(sql, id).Scan(g.out).Error; err != nil {
				return err
			}
		}
		return tx.Raw(`SELECT m.id, m.name,
				COALESCE(SUM(t.delta_cents) FILTER (WHERE t.type <> 'refund'), 0) AS recharged_cents,
				COALESCE(SUM(t.amount_cents - t.fee_cents) FILTER (WHERE t.type = 'refund'), 0) AS paid_out_cents
			FROM transactions t JOIN payment_methods m ON m.id = t.payment_method_id
			WHERE t.event_id = ? GROUP BY m.id, m.name ORDER BY m.name`, id).Scan(&methods).Error
	})
	if err != nil {
		respondError(c, err)
		return
	}
	for i := range methods {
		methods[i].NetExpectedCent = methods[i].RechargedCents - methods[i].PaidOutCents
	}
	// Tudo o que entrou tem de estar em vendas, devoluções, taxas ou carteiras.
	s.DifferenceCents = s.RechargesCents - s.SalesCents - s.RefundPaidCents - s.RefundFeesCents - s.WalletsCents
	// Comissão sobre as vendas líquidas de cancelamentos, arredondada ao centavo.
	s.CommissionCents = (s.SalesCents*e.CommissionBP + 5000) / 10000
	s.OrganizerCents = s.SalesCents - s.CommissionCents
	s.RefundDeadline = e.RefundDeadline()
	if s.RefundDeadline != nil && time.Now().After(*s.RefundDeadline) {
		s.ExpiredCents = s.WalletsCents
	}
	// As taxas de devolução e, passado o prazo, o saldo que ninguém levantou ficam com quem
	// fez as recargas.
	s.EticketsCents = s.CommissionCents
	if e.SelfManaged {
		s.OrganizerCents += s.RefundFeesCents + s.ExpiredCents
	} else {
		s.EticketsCents += s.RefundFeesCents + s.ExpiredCents
	}
	var org models.Organizer
	if err := h.DB.First(&org, "id = ?", e.OrganizerID).Error; err != nil {
		respondError(c, err)
		return
	}
	if !seesMoney(c, e) {
		c.JSON(200, gin.H{"event": e, "organizer_name": org.Name, "summary": gin.H{"sales_cents": s.SalesCents, "reversed_sales_cents": s.ReversedSales,
			"commission_cents": s.CommissionCents, "organizer_cents": s.OrganizerCents},
			"by_bar": bars, "by_seller": sellers, "by_terminal": terminals, "by_product": products})
		return
	}
	c.JSON(200, gin.H{"event": e, "organizer_name": org.Name, "summary": s, "by_bar": bars, "by_seller": sellers,
		"by_terminal": terminals, "by_product": products, "by_payment_method": methods})
}
