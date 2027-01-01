package models

import "time"

type CreatePaymentRequest struct {
	OrderID     int64  `json:"order_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

type Payment struct {
	ID               int64      `json:"id"`
	OrderID          int64      `json:"order_id"`
	AgentID          string     `json:"agent_id"`
	PaymentReference string     `json:"payment_reference"`
	AmountCents      int64      `json:"amount_cents"`
	Currency         string     `json:"currency"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	ScheduledAt      *time.Time `json:"scheduled_at,omitempty"`
}

type CreateScheduledPaymentRequest struct {
	OrderID     int64     `json:"order_id"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	ScheduledAt time.Time `json:"scheduled_at"`
}

type PaymentConfirmationRequest struct {
	PaymentReference string `json:"payment_reference"`
	AmountCents      int64  `json:"amount_cents"`
	Currency         string `json:"currency"`
}

type OrderPaymentDetails struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
	Currency   string `json:"currency"`
}
