package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
)

type TokenService struct{ store *redisstore.TokenStore }

func NewTokenService(store *redisstore.TokenStore) *TokenService {
	return &TokenService{store: store}
}

func (s *TokenService) CreateAgentToken(ctx context.Context, req models.CreateAgentTokenRequest) (models.CreateAgentTokenResponse, error) {
	if err := validations.ValidateCreateAgentTokenRequest(req); err != nil {
		return models.CreateAgentTokenResponse{}, err
	}

	ttl := time.Duration(req.TTLSeconds) * time.Second
	for range 3 {
		rawToken := make([]byte, 32)
		if _, err := rand.Read(rawToken); err != nil {
			return models.CreateAgentTokenResponse{}, err
		}
		secret := base64.RawURLEncoding.EncodeToString(rawToken)
		hash := sha256.Sum256([]byte(secret))
		expiresAt := time.Now().UTC().Add(ttl)
		record := models.AgentTokenRecord{
			AgentID: strings.TrimSpace(req.AgentID), MaxTotalCents: req.MaxTotalCents,
			MaxPaymentCents: req.MaxPaymentCents, SpentCents: 0, ExpiresAt: expiresAt,
		}
		err := s.store.CreateAgentToken(ctx, hex.EncodeToString(hash[:]), record, ttl)
		if errors.Is(err, redisstore.ErrTokenCollision) {
			continue
		}
		if err != nil {
			return models.CreateAgentTokenResponse{}, err
		}
		return models.CreateAgentTokenResponse{
			Token: secret, AgentID: record.AgentID, MaxTotalCents: record.MaxTotalCents,
			MaxPaymentCents: record.MaxPaymentCents, ExpiresAt: record.ExpiresAt,
		}, nil
	}
	return models.CreateAgentTokenResponse{}, redisstore.ErrTokenCollision
}
