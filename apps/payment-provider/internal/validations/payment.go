package validations

import (
	"errors"
	"time"
	"unicode"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/google/uuid"
)

const MaxSafeCents int64 = 9_000_000_000_000_000

func ValidateCreatePaymentRequest(req models.CreatePaymentRequest) error {
	if req.OrderID == uuid.Nil {
		return errors.New("order_id is required")
	}
	if req.AmountCents <= 0 || req.AmountCents > MaxSafeCents {
		return errors.New("amount_cents is outside the supported range")
	}
	if len(req.Currency) != 3 {
		return errors.New("currency must be a 3-letter code")
	}
	for _, char := range req.Currency {
		if char > unicode.MaxASCII || !unicode.IsLetter(char) {
			return errors.New("currency must be a 3-letter code")
		}
	}
	return nil
}

func ValidateCreateScheduledPaymentRequest(req models.CreateScheduledPaymentRequest) error {
	if err := ValidateCreatePaymentRequest(models.CreatePaymentRequest{
		OrderID: req.OrderID, AmountCents: req.AmountCents, Currency: req.Currency,
	}); err != nil {
		return err
	}
	now := time.Now()
	if !req.ScheduledAt.After(now) {
		return errors.New("scheduled_at must be in the future")
	}
	if req.ScheduledAt.After(now.Add(365 * 24 * time.Hour)) {
		return errors.New("scheduled_at cannot be more than one year away")
	}
	return nil
}
