package paymentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

type Client struct {
	baseURL     string
	internalKey string
	http        *http.Client
}

func New(baseURL, internalKey string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), internalKey: internalKey, http: &http.Client{Timeout: 10 * time.Second}}
}

var ErrPaymentNotFound = errors.New("payment not found")
var ErrStatusLookupNotConfigured = errors.New("payment status lookup is not configured")
var ErrScheduledPaymentNotCancellable = errors.New("scheduled payment can no longer be cancelled")

type ProviderError struct {
	Code       string
	Message    string
	StatusCode int
}

func (e *ProviderError) Error() string { return e.Message }

func readProviderError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	var payload struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &payload) != nil || strings.TrimSpace(payload.Error) == "" {
		payload.Error = fmt.Sprintf("Payment Provider returned HTTP %d", response.StatusCode)
	}
	return &ProviderError{Code: payload.Code, Message: payload.Error, StatusCode: response.StatusCode}
}

func (c *Client) GetPayment(ctx context.Context, id uuid.UUID) (models.Payment, error) {
	if strings.TrimSpace(c.internalKey) == "" {
		return models.Payment{}, ErrStatusLookupNotConfigured
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/internal/payments/"+id.String(), nil)
	if err != nil {
		return models.Payment{}, fmt.Errorf("create payment status request: %w", err)
	}
	request.Header.Set("X-Payment-Provider-Service-Key", c.internalKey)
	response, err := c.http.Do(request)
	if err != nil {
		return models.Payment{}, fmt.Errorf("call Payment Provider: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return models.Payment{}, ErrPaymentNotFound
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return models.Payment{}, fmt.Errorf("Payment Provider returned HTTP %d", response.StatusCode)
	}
	var payment models.Payment
	if err := json.NewDecoder(response.Body).Decode(&payment); err != nil {
		return models.Payment{}, fmt.Errorf("decode payment response: %w", err)
	}
	return payment, nil
}

func (c *Client) ListScheduledPayments(ctx context.Context, agentID uuid.UUID) ([]models.Payment, error) {
	if strings.TrimSpace(c.internalKey) == "" {
		return nil, ErrStatusLookupNotConfigured
	}
	path := c.baseURL + "/api/v1/internal/agents/" + agentID.String() + "/scheduled-payments"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("create scheduled payment list request: %w", err)
	}
	request.Header.Set("X-Payment-Provider-Service-Key", c.internalKey)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call Payment Provider: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("Payment Provider returned HTTP %d", response.StatusCode)
	}
	var payments []models.Payment
	if err := json.NewDecoder(response.Body).Decode(&payments); err != nil {
		return nil, fmt.Errorf("decode scheduled payment response: %w", err)
	}
	return payments, nil
}

func (c *Client) CancelScheduledPayment(ctx context.Context, agentID, paymentID uuid.UUID) (models.Payment, error) {
	if strings.TrimSpace(c.internalKey) == "" {
		return models.Payment{}, ErrStatusLookupNotConfigured
	}
	path := c.baseURL + "/api/v1/internal/agents/" + agentID.String() + "/scheduled-payments/" + paymentID.String()
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return models.Payment{}, fmt.Errorf("create scheduled payment cancellation request: %w", err)
	}
	request.Header.Set("X-Payment-Provider-Service-Key", c.internalKey)
	response, err := c.http.Do(request)
	if err != nil {
		return models.Payment{}, fmt.Errorf("call Payment Provider: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusConflict {
		return models.Payment{}, ErrScheduledPaymentNotCancellable
	}
	if response.StatusCode == http.StatusNotFound {
		return models.Payment{}, ErrPaymentNotFound
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return models.Payment{}, readProviderError(response)
	}
	var payment models.Payment
	if err := json.NewDecoder(response.Body).Decode(&payment); err != nil {
		return models.Payment{}, fmt.Errorf("decode scheduled payment cancellation response: %w", err)
	}
	return payment, nil
}

func (c *Client) CreatePayment(ctx context.Context, token string, order models.Order, idempotencyKey uuid.UUID) (models.Payment, error) {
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
	request.Header.Set("Idempotency-Key", idempotencyKey.String())
	response, err := c.http.Do(request)
	if err != nil {
		return models.Payment{}, fmt.Errorf("call Payment Provider: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return models.Payment{}, readProviderError(response)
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
		return models.Payment{}, readProviderError(response)
	}
	var payment models.Payment
	if err := json.NewDecoder(response.Body).Decode(&payment); err != nil {
		return models.Payment{}, fmt.Errorf("decode scheduled payment response: %w", err)
	}
	return payment, nil
}
