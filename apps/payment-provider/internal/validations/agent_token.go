package validations

import (
	"errors"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
)

const (
	MinTokenTTLSeconds int64 = 60
	MaxTokenTTLSeconds int64 = 3600
)

func ValidateCreateAgentTokenRequest(req models.CreateAgentTokenRequest) error {
	if strings.TrimSpace(req.AgentID) == "" || len([]rune(req.AgentID)) > 128 {
		return errors.New("agent_id is required and must be at most 128 characters")
	}
	if req.MaxTotalCents <= 0 || req.MaxTotalCents > MaxSafeCents {
		return errors.New("max_total_cents is outside the supported range")
	}
	if req.MaxPaymentCents <= 0 || req.MaxPaymentCents > req.MaxTotalCents || req.MaxPaymentCents > MaxSafeCents {
		return errors.New("max_payment_cents must be positive, within range, and no greater than max_total_cents")
	}
	if req.TTLSeconds < MinTokenTTLSeconds || req.TTLSeconds > MaxTokenTTLSeconds {
		return errors.New("ttl_seconds must be between 60 and 3600")
	}
	return nil
}
