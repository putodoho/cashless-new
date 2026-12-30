package handlers

import (
	"time"

	"cashless-system/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// seesMoney diz quem vê recargas, devoluções, carteiras e dinheiro por método.
// Normalmente esse dinheiro está com a Etickets e o organizador só vê as vendas; em
// gestão própria está com ele.
func seesMoney(c *gin.Context, e models.Event) bool { return !isOrganizer(c) || e.SelfManaged }

// onlySales limita uma lista de transacções às compras e aos seus cancelamentos.
const onlySales = `(transactions.type = 'purchase' OR (transactions.type = 'reversal' AND EXISTS
	(SELECT 1 FROM transactions o WHERE o.id = transactions.reverses_id AND o.type = 'purchase')))`

// between aplica ?from= e ?to= (RFC 3339; "to" é exclusivo).
func between(c *gin.Context, q *gorm.DB, column string) (*gorm.DB, error) {
	for _, p := range []struct{ name, op string }{{"from", ">="}, {"to", "<"}} {
		if s := c.Query(p.name); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return nil, bad(400, "invalid_date", p.name+" deve estar em formato RFC 3339")
			}
			q = q.Where(column+" "+p.op+" ?", t)
		}
	}
	return q, nil
}

type salesTotals struct {
	Count       int64 `json:"count"`
	Items       int64 `json:"items"`
	AmountCents int64 `json:"amount_cents"`
}

type hourRow struct {
	Hour        time.Time `json:"hour"`
	Count       int64     `json:"count"`
	AmountCents int64     `json:"amount_cents"`
}

// Uma linha por preço: se o preço mudou a meio do evento, vêem-se os dois.
type barProductRow struct {
	BarID          uuid.UUID `json:"bar_id"`
	BarName        string    `json:"bar_name"`
	ProductID      uuid.UUID `json:"product_id"`
	ProductName    string    `json:"product_name"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	Quantity       int64     `json:"quantity"`
	TotalCents     int64     `json:"total_cents"`
}

type choice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// SalesReport detalha as vendas de um evento, sempre sem as canceladas.
// Filtros: bar_id, seller_id, from, to.
func (h *Handler) SalesReport(c *gin.Context) {
	id, ok := paramID(c, "id")
	if !ok {
		return
	}
	err := own(c, h.DB, "organizer_id").First(&models.Event{}, "id = ?", id).Error
	if err != nil {
		respondError(c, err)
		return
	}
	valid := func(tx *gorm.DB) *gorm.DB {
		return tx.Table("transactions t").Where(`t.event_id = ? AND t.type = 'purchase'
			AND NOT EXISTS (SELECT 1 FROM transactions r WHERE r.reverses_id = t.id)`, id)
	}
	const seller = "COALESCE(NULLIF(u.name, ''), u.username)"
	var totals salesTotals
	hours, products, bars, sellers := []hourRow{}, []barProductRow{}, []groupRow{}, []groupRow{}
	barChoices, sellerChoices := []choice{}, []choice{}

	// Uma só fotografia dos dados, para as tabelas baterem certo entre si.
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY").Error; err != nil {
			return err
		}
		q, err := filter(c, valid(tx), "bar_id", "t.bar_id")
		if err == nil {
			q, err = filter(c, q, "seller_id", "t.operator_id")
		}
		if err == nil {
			q, err = between(c, q, "t.created_at")
		}
		if err != nil {
			return err
		}
		q = q.Session(&gorm.Session{})
		if err := q.Select("COUNT(*) AS count, COALESCE(SUM(t.amount_cents), 0) AS amount_cents").Scan(&totals).Error; err != nil {
			return err
		}
		if err := q.Select("date_trunc('hour', t.created_at) AS hour, COUNT(*) AS count, SUM(t.amount_cents) AS amount_cents").
			Group("hour").Order("hour").Scan(&hours).Error; err != nil {
			return err
		}
		if err := q.Joins("JOIN bars b ON b.id = t.bar_id").Joins("JOIN transaction_items i ON i.transaction_id = t.id").
			Joins("JOIN products p ON p.id = i.product_id").
			Select(`b.id AS bar_id, b.name AS bar_name, p.id AS product_id, p.name AS product_name, i.unit_price_cents,
				SUM(i.quantity) AS quantity, SUM(i.total_cents) AS total_cents`).
			Group("b.id, p.id, i.unit_price_cents").Order("b.name, b.id, total_cents DESC, p.name").Scan(&products).Error; err != nil {
			return err
		}
		for _, p := range products {
			totals.Items += p.Quantity
		}
		if err := q.Joins("JOIN bars b ON b.id = t.bar_id").Select("b.id, b.name, COUNT(*) AS count, SUM(t.amount_cents) AS amount_cents").
			Group("b.id").Order("amount_cents DESC").Scan(&bars).Error; err != nil {
			return err
		}
		if err := q.Joins("JOIN users u ON u.id = t.operator_id").Select("u.id, " + seller + " AS name, COUNT(*) AS count, SUM(t.amount_cents) AS amount_cents").
			Group("u.id").Order("amount_cents DESC").Scan(&sellers).Error; err != nil {
			return err
		}
		// Opções dos filtros: quem vendeu neste evento, sem depender do filtro escolhido.
		if err := valid(tx).Joins("JOIN bars b ON b.id = t.bar_id").Select("DISTINCT b.id, b.name").Order("b.name").Scan(&barChoices).Error; err != nil {
			return err
		}
		return valid(tx).Joins("JOIN users u ON u.id = t.operator_id").Select("DISTINCT u.id, " + seller + " AS name").Order("name").Scan(&sellerChoices).Error
	})
	send(c, 200, gin.H{"totals": totals, "by_hour": hours, "by_bar_product": products, "by_bar": bars, "by_seller": sellers,
		"bars": barChoices, "sellers": sellerChoices}, err)
}
