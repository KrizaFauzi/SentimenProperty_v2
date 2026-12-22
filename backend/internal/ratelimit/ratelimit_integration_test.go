//go:build integration

package ratelimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func newTestLimiter(t *testing.T) (*Limiter, *redis.Client, string) {
	t.Helper()
	opts, err := redis.ParseURL(os.Getenv("REDIS_URL"))
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	key := "test:" + hex.EncodeToString(b)
	t.Cleanup(func() { rdb.Del(context.Background(), prefix+key) })
	return New(rdb), rdb, key
}

func TestUndo(t *testing.T) {
	l, rdb, key := newTestLimiter(t)
	ctx := context.Background()
	// Key yang tidak ada tetap tidak ada (tidak membuat counter -1 tanpa TTL).
	if err := l.Undo(ctx, key); err != nil {
		t.Fatal(err)
	}
	if n, _ := rdb.Exists(ctx, prefix+key).Result(); n != 0 {
		t.Fatal("Undo membuat key baru")
	}
	for range 2 {
		if _, err := l.Hit(ctx, key, 2, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Undo(ctx, key); err != nil {
		t.Fatal(err)
	}
	if ok, err := l.Hit(ctx, key, 2, time.Minute); err != nil || !ok {
		t.Fatalf("Hit setelah Undo = %v, %v", ok, err)
	}
	if ttl, _ := rdb.TTL(ctx, prefix+key).Result(); ttl <= 0 {
		t.Fatalf("TTL hilang setelah Undo: %v", ttl)
	}
}

func TestHit_LimitAndWindow(t *testing.T) {
	l, rdb, key := newTestLimiter(t)
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		if ok, err := l.Hit(ctx, key, 3, time.Minute); err != nil || !ok {
			t.Fatalf("Hit ke-%d = %v, %v", i, ok, err)
		}
	}
	if ok, err := l.Hit(ctx, key, 3, time.Minute); err != nil || ok {
		t.Fatalf("Hit ke-4 = %v, %v", ok, err)
	}
	ttl, err := rdb.TTL(ctx, prefix+key).Result()
	if err != nil || ttl <= 0 || ttl > time.Minute {
		t.Fatalf("TTL = %v, %v", ttl, err)
	}
}
