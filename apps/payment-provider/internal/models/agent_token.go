package models

import "time"

type CreateAgentTokenRequest struct {
	AgentID         string `json:"agent_id"`
	MaxTotalCents   int64  `json:"max_total_cents"`
	MaxPaymentCents int64  `json:"max_payment_cents"`
	TTLSeconds      int64  `json:"ttl_seconds"`
}

type AgentTokenRecord struct {
	AgentID         string    `json:"agent_id"`
	MaxTotalCents   int64     `json:"max_total_cents"`
	MaxPaymentCents int64     `json:"max_payment_cents"`
	SpentCents      int64     `json:"spent_cents"`
	ExpiresAt       time.Time `json:"expires_at"`
}

type CreateAgentTokenResponse struct {
	Token           string    `json:"token"`
	AgentID         string    `json:"agent_id"`
	MaxTotalCents   int64     `json:"max_total_cents"`
	MaxPaymentCents int64     `json:"max_payment_cents"`
	ExpiresAt       time.Time `json:"expires_at"`
}
