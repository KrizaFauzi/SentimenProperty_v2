//go:build integration

package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/config"
)

// Butuh SeaweedFS jalan (make dev-infra) dan env dari .env.
func TestEnsureBuckets_Idempotent(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	c, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i := range 2 {
		if err := c.EnsureBuckets(ctx, "it-bucket"); err != nil {
			t.Fatalf("EnsureBuckets call %d: %v", i+1, err)
		}
	}
	if err := c.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestReadObjectAndDeletePrefix(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	bucket := cfg.BucketModels
	put := func(key, body string) {
		t.Helper()
		_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), Body: strings.NewReader(body)})
		if err != nil {
			t.Fatalf("put %s: %v", key, err)
		}
	}
	for _, k := range []string{"a.json", "b/c.txt", "d.bin"} {
		put("it-test/t/x/r1/"+k, "isi "+k)
	}
	put("it-test/t/x/r2/a.json", "lain")
	t.Cleanup(func() { _ = c.DeletePrefix(context.Background(), bucket, "it-test/t/") })

	got, err := c.ReadObject(ctx, bucket, "it-test/t/x/r1/a.json")
	if err != nil || string(got) != "isi a.json" {
		t.Fatalf("ReadObject = %q, %v", got, err)
	}
	if err := c.DeletePrefix(ctx, bucket, "it-test/t/x/r1/"); err != nil {
		t.Fatalf("DeletePrefix: %v", err)
	}
	if _, err := c.ReadObject(ctx, bucket, "it-test/t/x/r1/b/c.txt"); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("setelah hapus: %v, want ErrObjectNotFound", err)
	}
	if got, err := c.ReadObject(ctx, bucket, "it-test/t/x/r2/a.json"); err != nil || string(got) != "lain" {
		t.Fatalf("r2 = %q, %v", got, err)
	}
	if err := c.DeletePrefix(ctx, bucket, "it-test/kosong/"); err != nil {
		t.Fatalf("DeletePrefix kosong: %v", err)
	}
}

// Bucket datasets: sekaligus membuktikan SeaweedFS bisa menulis ke bucket selain models (-volume.max=0).
func TestPutAndDeleteObject(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	bucket := cfg.BucketDatasets
	if err := c.EnsureBuckets(ctx, bucket); err != nil {
		t.Fatalf("EnsureBuckets: %v", err)
	}
	const key, body = "it-test/x.csv", "teks\nhalo\n"
	t.Cleanup(func() { _ = c.DeleteObject(context.Background(), bucket, key) })

	if err := c.PutObject(ctx, bucket, key, strings.NewReader(body), int64(len(body)), "text/csv"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if got, err := c.ReadObject(ctx, bucket, key); err != nil || string(got) != body {
		t.Fatalf("ReadObject = %q, %v", got, err)
	}
	if err := c.DeleteObject(ctx, bucket, key); err != nil {
		t.Fatalf("DeleteObject: %v", err)
	}
	if _, err := c.ReadObject(ctx, bucket, key); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("setelah hapus: %v, want ErrObjectNotFound", err)
	}
	if err := c.DeleteObject(ctx, bucket, key); err != nil {
		t.Fatalf("DeleteObject kedua: %v", err)
	}
}
