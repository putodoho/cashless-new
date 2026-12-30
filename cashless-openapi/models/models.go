package models

import (
	"time"

	"github.com/google/uuid"
)

const (
	RoleAdmin     = "admin"
	RoleSuper     = "supervisor"
	RoleRecharge  = "recharge_operator"
	RoleSeller    = "seller"
	RoleOrganizer = "organizer"        // gere os dados do seu organizador
	RoleViewer    = "organizer_viewer" // só consulta

	EventDraft     = "draft"
	EventSubmitted = "submitted"
	EventActive    = "active"
	EventClosed    = "closed"

	TerminalSales    = "sales"
	TerminalRecharge = "recharge"

	TxRecharge = "recharge"
	TxPurchase = "purchase"
	TxRefund   = "refund"
	TxReversal = "reversal"
)

type Organizer struct {
	ID        uuid.UUID `json:"id" gorm:"default:gen_random_uuid()"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	// Livre passe e condições com que nascem os eventos abertos por ele.
	FreePass          bool   `json:"free_pass"`
	CommissionBP      int64  `json:"commission_bp" gorm:"column:commission_bp"`
	RefundWindowHours int    `json:"refund_window_hours" gorm:"default:12"`
	FeeDuringType     string `json:"fee_during_type" gorm:"default:percent"`
	FeeDuringValue    int64  `json:"fee_during_value"`
	FeeAfterType      string `json:"fee_after_type" gorm:"default:percent"`
	FeeAfterValue     int64  `json:"fee_after_value"`
	// Gestão própria: recargas, devoluções e caixas são dele, enquanto a anuidade durar.
	SelfManaged    bool                     `json:"self_managed"`
	PlanUntil      *time.Time               `json:"plan_until"`
	PaymentMethods []OrganizerPaymentMethod `json:"payment_methods"`
}

type OrganizerPaymentMethod struct {
	OrganizerID     uuid.UUID `json:"-"`
	PaymentMethodID uuid.UUID `json:"payment_method_id" binding:"required"`
	ForRecharge     bool      `json:"for_recharge"`
	ForRefund       bool      `json:"for_refund"`
}

type User struct {
	ID             uuid.UUID  `json:"id" gorm:"default:gen_random_uuid()"`
	OrganizerID    *uuid.UUID `json:"organizer_id"`
	Username       string     `json:"username"`
	Name           string     `json:"name"`
	PasswordHash   string     `json:"-"`
	Role           string     `json:"role"`
	Active         bool       `json:"active"`
	TokenVersion   int        `json:"-"`
	PinHash        *string    `json:"-"`
	PinAttempts    int        `json:"-"`
	PinLockedUntil *time.Time `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Event struct {
	ID                    uuid.UUID  `json:"id" gorm:"default:gen_random_uuid()"`
	OrganizerID           uuid.UUID  `json:"organizer_id"`
	Name                  string     `json:"name"`
	StartsAt              time.Time  `json:"starts_at"`
	EndsAt                time.Time  `json:"ends_at"`
	Status                string     `json:"status"`
	ClosedAt              *time.Time `json:"closed_at"`
	MaxRechargeCents      int64      `json:"max_recharge_cents"`
	RefundWindowHours     int        `json:"refund_window_hours"`
	FeeDuringType         string     `json:"fee_during_type"`
	FeeDuringValue        int64      `json:"fee_during_value"`
	FeeAfterType          string     `json:"fee_after_type"`
	FeeAfterValue         int64      `json:"fee_after_value"`
	PinThresholdCents     int64      `json:"pin_threshold_cents"`
	NoPinDailyLimitCents  int64      `json:"no_pin_daily_limit_cents"`
	CancelApprovalCents   int64      `json:"cancel_approval_cents"`
	CancelApprovalMinutes int        `json:"cancel_approval_minutes"`
	CommissionBP          int64      `json:"commission_bp" gorm:"column:commission_bp"`
	ReviewNote            string     `json:"review_note"`
	SelfManaged           bool       `json:"self_managed"` // plano com que o evento abriu
	CreatedAt             time.Time  `json:"created_at"`
}

// RefundDeadline devolve o fim do prazo de devolução, ou nil se o evento não fechou.
func (e Event) RefundDeadline() *time.Time {
	if e.ClosedAt == nil {
		return nil
	}
	t := e.ClosedAt.Add(time.Duration(e.RefundWindowHours) * time.Hour)
	return &t
}

type Product struct {
	ID          uuid.UUID `json:"id" gorm:"default:gen_random_uuid()"`
	OrganizerID uuid.UUID `json:"organizer_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	ImageURL    string    `json:"image_url"`
	PriceCents  int64     `json:"price_cents"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}

type Bar struct {
	ID          uuid.UUID  `json:"id" gorm:"default:gen_random_uuid()"`
	OrganizerID uuid.UUID  `json:"organizer_id"`
	EventID     *uuid.UUID `json:"event_id"`
	Name        string     `json:"name"`
	Active      bool       `json:"active"`
	// Pedido do organizador; quem cria e activa terminais é a Etickets.
	TerminalsWanted int       `json:"terminals_wanted"`
	CreatedAt       time.Time `json:"created_at"`
}

// BarMenuItem é um produto com o preço efectivo num bar.
type BarMenuItem struct {
	ProductID    uuid.UUID `json:"product_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Category     string    `json:"category"`
	ImageURL     string    `json:"image_url"`
	CatalogCents int64     `json:"catalog_price_cents"`
	BarCents     *int64    `json:"bar_price_cents"`
	PriceCents   int64     `json:"price_cents"`
	Active       bool      `json:"active"`
}

type Terminal struct {
	ID                  uuid.UUID  `json:"id" gorm:"default:gen_random_uuid()"`
	Code                string     `json:"code"`
	Type                string     `json:"type"`
	OrganizerID         *uuid.UUID `json:"organizer_id"`
	BarID               *uuid.UUID `json:"bar_id"`
	EventID             *uuid.UUID `json:"event_id"`
	Active              bool       `json:"active"`
	KeyHash             *string    `json:"-"`
	ActivationHash      *string    `json:"-"`
	ActivationExpiresAt *time.Time `json:"-"`
	LastSeenAt          *time.Time `json:"last_seen_at"`
	CreatedAt           time.Time  `json:"created_at"`
}

type Card struct {
	ID             uuid.UUID  `json:"id" gorm:"default:gen_random_uuid()"`
	CardNumber     string     `json:"card_number"`
	QRCode         string     `json:"-" gorm:"column:qr_code"`
	NFCUID         *string    `json:"-" gorm:"column:nfc_uid"`
	Technology     string     `json:"technology"`
	Status         string     `json:"status"`
	PinHash        *string    `json:"-"`
	PinAttempts    int        `json:"-"`
	PinLockedUntil *time.Time `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Wallet struct {
	ID           uuid.UUID `json:"id" gorm:"default:gen_random_uuid()"`
	CardID       uuid.UUID `json:"card_id"`
	EventID      uuid.UUID `json:"event_id"`
	BalanceCents int64     `json:"balance_cents"`
	CreatedAt    time.Time `json:"created_at"`
}

type PaymentMethod struct {
	ID                uuid.UUID `json:"id" gorm:"default:gen_random_uuid()"`
	Name              string    `json:"name"`
	RequiresReference bool      `json:"requires_reference"`
	Active            bool      `json:"active"`
	// O único método que é dinheiro vivo; definido na base de dados.
	IsCash bool `json:"is_cash" gorm:"->"`
}

type EventPaymentMethod struct {
	EventID         uuid.UUID `json:"-"`
	PaymentMethodID uuid.UUID `json:"payment_method_id"`
	ForRecharge     bool      `json:"for_recharge"`
	ForRefund       bool      `json:"for_refund"`
}

type Transaction struct {
	ID                uuid.UUID         `json:"id" gorm:"default:gen_random_uuid()"`
	Type              string            `json:"type"`
	WalletID          uuid.UUID         `json:"wallet_id"`
	EventID           uuid.UUID         `json:"event_id"`
	BarID             *uuid.UUID        `json:"bar_id"`
	TerminalID        uuid.UUID         `json:"terminal_id"`
	OperatorID        uuid.UUID         `json:"operator_id"`
	ApprovedBy        *uuid.UUID        `json:"approved_by"`
	AmountCents       int64             `json:"amount_cents"`
	DeltaCents        int64             `json:"delta_cents"`
	BalanceAfterCents int64             `json:"balance_after_cents"`
	FeeCents          int64             `json:"fee_cents"`
	PaymentMethodID   *uuid.UUID        `json:"payment_method_id"`
	Reference         string            `json:"reference"`
	IdentifiedBy      string            `json:"identified_by"`
	PinVerified       bool              `json:"pin_verified"`
	Reason            string            `json:"reason"`
	ReversesID        *uuid.UUID        `json:"reverses_id"`
	CashSessionID     *uuid.UUID        `json:"cash_session_id"`
	IdempotencyKey    uuid.UUID         `json:"idempotency_key"`
	RequestHash       string            `json:"-"`
	CreatedAt         time.Time         `json:"created_at" gorm:"default:clock_timestamp()"`
	Items             []TransactionItem `json:"items,omitempty"`
	// Só leitura: preenchidos nas listagens.
	OperatorName string     `json:"operator_name,omitempty" gorm:"->;-:migration"`
	TerminalCode string     `json:"terminal_code,omitempty" gorm:"->;-:migration"`
	BarName      string     `json:"bar_name,omitempty" gorm:"->;-:migration"`
	MethodName   string     `json:"method_name,omitempty" gorm:"->;-:migration"`
	CardLast4    string     `json:"card_last4,omitempty" gorm:"->;-:migration"`
	ReversedByID *uuid.UUID `json:"reversed_by_id" gorm:"->;-:migration"`
}

// CashSession é o turno de um operador de recargas: abre com troco e fecha com o dinheiro contado.
type CashSession struct {
	ID             uuid.UUID  `json:"id" gorm:"default:gen_random_uuid()"`
	TerminalID     uuid.UUID  `json:"terminal_id"`
	OperatorID     uuid.UUID  `json:"operator_id"`
	EventID        uuid.UUID  `json:"event_id"`
	OpeningCents   int64      `json:"opening_cents"`
	IdempotencyKey uuid.UUID  `json:"-"`
	OpenedAt       time.Time  `json:"opened_at" gorm:"default:now()"`
	ClosedAt       *time.Time `json:"closed_at"`
	ClosedBy       *uuid.UUID `json:"closed_by"`
	CloseNote      string     `json:"close_note"`
	ReviewNote     string     `json:"review_note"`
	ReviewedBy     *uuid.UUID `json:"reviewed_by"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
}

type CashCount struct {
	CashSessionID   uuid.UUID `json:"-"`
	PaymentMethodID uuid.UUID `json:"payment_method_id"`
	ExpectedCents   int64     `json:"expected_cents"`
	CountedCents    int64     `json:"counted_cents"`
}

type TransactionItem struct {
	ID             uuid.UUID `json:"-" gorm:"default:gen_random_uuid()"`
	TransactionID  uuid.UUID `json:"-"`
	ProductID      uuid.UUID `json:"product_id"`
	ProductName    string    `json:"product_name"`
	Quantity       int       `json:"quantity"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	TotalCents     int64     `json:"total_cents"`
}

type AuditLog struct {
	ID        int64      `json:"id"`
	UserID    *uuid.UUID `json:"user_id"`
	Action    string     `json:"action"`
	EntityID  string     `json:"entity_id"`
	Details   string     `json:"details" gorm:"type:jsonb"`
	CreatedAt time.Time  `json:"created_at"`
}
