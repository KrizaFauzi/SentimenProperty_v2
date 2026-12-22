// Package ratelimit menghitung percobaan per key dalam jendela waktu tetap (counter Redis ber-TTL).
package ratelimit

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// prefix diberikan ke semua key agar mudah dikenali (dan dihapus) di Redis.
const prefix = "ratelimit:"

// Limiter adalah counter jendela tetap di Redis.
type Limiter struct {
	rdb *redis.Client
}

// New membungkus klien Redis.
func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb}
}

// undoScript mengurangi hitungan hanya bila key masih ada (jendela belum habis), jadi tidak pernah membuat
// counter baru tanpa TTL.
var undoScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then
  return redis.call('DECR', KEYS[1])
end
return 0`)

// Undo mengembalikan satu hitungan Hit (mis. masuk yang ternyata berhasil).
func (l *Limiter) Undo(ctx context.Context, key string) error {
	err := undoScript.Run(ctx, l.rdb, []string{prefix + key}).Err()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	return err
}

// Hit menambah hitungan key; jendela dimulai pada hitungan pertama. true = hitungan masih ≤ limit.
func (l *Limiter) Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	var incr *redis.IntCmd
	_, err := l.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		incr = p.Incr(ctx, prefix+key)
		p.ExpireNX(ctx, prefix+key, window)
		return nil
	})
	if err != nil {
		return false, err
	}
	return incr.Val() <= int64(limit), nil
}
