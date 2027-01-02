package paymentclient

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func TestReadProviderError(t *testing.T) {
	response := &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(`{"code":"payment_total_limit","error":"budget exceeded"}`))}
	err := readProviderError(response)
	providerError, ok := err.(*ProviderError)
	if !ok || providerError.Code != "payment_total_limit" || providerError.Message != "budget exceeded" || providerError.StatusCode != http.StatusForbidden {
		t.Fatalf("provider error = %#v", err)
	}

	fallback := readProviderError(&http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader("not json"))}).(*ProviderError)
	if !strings.Contains(fallback.Message, "HTTP 502") {
		t.Fatalf("fallback = %#v", fallback)
	}
}

func TestCreatePaymentSendsBearerAndOrderDetails(t *testing.T) {
	orderID := uuid.New()
	var auth string
	var gotIdempotencyKey string
	var gotAmount int64
	var gotCurrency string
	var gotOrderID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		gotIdempotencyKey = r.Header.Get("Idempotency-Key")
		var request struct {
			OrderID     string `json:"order_id"`
			AmountCents int64  `json:"amount_cents"`
			Currency    string `json:"currency"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode payment request: %v", err)
		}
		gotOrderID, gotAmount = request.OrderID, request.AmountCents
		gotCurrency = request.Currency
		_, _ = w.Write([]byte(`{"id":"` + uuid.NewString() + `","status":"succeeded"}`))
	}))
	defer server.Close()
	order := models.Order{ID: orderID, TotalCents: 750, Currency: "USD"}
	idempotencyKey := uuid.New()
	payment, err := New(server.URL, "").CreatePayment(context.Background(), "one-time-secret", order, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer one-time-secret" || gotOrderID != orderID.String() || gotAmount != 750 || gotCurrency != "USD" || gotIdempotencyKey != idempotencyKey.String() {
		t.Fatalf("request auth/order/amount/currency/idempotency = %q %q %d %q %q", auth, gotOrderID, gotAmount, gotCurrency, gotIdempotencyKey)
	}
	if payment.Status != "succeeded" {
		t.Fatalf("payment = %#v", payment)
	}
}

func TestCancelScheduledPaymentMapsConflictAndNotFound(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		want   error
	}{
		{"processing conflict", http.StatusConflict, ErrScheduledPaymentNotCancellable},
		{"missing payment", http.StatusNotFound, ErrPaymentNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("method = %s", r.Method)
				}
				w.WriteHeader(tt.status)
			}))
			defer server.Close()
			_, err := New(server.URL, "internal-key").CancelScheduledPayment(context.Background(), uuid.New(), uuid.New())
			if err != tt.want {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestListScheduledPaymentsRequiresInternalKey(t *testing.T) {
	_, err := New("http://unused", " ").ListScheduledPayments(context.Background(), uuid.New())
	if err != ErrStatusLookupNotConfigured {
		t.Fatalf("error = %v, want %v", err, ErrStatusLookupNotConfigured)
	}
}

func TestCreateScheduledPaymentSerializesSchedule(t *testing.T) {
	wantAt := time.Date(2030, time.January, 2, 3, 4, 5, 0, time.UTC)
	var gotAt time.Time
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ScheduledAt time.Time `json:"scheduled_at"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode schedule request: %v", err)
		}
		gotAt = request.ScheduledAt
		_, _ = w.Write([]byte(`{"id":"` + uuid.NewString() + `","status":"scheduled"}`))
	}))
	defer server.Close()
	_, err := New(server.URL, "").CreateScheduledPayment(context.Background(), "token", models.Order{ID: uuid.New(), TotalCents: 250, Currency: "USD"}, wantAt)
	if err != nil {
		t.Fatal(err)
	}
	if !gotAt.Equal(wantAt) {
		t.Fatalf("scheduled_at = %s, want %s", gotAt, wantAt)
	}
}
