package validations

import (
	"errors"
	"unicode"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
)

const MaxSafeCents int64 = 9_000_000_000_000_000

func ValidateCreatePaymentRequest(req models.CreatePaymentRequest) error {
	if req.OrderID <= 0 {
		return errors.New("order_id must be positive")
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
