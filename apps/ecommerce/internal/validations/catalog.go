package validations

import (
	"errors"
	"strings"
	"unicode"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
)

func ValidateCreateShopRequest(req models.CreateShopRequest) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("shop name is required")
	}
	if len([]rune(name)) > 120 {
		return errors.New("shop name must be at most 120 characters")
	}
	if len([]rune(req.Description)) > 2000 {
		return errors.New("shop description must be at most 2000 characters")
	}
	return nil
}

func ValidateCreateProductRequest(req models.CreateProductRequest) error {
	if req.ShopID <= 0 {
		return errors.New("shop_id must be a positive integer")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("product name is required")
	}
	if len([]rune(name)) > 160 {
		return errors.New("product name must be at most 160 characters")
	}
	if len([]rune(req.Description)) > 4000 {
		return errors.New("product description must be at most 4000 characters")
	}
	if req.PriceCents <= 0 {
		return errors.New("price_cents must be positive")
	}
	if len(req.Currency) != 3 || !isASCIIAlpha(req.Currency) {
		return errors.New("currency must be a 3-letter code")
	}
	if req.Stock < 0 {
		return errors.New("stock cannot be negative")
	}
	return nil
}

func isASCIIAlpha(value string) bool {
	for _, r := range value {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}
