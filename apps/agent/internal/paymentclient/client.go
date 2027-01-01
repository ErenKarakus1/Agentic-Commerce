package paymentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) CreatePayment(ctx context.Context, token string, order models.Order) (models.Payment, error) {
	body := struct {
		OrderID     uuid.UUID `json:"order_id"`
		AmountCents int64     `json:"amount_cents"`
		Currency    string    `json:"currency"`
	}{OrderID: order.ID, AmountCents: order.TotalCents, Currency: order.Currency}
	encoded, err := json.Marshal(body)
	if err != nil {
		return models.Payment{}, fmt.Errorf("encode payment request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/payments", bytes.NewReader(encoded))
	if err != nil {
		return models.Payment{}, fmt.Errorf("create payment request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return models.Payment{}, fmt.Errorf("call Payment Provider: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return models.Payment{}, fmt.Errorf("Payment Provider returned HTTP %d", response.StatusCode)
	}
	var payment models.Payment
	if err := json.NewDecoder(response.Body).Decode(&payment); err != nil {
		return models.Payment{}, fmt.Errorf("decode payment response: %w", err)
	}
	return payment, nil
}

func (c *Client) CreateScheduledPayment(ctx context.Context, token string, order models.Order, scheduledAt time.Time) (models.Payment, error) {
	body := struct {
		OrderID     uuid.UUID `json:"order_id"`
		AmountCents int64     `json:"amount_cents"`
		Currency    string    `json:"currency"`
		ScheduledAt time.Time `json:"scheduled_at"`
	}{OrderID: order.ID, AmountCents: order.TotalCents, Currency: order.Currency, ScheduledAt: scheduledAt}
	encoded, err := json.Marshal(body)
	if err != nil {
		return models.Payment{}, fmt.Errorf("encode scheduled payment request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/scheduled-payments", bytes.NewReader(encoded))
	if err != nil {
		return models.Payment{}, fmt.Errorf("create scheduled payment request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return models.Payment{}, fmt.Errorf("call Payment Provider: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return models.Payment{}, fmt.Errorf("Payment Provider returned HTTP %d", response.StatusCode)
	}
	var payment models.Payment
	if err := json.NewDecoder(response.Body).Decode(&payment); err != nil {
		return models.Payment{}, fmt.Errorf("decode scheduled payment response: %w", err)
	}
	return payment, nil
}
