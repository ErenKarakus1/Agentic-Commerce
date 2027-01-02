package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
	"github.com/google/uuid"
)

var ErrPaymentIntegrationNotConfigured = errors.New("ecommerce payment callback is not configured")
var ErrPaymentCallbackFailed = errors.New("ecommerce payment callback failed")
var ErrEcommerceOrderNotFound = errors.New("ecommerce order was not found")
var ErrOrderNotAwaitingPayment = errors.New("ecommerce order is not awaiting payment")
var ErrOrderAmountMismatch = errors.New("payment amount or currency does not match the ecommerce order")
var ErrEcommerceOrderCheckFailed = errors.New("could not verify ecommerce order")

type PaymentService struct {
	tokens       *redisstore.TokenStore
	payments     *repository.PaymentRepository
	ecommerceURL string
	ecommerceKey string
	client       *http.Client
}

func NewPaymentService(tokens *redisstore.TokenStore, payments *repository.PaymentRepository, ecommerceURL, ecommerceKey string) *PaymentService {
	return &PaymentService{
		tokens: tokens, payments: payments, ecommerceURL: strings.TrimRight(ecommerceURL, "/"),
		ecommerceKey: ecommerceKey, client: &http.Client{Timeout: 5 * time.Second},
	}
}

func (s *PaymentService) CreatePayment(ctx context.Context, rawToken string, req models.CreatePaymentRequest, idempotencyKey uuid.UUID) (models.Payment, error) {
	if err := validations.ValidateCreatePaymentRequest(req); err != nil {
		return models.Payment{}, err
	}
	if s.ecommerceKey == "" {
		return models.Payment{}, ErrPaymentIntegrationNotConfigured
	}
	if strings.TrimSpace(rawToken) == "" {
		return models.Payment{}, redisstore.ErrInvalidAgentToken
	}
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if idempotencyKey == uuid.Nil {
		return models.Payment{}, ErrIdempotencyKeyRequired
	}
	tokenHash := sha256.Sum256([]byte(rawToken))
	tokenHashString := hex.EncodeToString(tokenHash[:])
	fingerprintBytes, _ := json.Marshal(struct {
		OrderID             uuid.UUID
		Amount              int64
		Currency, TokenHash string
	}{req.OrderID, req.AmountCents, req.Currency, tokenHashString})
	fingerprintSum := sha256.Sum256(fingerprintBytes)
	fingerprint := hex.EncodeToString(fingerprintSum[:])
	if existing, existingHash, lookupErr := s.payments.GetPaymentByIdempotencyKey(ctx, idempotencyKey); lookupErr == nil {
		if existingHash != fingerprint {
			return models.Payment{}, repository.ErrIdempotencyConflict
		}
		if existing.Status == "succeeded" {
			return existing, nil
		}
		if err := s.confirmEcommerceOrder(ctx, existing); err != nil {
			return existing, fmt.Errorf("%w: %v", ErrPaymentCallbackFailed, err)
		}
		return s.payments.MarkPaymentSucceeded(ctx, existing.ID)
	} else if !errors.Is(lookupErr, repository.ErrPaymentNotFound) {
		return models.Payment{}, lookupErr
	}
	if err := s.verifyEcommerceOrder(ctx, req); err != nil {
		return models.Payment{}, err
	}

	tokenRecord, err := s.tokens.ReservePayment(ctx, tokenHashString, req.AmountCents, req.Currency, idempotencyKey.String(), fingerprint)
	if err != nil {
		return models.Payment{}, err
	}
	if err := s.payments.UpdateAgentTokenSpend(ctx, tokenRecord.ID, tokenRecord.SpentCents); err != nil {
		return models.Payment{}, fmt.Errorf("record token spend: %w", err)
	}

	reference, err := newPaymentReference()
	if err != nil {
		return models.Payment{}, err
	}
	payment, err := s.payments.CreateProcessingPayment(ctx, req, tokenRecord.AgentID, reference, idempotencyKey, fingerprint)
	if err != nil {
		return models.Payment{}, err
	}
	if payment.Status == "succeeded" {
		return payment, nil
	}
	if err := s.confirmEcommerceOrder(ctx, payment); err != nil {
		return payment, fmt.Errorf("%w: %v", ErrPaymentCallbackFailed, err)
	}
	return s.payments.MarkPaymentSucceeded(ctx, payment.ID)
}

