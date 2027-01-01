package ecommerceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

func (c *Client) CreateOrder(ctx context.Context, req models.CreatePurchaseRequest) (models.Order, error) {
	var order models.Order
	if err := c.postJSON(ctx, "/api/v1/orders", req, &order); err != nil {
		return models.Order{}, err
	}
	return order, nil
}

func (c *Client) getJSON(ctx context.Context, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create ecommerce request: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("call ecommerce API: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ecommerce API returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode ecommerce response: %w", err)
	}
	return nil
}

func (c *Client) postJSON(ctx context.Context, path string, body, target any) error {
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
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("call ecommerce API: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ecommerce API returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		return fmt.Errorf("decode ecommerce response: %w", err)
	}
	return nil
}
