package wallet

import (
	"context"
	"errors"
	"strconv"

	"github.com/payments-system/payments/internal/domain"
	"github.com/redis/go-redis/v9"
)

const walletKeyPrefix = "wallet:"

// Lua script for atomic check-and-debit (Trace 5.1 bug fix).
// Redis MULTI/EXEC doesn't support conditionals, so we use Lua for atomicity.
var debitScript = redis.NewScript(`
	local balance = tonumber(redis.call('GET', KEYS[1]) or '0')
	local amount = tonumber(ARGV[1])
	if balance >= amount then
		redis.call('DECRBY', KEYS[1], amount)
		return 1
	end
	return 0
`)

var creditScript = redis.NewScript(`
	local balance = tonumber(redis.call('GET', KEYS[1]) or '0')
	local amount = tonumber(ARGV[1])
	local max = tonumber(ARGV[2])
	if balance + amount <= max then
		redis.call('INCRBY', KEYS[1], amount)
		return 1
	end
	return 0
`)

// Service handles wallet balance operations.
type Service struct {
	client     *redis.Client
	maxBalance int64
}

func NewService(client *redis.Client, maxBalance int64) *Service {
	return &Service{client: client, maxBalance: maxBalance}
}

// GetBalance returns the wallet balance for a buyer in cents.
func (s *Service) GetBalance(ctx context.Context, buyerID string) (int64, error) {
	val, err := s.client.Get(ctx, walletKeyPrefix+buyerID).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(val, 10, 64)
}

// Debit atomically deducts amount from wallet if sufficient balance exists.
// Returns ErrInsufficientFunds if balance is too low.
func (s *Service) Debit(ctx context.Context, buyerID string, amount int64) error {
	result, err := debitScript.Run(ctx, s.client, []string{walletKeyPrefix + buyerID}, amount).Int()
	if err != nil {
		return err
	}
	if result == 0 {
		return domain.ErrInsufficientFunds
	}
	return nil
}

// Credit atomically adds amount to wallet, respecting max balance.
func (s *Service) Credit(ctx context.Context, buyerID string, amount int64) error {
	result, err := creditScript.Run(ctx, s.client, []string{walletKeyPrefix + buyerID}, amount, s.maxBalance).Int()
	if err != nil {
		return err
	}
	if result == 0 {
		return errors.New("credit would exceed max wallet balance")
	}
	return nil
}

// Pay attempts wallet payment first, falls back to bank if insufficient.
// Returns true if wallet was used, false if bank fallback is needed.
func (s *Service) Pay(ctx context.Context, buyerID string, amount int64) (bool, error) {
	err := s.Debit(ctx, buyerID, amount)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, domain.ErrInsufficientFunds) {
		return false, nil // caller should use bank
	}
	return false, err // actual error
}