var ErrIdempotencyKeyRequired = errors.New("idempotency key is required")

func (s *PaymentService) GetPayment(ctx context.Context, paymentID uuid.UUID) (models.Payment, error) {
	return s.payments.GetPayment(ctx, paymentID)
}

func (s *PaymentService) ListScheduledPayments(ctx context.Context, agentID uuid.UUID) ([]models.Payment, error) {
	return s.payments.ListScheduledPayments(ctx, agentID, 100)
}

func (s *PaymentService) CreateScheduledPayment(ctx context.Context, rawToken string, req models.CreateScheduledPaymentRequest) (models.Payment, error) {
	if err := validations.ValidateCreateScheduledPaymentRequest(req); err != nil {
		return models.Payment{}, err
	}
	if s.ecommerceKey == "" {
		return models.Payment{}, ErrPaymentIntegrationNotConfigured
	}
	if strings.TrimSpace(rawToken) == "" {
		return models.Payment{}, redisstore.ErrInvalidAgentToken
	}
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if err := s.verifyEcommerceOrder(ctx, models.CreatePaymentRequest{
		OrderID: req.OrderID, AmountCents: req.AmountCents, Currency: req.Currency,
	}); err != nil {
		return models.Payment{}, err
	}

	tokenHash := sha256.Sum256([]byte(rawToken))
	tokenHashString := hex.EncodeToString(tokenHash[:])
	reference, err := newPaymentReference()
	if err != nil {
		return models.Payment{}, err
	}
	fingerprintBytes, _ := json.Marshal(struct {
		OrderID  uuid.UUID
		Amount   int64
		Currency string
	}{req.OrderID, req.AmountCents, req.Currency})
	fingerprintSum := sha256.Sum256(fingerprintBytes)
	tokenRecord, err := s.tokens.ReservePayment(ctx, tokenHashString, req.AmountCents, req.Currency, reference.String(), hex.EncodeToString(fingerprintSum[:]))
	if err != nil {
		return models.Payment{}, err
	}
	if err := s.payments.UpdateAgentTokenSpend(ctx, tokenRecord.ID, tokenRecord.SpentCents); err != nil {
		return models.Payment{}, fmt.Errorf("record token spend: %w", err)
	}
	return s.payments.CreateScheduledPayment(ctx, req, tokenRecord.AgentID, tokenRecord.ID, reference)
}

func (s *PaymentService) CancelScheduledPayment(ctx context.Context, agentID, paymentID uuid.UUID) (models.Payment, error) {
	if agentID == uuid.Nil || paymentID == uuid.Nil {
		return models.Payment{}, repository.ErrScheduleNotCancellable
	}
	payment, err := s.payments.BeginCancelScheduledPayment(ctx, paymentID, agentID)
	if err != nil {
		return models.Payment{}, err
	}
	if payment.Status == "cancelled" {
		return payment, nil
	}
	if err := s.cancelEcommerceOrder(ctx, payment.OrderID); err != nil {
		return models.Payment{}, fmt.Errorf("schedule is canceling but Ecommerce could not release the order: %w", err)
	}
	if payment.AgentTokenID != uuid.Nil {
		tokenHash, err := s.payments.AgentTokenHash(ctx, payment.AgentTokenID)
		if err != nil && !errors.Is(err, repository.ErrAgentTokenNotFound) {
			return models.Payment{}, fmt.Errorf("load scheduled payment token: %w", err)
		}
		if err == nil {
			if err := s.tokens.ReleasePaymentReservation(ctx, tokenHash, payment.ID.String(), payment.AmountCents); err != nil {
				return models.Payment{}, err
			}
		}
	}
	return s.payments.FinalizeCancelScheduledPayment(ctx, payment.ID)
}

func (s *PaymentService) CancelScheduledPaymentsForToken(ctx context.Context, tokenID uuid.UUID) error {
	payments, err := s.payments.ListFutureScheduledPaymentsByToken(ctx, tokenID)
	if err != nil {
		return err
	}
	var cancelErrors []error
	for _, payment := range payments {
		if _, err := s.CancelScheduledPayment(ctx, payment.AgentID, payment.ID); err != nil {
			cancelErrors = append(cancelErrors, fmt.Errorf("cancel scheduled payment %s: %w", payment.ID, err))
		}
	}
	return errors.Join(cancelErrors...)
}

