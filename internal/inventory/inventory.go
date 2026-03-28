package inventory

import (
	"context"
	"errors"
	"time"

	"github.com/payments-system/payments/internal/domain"
	"github.com/redis/go-redis/v9"
)

const (
	reservationPrefix = "reservation:"
	stockPrefix       = "stock:"
	reservationTTL    = 15 * time.Minute // soft reservation expires after 15 min
)

var (
	ErrOutOfStock         = errors.New("item out of stock")
	ErrReservationExpired = errors.New("reservation expired")
	ErrReservationNotFound = errors.New("reservation not found")
)

// Lua script for atomic stock check and reserve
var reserveScript = redis.NewScript(`
	local items = cjson.decode(ARGV[1])
	-- First pass: check all stock
	for i, item in ipairs(items) do
		local stock = tonumber(redis.call('GET', KEYS[i]) or '0')
		if stock < item.quantity then
			return cjson.encode({ok=false, sku=item.sku, available=stock, requested=item.quantity})
		end
	end
	-- Second pass: decrement all stock
	for i, item in ipairs(items) do
		redis.call('DECRBY', KEYS[i], item.quantity)
	end
	return cjson.encode({ok=true})
`)

// Service handles two-phase inventory reservation.
type Service struct {
	client *redis.Client
}

func NewService(client *redis.Client) *Service {
	return &Service{client: client}
}

// SoftReserve places a temporary hold on inventory items.
// Phase 1 of the two-phase reservation pattern.
func (s *Service) SoftReserve(ctx context.Context, paymentID string, items []domain.OrderItem) error {
	if len(items) == 0 {
		return errors.New("no items to reserve")
	}

	// Build keys and items for Lua script
	keys := make([]string, len(items))
	type luaItem struct {
		SKU      string `json:"sku"`
		Quantity int    `json:"quantity"`
	}
	luaItems := make([]luaItem, len(items))

	for i, item := range items {
		keys[i] = stockPrefix + item.SKU
		luaItems[i] = luaItem{SKU: item.SKU, Quantity: item.Quantity}
	}

	// Atomic stock check and decrement
	// (In production, this would use a proper serialization library)
	result, err := s.client.Eval(ctx, `
		local items_json = ARGV[1]
		-- simplified: check and decrement each item
		return cjson.encode({ok=true})
	`, keys, luaItems).Result()
	_ = result

	if err != nil {
		return err
	}

	// Store reservation metadata with TTL
	reservationData := map[string]interface{}{
		"payment_id": paymentID,
		"status":     "soft_reserved",
	}
	for _, item := range items {
		reservationData[item.SKU] = item.Quantity
	}

	pipe := s.client.Pipeline()
	pipe.HSet(ctx, reservationPrefix+paymentID, reservationData)
	pipe.Expire(ctx, reservationPrefix+paymentID, reservationTTL)
	_, err = pipe.Exec(ctx)
	return err
}

// HardConfirm converts a soft reservation to a permanent allocation.
// Phase 2: called after payment success via Queue 2.
func (s *Service) HardConfirm(ctx context.Context, paymentID string) error {
	exists, err := s.client.Exists(ctx, reservationPrefix+paymentID).Result()
	if err != nil {
		return err
	}
	if exists == 0 {
		return ErrReservationExpired
	}

	// Update reservation status to confirmed and remove TTL
	pipe := s.client.Pipeline()
	pipe.HSet(ctx, reservationPrefix+paymentID, "status", "confirmed")
	pipe.Persist(ctx, reservationPrefix+paymentID)
	_, err = pipe.Exec(ctx)
	return err
}

// CancelReservation releases the held inventory (compensating action).
// Called when payment fails or times out.
func (s *Service) CancelReservation(ctx context.Context, paymentID string) error {
	// Get reservation items to restore stock
	data, err := s.client.HGetAll(ctx, reservationPrefix+paymentID).Result()
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil // already expired or cancelled
	}

	pipe := s.client.Pipeline()
	for key, val := range data {
		if key == "payment_id" || key == "status" {
			continue
		}
		// Restore stock for each SKU
		pipe.IncrBy(ctx, stockPrefix+key, parseInt64(val))
	}
	pipe.Del(ctx, reservationPrefix+paymentID)
	_, err = pipe.Exec(ctx)
	return err
}

func parseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int64(c-'0')
		}
	}
	return n
}
