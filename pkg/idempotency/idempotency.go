package idempotency

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	keyPrefix = "idempotency:"
	ttl       = 24 * time.Hour
)

var ErrDuplicate = errors.New("duplicate request: idempotency key already exists")

// CachedResponse stores the HTTP response for replaying on duplicate requests.
// Bug fix (Trace 2.2): includes StatusCode, not just Body.
type CachedResponse struct {
	StatusCode int             `json:"status_code"`
	Body       json.RawMessage `json:"body"`
}

// Store manages idempotency keys in Redis.
type Store struct {
	client *redis.Client
}

func NewStore(client *redis.Client) *Store {
	return &Store{client: client}
}

// Check returns (cached response, exists). If the key exists, the caller should
// replay the cached response instead of processing the request again.
func (s *Store) Check(ctx context.Context, key string) (*CachedResponse, bool, error) {
	val, err := s.client.Get(ctx, keyPrefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	var resp CachedResponse
	if err := json.Unmarshal(val, &resp); err != nil {
		return nil, false, err
	}
	return &resp, true, nil
}

// Lock tries to acquire the idempotency key. Returns true if this is the first
// request with this key (caller should process it). Returns false if another
// request is already processing.
func (s *Store) Lock(ctx context.Context, key string) (bool, error) {
	ok, err := s.client.SetNX(ctx, keyPrefix+key+":lock", "processing", 5*time.Minute).Result()
	return ok, err
}

// Save stores the response for future replays and removes the processing lock.
func (s *Store) Save(ctx context.Context, key string, statusCode int, body json.RawMessage) error {
	resp := CachedResponse{
		StatusCode: statusCode,
		Body:       body,
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}

	pipe := s.client.Pipeline()
	pipe.Set(ctx, keyPrefix+key, data, ttl)
	pipe.Del(ctx, keyPrefix+key+":lock")
	_, err = pipe.Exec(ctx)
	return err
}

// Unlock removes the processing lock if the request fails and needs retry.
func (s *Store) Unlock(ctx context.Context, key string) error {
	return s.client.Del(ctx, keyPrefix+key+":lock").Err()
}
