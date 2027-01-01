package validations

import (
	"testing"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/google/uuid"
)

func TestValidateCreateAgentTokenRequest(t *testing.T) {
	valid := models.CreateAgentTokenRequest{AgentID: uuid.New(), Currency: "USD", MaxTotalCents: 10000, MaxPaymentCents: 5000, TTLSeconds: 600}
	tests := []struct {
		name    string
		mutate  func(*models.CreateAgentTokenRequest)
		wantErr bool
	}{
		{"valid", func(*models.CreateAgentTokenRequest) {}, false},
		{"missing agent", func(r *models.CreateAgentTokenRequest) { r.AgentID = uuid.Nil }, true},
		{"short currency", func(r *models.CreateAgentTokenRequest) { r.Currency = "US" }, true},
		{"non-letter currency", func(r *models.CreateAgentTokenRequest) { r.Currency = "U1D" }, true},
		{"negative total", func(r *models.CreateAgentTokenRequest) { r.MaxTotalCents = -1 }, true},
		{"zero total", func(r *models.CreateAgentTokenRequest) { r.MaxTotalCents = 0 }, true},
		{"payment amount above total", func(r *models.CreateAgentTokenRequest) { r.MaxPaymentCents = r.MaxTotalCents + 1 }, true},
		{"zero payment limit", func(r *models.CreateAgentTokenRequest) { r.MaxPaymentCents = 0 }, true},
		{"minimum ttl", func(r *models.CreateAgentTokenRequest) { r.TTLSeconds = MinTokenTTLSeconds }, false},
		{"maximum ttl", func(r *models.CreateAgentTokenRequest) { r.TTLSeconds = MaxTokenTTLSeconds }, false},
		{"ttl below minimum", func(r *models.CreateAgentTokenRequest) { r.TTLSeconds = MinTokenTTLSeconds - 1 }, true},
		{"ttl above maximum", func(r *models.CreateAgentTokenRequest) { r.TTLSeconds = MaxTokenTTLSeconds + 1 }, true},
		{"safe cents boundary", func(r *models.CreateAgentTokenRequest) {
			r.MaxTotalCents = MaxSafeCents
			r.MaxPaymentCents = MaxSafeCents
		}, false},
		{"unsafe cents value", func(r *models.CreateAgentTokenRequest) { r.MaxTotalCents = MaxSafeCents + 1 }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			tt.mutate(&got)
			if err := ValidateCreateAgentTokenRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCreatePaymentRequest(t *testing.T) {
	valid := models.CreatePaymentRequest{OrderID: uuid.New(), AmountCents: 999, Currency: "USD"}
	tests := []struct {
		name    string
		mutate  func(*models.CreatePaymentRequest)
		wantErr bool
	}{
		{"valid", func(*models.CreatePaymentRequest) {}, false},
		{"missing order", func(r *models.CreatePaymentRequest) { r.OrderID = uuid.Nil }, true},
		{"zero amount", func(r *models.CreatePaymentRequest) { r.AmountCents = 0 }, true},
		{"negative amount", func(r *models.CreatePaymentRequest) { r.AmountCents = -1 }, true},
		{"unsafe amount", func(r *models.CreatePaymentRequest) { r.AmountCents = MaxSafeCents + 1 }, true},
		{"short currency", func(r *models.CreatePaymentRequest) { r.Currency = "US" }, true},
		{"non-letter currency", func(r *models.CreatePaymentRequest) { r.Currency = "U$D" }, true},
		{"currency case accepted", func(r *models.CreatePaymentRequest) { r.Currency = "usd" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			tt.mutate(&got)
			if err := ValidateCreatePaymentRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCreateScheduledPaymentRequest(t *testing.T) {
	valid := models.CreateScheduledPaymentRequest{OrderID: uuid.New(), AmountCents: 500, Currency: "USD", ScheduledAt: time.Now().Add(time.Hour)}
	tests := []struct {
		name    string
		at      time.Time
		wantErr bool
	}{
		{"future", time.Now().Add(time.Hour), false},
		{"past", time.Now().Add(-time.Second), true},
		{"now", time.Now(), true},
		{"one year boundary accepted", time.Now().Add(364 * 24 * time.Hour), false},
		{"over one year", time.Now().Add(366 * 24 * time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			got.ScheduledAt = tt.at
			if err := ValidateCreateScheduledPaymentRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
