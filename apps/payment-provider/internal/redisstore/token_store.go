package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/redis/go-redis/v9"
)

var ErrTokenCollision = errors.New("generated token already exists")

type TokenStore struct{ client *redis.Client }

func NewTokenStore(address, password string, database int) (*TokenStore, error) {
	client := redis.NewClient(&redis.Options{Addr: address, Password: password, DB: database})
	if err := client.Ping(context.Background()).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping Redis: %w", err)
	}
	return &TokenStore{client: client}, nil
}

func (s *TokenStore) Close() error { return s.client.Close() }

func (s *TokenStore) CreateAgentToken(ctx context.Context, tokenHash string, record models.AgentTokenRecord, ttl time.Duration) error {
	encoded, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode agent token: %w", err)
	}
	created, err := s.client.SetNX(ctx, "payment:agent-token:"+tokenHash, encoded, ttl).Result()
	if err != nil {
		return fmt.Errorf("store agent token: %w", err)
	}
	if !created {
		return ErrTokenCollision
	}
	return nil
}
