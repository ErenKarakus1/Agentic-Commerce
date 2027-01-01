package ecommerceclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
)

type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 5 * time.Second}}
}

func (c *Client) ListShops(ctx context.Context) ([]models.Shop, error) {
	var shops []models.Shop
	if err := c.getJSON(ctx, "/api/v1/shops", &shops); err != nil {
		return nil, err
	}
	return shops, nil
}

func (c *Client) SearchProducts(ctx context.Context, query string, shopID *int64) ([]models.Product, error) {
	params := url.Values{}
	if strings.TrimSpace(query) != "" {
		params.Set("q", query)
	}
	if shopID != nil {
		params.Set("shop_id", strconv.FormatInt(*shopID, 10))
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