func (s *PaymentService) RunScheduledPayments(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.payments.RecoverStaleScheduled(ctx); err != nil {
			log.Printf("recover stale scheduled payments: %v", err)
		}
		payments, err := s.payments.ClaimDueScheduled(ctx, 25)
		if err != nil {
			log.Printf("load due scheduled payments: %v", err)
		} else {
			for _, payment := range payments {
				if ctx.Err() != nil {
					return
				}
				if payment.AgentTokenID != uuid.Nil {
					usable, err := s.payments.AgentTokenNotRevoked(ctx, payment.AgentTokenID)
					if err != nil {
						log.Printf("check token for scheduled payment %d: %v", payment.ID, err)
						if resetErr := s.payments.ReschedulePayment(ctx, payment.ID); resetErr != nil {
							log.Printf("reset scheduled payment %d: %v", payment.ID, resetErr)
						}
						continue
					}
					if !usable {
						if err := s.payments.BeginCancelClaimedScheduledPayment(ctx, payment.ID); err != nil {
							log.Printf("begin cancellation for scheduled payment %d: %v", payment.ID, err)
							continue
						}
						if _, err := s.CancelScheduledPayment(ctx, payment.AgentID, payment.ID); err != nil {
							log.Printf("cancel scheduled payment %d after token revocation: %v", payment.ID, err)
						}
						continue
					}
				}
				if err := s.confirmEcommerceOrder(ctx, payment); err != nil {
					log.Printf("confirm scheduled payment %d: %v", payment.ID, err)
					if resetErr := s.payments.ReschedulePayment(ctx, payment.ID); resetErr != nil {
						log.Printf("reset scheduled payment %d: %v", payment.ID, resetErr)
					}
					continue
				}
				if _, err := s.payments.MarkPaymentSucceeded(ctx, payment.ID); err != nil {
					log.Printf("mark scheduled payment %d succeeded: %v", payment.ID, err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *PaymentService) cancelEcommerceOrder(ctx context.Context, orderID uuid.UUID) error {
	url := s.ecommerceURL + "/api/v1/internal/orders/" + orderID.String() + "/payment-cancellation"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return fmt.Errorf("create ecommerce cancellation request: %w", err)
	}
	request.Header.Set("X-Payment-Service-Key", s.ecommerceKey)
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("cancel ecommerce order: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ecommerce order cancellation returned HTTP %d", response.StatusCode)
	}
	return nil
}

func (s *PaymentService) verifyEcommerceOrder(ctx context.Context, req models.CreatePaymentRequest) error {
	url := s.ecommerceURL + "/api/v1/internal/orders/" + req.OrderID.String() + "/payment-details"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create ecommerce order lookup: %w", err)
	}
	request.Header.Set("X-Payment-Service-Key", s.ecommerceKey)
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("lookup ecommerce order: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return ErrEcommerceOrderNotFound
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: ecommerce returned HTTP %d", ErrEcommerceOrderCheckFailed, response.StatusCode)
	}
	var order models.OrderPaymentDetails
	if err := json.NewDecoder(response.Body).Decode(&order); err != nil {
		return fmt.Errorf("%w: decode response: %v", ErrEcommerceOrderCheckFailed, err)
	}
	if order.Status != "pending_payment" {
		return ErrOrderNotAwaitingPayment
	}
	if order.TotalCents != req.AmountCents || !strings.EqualFold(order.Currency, req.Currency) {
		return ErrOrderAmountMismatch
	}
	return nil
}

func (s *PaymentService) confirmEcommerceOrder(ctx context.Context, payment models.Payment) error {
	payload := models.PaymentConfirmationRequest{
		PaymentReference: payment.PaymentReference,
		AmountCents:      payment.AmountCents,
		Currency:         payment.Currency,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode ecommerce confirmation: %w", err)
	}
	url := s.ecommerceURL + "/api/v1/internal/orders/" + payment.OrderID.String() + "/payment-confirmation"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create ecommerce confirmation request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Payment-Service-Key", s.ecommerceKey)
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("send ecommerce payment confirmation: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ecommerce returned HTTP %d", response.StatusCode)
	}
	return nil
}

func newPaymentReference() (uuid.UUID, error) {
	return uuid.NewRandom()
}
