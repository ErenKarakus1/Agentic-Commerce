package validations

import (
	"errors"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/google/uuid"
	"unicode"
)

const (
	MinTokenTTLSeconds int64 = 60
	MaxTokenTTLSeconds int64 = 3600
)

func ValidateCreateAgentTokenRequest(req models.CreateAgentTokenRequest) error {
	if req.AgentID == uuid.Nil {
		return errors.New("agent_id must be a UUID")
	}
	if len(req.Currency) != 3 {
		return errors.New("currency must be a 3-letter code")
	}
	for _, char := range req.Currency {
		if char > unicode.MaxASCII || !unicode.IsLetter(char) {
			return errors.New("currency must be a 3-letter code")
		}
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
