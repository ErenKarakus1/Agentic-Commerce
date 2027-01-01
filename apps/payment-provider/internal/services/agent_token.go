package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
	"github.com/google/uuid"
)

type TokenService struct {
	store    *redisstore.TokenStore
	repo     *repository.PaymentRepository
	payments *PaymentService
}

func NewTokenService(store *redisstore.TokenStore, repo *repository.PaymentRepository, payments *PaymentService) *TokenService {
	return &TokenService{store: store, repo: repo, payments: payments}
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
			ID: uuid.New(), AgentID: req.AgentID, IssuedAt: time.Now().UTC(), MaxTotalCents: req.MaxTotalCents,
			Currency:        req.Currency,
			MaxPaymentCents: req.MaxPaymentCents, SpentCents: 0, ExpiresAt: expiresAt,
		}
		if err := s.repo.CreateAgentToken(ctx, record, hex.EncodeToString(hash[:])); err != nil {
			return models.CreateAgentTokenResponse{}, err
		}
		err := s.store.CreateAgentToken(ctx, hex.EncodeToString(hash[:]), record, ttl)
		if errors.Is(err, redisstore.ErrTokenCollision) {
			continue
		}
		if err != nil {
			_ = s.repo.MarkAgentTokenRevoked(ctx, record.ID)
			return models.CreateAgentTokenResponse{}, err
		}
		return models.CreateAgentTokenResponse{
			Token: secret, ID: record.ID, AgentID: record.AgentID, Currency: record.Currency, MaxTotalCents: record.MaxTotalCents,
			MaxPaymentCents: record.MaxPaymentCents, ExpiresAt: record.ExpiresAt,
		}, nil
	}
	return models.CreateAgentTokenResponse{}, redisstore.ErrTokenCollision
}

func (s *TokenService) ListAgentTokens(ctx context.Context) ([]models.AgentTokenSummary, error) {
	return s.repo.ListAgentTokens(ctx)
}

func (s *TokenService) RevokeAgentToken(ctx context.Context, id uuid.UUID) error {
	hash, err := s.repo.AgentTokenHash(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.RevokeAgentToken(ctx, hash); err != nil {
		return err
	}
	if err := s.repo.MarkAgentTokenRevoked(ctx, id); err != nil {
		return err
	}
	return s.payments.CancelScheduledPaymentsForToken(ctx, id)
}
