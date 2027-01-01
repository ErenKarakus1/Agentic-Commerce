package models

import (
	"github.com/google/uuid"
	"time"
)

type CreateAgentTokenRequest struct {
	AgentID         uuid.UUID `json:"agent_id"`
	Currency        string    `json:"currency"`
	MaxTotalCents   int64     `json:"max_total_cents"`
	MaxPaymentCents int64     `json:"max_payment_cents"`
	TTLSeconds      int64     `json:"ttl_seconds"`
}

type AgentTokenRecord struct {
	ID              uuid.UUID `json:"id"`
	AgentID         uuid.UUID `json:"agent_id"`
	Currency        string    `json:"currency"`
	IssuedAt        time.Time `json:"issued_at"`
	MaxTotalCents   int64     `json:"max_total_cents"`
	MaxPaymentCents int64     `json:"max_payment_cents"`
	SpentCents      int64     `json:"spent_cents"`
	ExpiresAt       time.Time `json:"expires_at"`
}

type CreateAgentTokenResponse struct {
	Token           string    `json:"token"`
	ID              uuid.UUID `json:"id"`
	AgentID         uuid.UUID `json:"agent_id"`
	Currency        string    `json:"currency"`
	MaxTotalCents   int64     `json:"max_total_cents"`
	MaxPaymentCents int64     `json:"max_payment_cents"`
	ExpiresAt       time.Time `json:"expires_at"`
}

type AgentTokenSummary struct {
	ID              uuid.UUID  `json:"id"`
	AgentID         uuid.UUID  `json:"agent_id"`
	Currency        string     `json:"currency"`
	MaxTotalCents   int64      `json:"max_total_cents"`
	MaxPaymentCents int64      `json:"max_payment_cents"`
	SpentCents      int64      `json:"spent_cents"`
	IssuedAt        time.Time  `json:"issued_at"`
	ExpiresAt       time.Time  `json:"expires_at"`
	RevokedAt       *time.Time `json:"revoked_at,omitempty"`
	Status          string     `json:"status"`
}
