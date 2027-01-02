package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/redis/go-redis/v9"
)

var ErrTokenCollision = errors.New("generated token already exists")
var ErrInvalidAgentToken = errors.New("agent token is invalid or expired")
var ErrPerPaymentLimit = errors.New("payment exceeds the token per-payment limit")
var ErrTotalSpendLimit = errors.New("payment exceeds the token total spend limit")
var ErrTokenCurrencyMismatch = errors.New("payment currency does not match the token currency")

type TokenStore struct{ client *redis.Client }

var reservePaymentScript = redis.NewScript(`
local previous = redis.call('GET', KEYS[2])
if previous then
  local saved = cjson.decode(previous)
  if saved.fingerprint ~= ARGV[3] then return {'idempotency_conflict'} end
  local current = redis.call('GET', KEYS[1])
  if current then return {'already_reserved', current} end
  return {'already_reserved', saved.record}
end
local raw = redis.call('GET', KEYS[1])
if not raw then return {'missing'} end
local record = cjson.decode(raw)
local amount = tonumber(ARGV[1])
record.currency = record.currency or 'USD'
if string.upper(record.currency) ~= string.upper(ARGV[2]) then return {'currency_mismatch'} end
if amount > tonumber(record.max_payment_cents) then return {'per_payment_limit'} end
local spent = tonumber(record.spent_cents)
if spent + amount > tonumber(record.max_total_cents) then return {'total_limit'} end
local ttl = redis.call('PTTL', KEYS[1])
if ttl <= 0 then return {'missing'} end
record.spent_cents = spent + amount
redis.call('SET', KEYS[1], cjson.encode(record), 'PX', ttl)
redis.call('SET', KEYS[2], cjson.encode({fingerprint=ARGV[3], record=cjson.encode(record)}), 'PX', ttl)
return {'reserved', cjson.encode(record)}
`)

var releasePaymentScript = redis.NewScript(`
local created = redis.call('SET', KEYS[2], '1', 'NX', 'EX', ARGV[2])
if not created then return 'already_released' end
local raw = redis.call('GET', KEYS[1])
if not raw then return 'missing' end
local record = cjson.decode(raw)
local ttl = redis.call('PTTL', KEYS[1])
if ttl <= 0 then return 'missing' end
record.spent_cents = math.max(0, tonumber(record.spent_cents) - tonumber(ARGV[1]))
redis.call('SET', KEYS[1], cjson.encode(record), 'PX', ttl)
return 'released'
`)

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

func (s *TokenStore) RevokeAgentToken(ctx context.Context, tokenHash string) error {
	return s.client.Del(ctx, "payment:agent-token:"+tokenHash).Err()
}

func (s *TokenStore) AgentTokenExists(ctx context.Context, tokenHash string) (bool, error) {
	count, err := s.client.Exists(ctx, "payment:agent-token:"+tokenHash).Result()
	return count > 0, err
}

func (s *TokenStore) ReservePayment(ctx context.Context, tokenHash string, amountCents int64, currency, idempotencyKey, fingerprint string) (models.AgentTokenRecord, error) {
	result, err := reservePaymentScript.Run(ctx, s.client, []string{"payment:agent-token:" + tokenHash, "payment:reservation:" + idempotencyKey}, strconv.FormatInt(amountCents, 10), strings.ToUpper(currency), fingerprint).Slice()
	if err != nil {
		return models.AgentTokenRecord{}, fmt.Errorf("reserve token budget: %w", err)
	}
	if len(result) == 0 {
		return models.AgentTokenRecord{}, errors.New("empty Redis reservation response")
	}
	status := fmt.Sprint(result[0])
	switch status {
	case "missing":
		return models.AgentTokenRecord{}, ErrInvalidAgentToken
	case "per_payment_limit":
		return models.AgentTokenRecord{}, ErrPerPaymentLimit
	case "total_limit":
		return models.AgentTokenRecord{}, ErrTotalSpendLimit
	case "currency_mismatch":
		return models.AgentTokenRecord{}, ErrTokenCurrencyMismatch
	case "idempotency_conflict":
		return models.AgentTokenRecord{}, ErrIdempotencyConflict
	case "reserved", "already_reserved":
		if len(result) < 2 {
			return models.AgentTokenRecord{}, errors.New("missing reserved token record")
		}
		var record models.AgentTokenRecord
		if err := json.Unmarshal([]byte(fmt.Sprint(result[1])), &record); err != nil {
			return models.AgentTokenRecord{}, fmt.Errorf("decode reserved token record: %w", err)
		}
		return record, nil
	default:
		return models.AgentTokenRecord{}, fmt.Errorf("unexpected Redis reservation status %q", status)
	}
}

var ErrIdempotencyConflict = errors.New("idempotency key was reused with different payment details")

func (s *TokenStore) ReleasePaymentReservation(ctx context.Context, tokenHash string, paymentID string, amountCents int64) error {
	_, err := releasePaymentScript.Run(ctx, s.client,
		[]string{"payment:agent-token:" + tokenHash, "payment:reservation-release:" + paymentID},
		strconv.FormatInt(amountCents, 10), "31536000").Result()
	if err != nil {
		return fmt.Errorf("release token payment reservation: %w", err)
	}
	return nil
}
