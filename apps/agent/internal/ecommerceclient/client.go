package ecommerceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

type Client struct {
	baseURL    string
	serviceKey string
	http       *http.Client
}

type Error struct {
	Code       string
	Message    string
	StatusCode int
}

func (e *Error) Error() string { return e.Message }

func readError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	var payload struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &payload) != nil || strings.TrimSpace(payload.Error) == "" {
		payload.Error = fmt.Sprintf("Ecommerce returned HTTP %d", response.StatusCode)
	}
	code := "order_creation_failed"
	if response.StatusCode == http.StatusConflict && strings.Contains(payload.Error, "Idempotency-Key") {
		code = "idempotency_key_reused"
	}
	switch payload.Error {
	case "one or more products do not have enough stock":
		code = "product_out_of_stock"
	case "order total exceeds max_total_cents":
		code = "order_budget_exceeded"
	case "order does not satisfy the requested constraints":
		code = "order_constraints_not_met"
	case "one or more products were not found":
		code = "product_unavailable"
	}
	return &Error{Code: code, Message: payload.Error, StatusCode: response.StatusCode}
}

func New(baseURL, serviceKey string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), serviceKey: serviceKey, http: &http.Client{Timeout: 5 * time.Second}}
}

func (c *Client) ListShops(ctx context.Context) ([]models.Shop, error) {
	var shops []models.Shop
	if err := c.getJSON(ctx, "/api/v1/shops", &shops); err != nil {
		return nil, err
	}
	return shops, nil
}

func (c *Client) SearchProducts(ctx context.Context, query string, shopID *uuid.UUID) ([]models.Product, error) {
	params := url.Values{}
	if strings.TrimSpace(query) != "" {
		params.Set("q", query)
	}
	if shopID != nil {
		params.Set("shop_id", shopID.String())
	}
	path := "/api/v1/products"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var products []models.Product
	if err := c.getJSON(ctx, path, &products); err != nil {
		return nil, err
	}
	return products, nil
}

func (c *Client) GetProduct(ctx context.Context, productID uuid.UUID) (models.Product, error) {
	var product models.Product
	if err := c.getJSON(ctx, "/api/v1/products/"+productID.String(), &product); err != nil {
		return models.Product{}, err
	}
	return product, nil
}

func (c *Client) GetOrder(ctx context.Context, orderID uuid.UUID) (models.Order, error) {
	var order models.Order
	if err := c.getJSONWithHeaders(ctx, "/api/v1/orders/"+orderID.String(), &order, map[string]string{
		"X-Ecommerce-Agent-Service-Key": c.serviceKey,
	}); err != nil {
		return models.Order{}, err
	}
	return order, nil
}

func (c *Client) CreateOrder(ctx context.Context, req models.CreatePurchaseRequest, idempotencyKey uuid.UUID) (models.Order, error) {
	var order models.Order
	headers := map[string]string{}
	if idempotencyKey != uuid.Nil {
		headers["Idempotency-Key"] = idempotencyKey.String()
	}
	if err := c.postJSONWithHeaders(ctx, "/api/v1/orders", req, &order, headers); err != nil {
		return models.Order{}, err
	}
	return order, nil
}

func (c *Client) FailOrderPayment(ctx context.Context, orderID uuid.UUID) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/internal/orders/"+orderID.String()+"/payment-failure", nil)
	if err != nil {
		return fmt.Errorf("create order payment failure request: %w", err)
	}
	request.Header.Set("X-Ecommerce-Agent-Service-Key", c.serviceKey)
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("call ecommerce API to release failed order: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ecommerce API returned HTTP %d while releasing failed order", response.StatusCode)
	}
	return nil
}

func (c *Client) getJSON(ctx context.Context, path string, target any) error {
	return c.getJSONWithHeaders(ctx, path, target, nil)
}

func (c *Client) getJSONWithHeaders(ctx context.Context, path string, target any, headers map[string]string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create ecommerce request: %w", err)
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("call ecommerce API: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return readError(response)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode ecommerce response: %w", err)
	}
	return nil
}

func (c *Client) postJSON(ctx context.Context, path string, body, target any) error {
	return c.postJSONWithHeaders(ctx, path, body, target, nil)
}

func (c *Client) postJSONWithHeaders(ctx context.Context, path string, body, target any, headers map[string]string) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode ecommerce request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create ecommerce request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Ecommerce-Agent-Service-Key", c.serviceKey)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("call ecommerce API: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return readError(response)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode ecommerce response: %w", err)
	}
	return nil
}
