// Package queue mengirim job ke worker ML lewat Redis Streams dan membaca statusnya.
//
// Kontrak (harus sama dengan ml/src/ml/worker.py):
//   - stream "ml:jobs", consumer group "ml-workers"
//   - field pesan: id, type, payload (string JSON)
//   - status di hash "ml:job:{id}": type, status, progress, message, attempts, created_at, updated_at
//   - tanda batal: key string "ml:job:{id}:cancel" bernilai "1" (TTL sama dengan status); worker
//     mengeceknya sebelum attempts dan di setiap progress, lalu membersihkan dan menghapus job
package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	Stream = "ml:jobs"
	Group  = "ml-workers"
)

// StatusKey adalah key hash status untuk job id.
func StatusKey(id string) string { return "ml:job:" + id }

// CancelKey adalah key tanda batal untuk job id.
func CancelKey(id string) string { return "ml:job:" + id + ":cancel" }

// Status adalah status satu job.
type Status struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	Message   string `json:"message"`
	Attempts  int    `json:"attempts"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Queue mengirim job ke stream dan membaca status job.
type Queue struct {
	rdb redis.UniversalClient
	ttl time.Duration
}

// New membuat Queue; ttl adalah umur hash status job.
func New(rdb redis.UniversalClient, ttl time.Duration) *Queue {
	return &Queue{rdb: rdb, ttl: ttl}
}

// Enqueue mencatat status "queued" lalu mengirim job ke stream.
func (q *Queue) Enqueue(ctx context.Context, jobType string, payload any) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}

	err = q.rdb.XGroupCreateMkStream(ctx, Stream, Group, "$").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return "", fmt.Errorf("create consumer group: %w", err)
	}

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)

	// Status ditulis sebelum XADD agar worker selalu menemukan hash-nya.
	_, err = q.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, StatusKey(id), map[string]any{
			"type": jobType, "status": "queued", "progress": 0, "message": "",
			"attempts": 0, "created_at": now, "updated_at": now,
		})
		p.Expire(ctx, StatusKey(id), q.ttl)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("write job status: %w", err)
	}

	err = q.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: Stream,
		Values: map[string]any{"id": id, "type": jobType, "payload": string(body)},
	}).Err()
	if err != nil {
		return "", fmt.Errorf("enqueue job: %w", err)
	}
	return id, nil
}

// Get membaca status job; ok=false jika job tidak ada atau sudah kedaluwarsa.
func (q *Queue) Get(ctx context.Context, id string) (Status, bool, error) {
	h, err := q.rdb.HGetAll(ctx, StatusKey(id)).Result()
	if err != nil {
		return Status{}, false, err
	}
	if len(h) == 0 {
		return Status{}, false, nil
	}
	progress, _ := strconv.Atoi(h["progress"])
	attempts, _ := strconv.Atoi(h["attempts"])
	return Status{
		ID: id, Type: h["type"], Status: h["status"], Progress: progress,
		Message: h["message"], Attempts: attempts,
		CreatedAt: h["created_at"], UpdatedAt: h["updated_at"],
	}, true, nil
}

// Cancel memasang tanda batal untuk job id; worker yang menghentikan dan membersihkan job.
func (q *Queue) Cancel(ctx context.Context, id string) error {
	if err := q.rdb.Set(ctx, CancelKey(id), "1", q.ttl).Err(); err != nil {
		return fmt.Errorf("set cancel flag: %w", err)
	}
	return nil
}
