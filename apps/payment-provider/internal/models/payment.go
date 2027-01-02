package models

import (
	"github.com/google/uuid"
	"time"
)

type CreatePaymentRequest struct {
	OrderID     uuid.UUID `json:"order_id"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
}

type Payment struct {
	ID                     uuid.UUID  `json:"id"`
	OrderID                uuid.UUID  `json:"order_id"`
	AgentID                uuid.UUID  `json:"agent_id"`
	AgentTokenID           uuid.UUID  `json:"-"`
	PaymentReference       uuid.UUID  `json:"payment_reference"`
	AmountCents            int64      `json:"amount_cents"`
	Currency               string     `json:"currency"`
	Status                 string     `json:"status"`
	CreatedAt              time.Time  `json:"created_at"`
	ScheduledAt            *time.Time `json:"scheduled_at,omitempty"`
	IdempotencyRequestHash string     `json:"-"`
}

type CreateScheduledPaymentRequest struct {
	OrderID     uuid.UUID `json:"order_id"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	ScheduledAt time.Time `json:"scheduled_at"`
}

type PaymentConfirmationRequest struct {
	PaymentReference uuid.UUID `json:"payment_reference"`
	AmountCents      int64     `json:"amount_cents"`
	Currency         string    `json:"currency"`
}

type OrderPaymentDetails struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status"`
	TotalCents int64     `json:"total_cents"`
	Currency   string    `json:"currency"`
}
