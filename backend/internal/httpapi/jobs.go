package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
)

// JobQueue adalah antrean job yang dipakai handler job.
type JobQueue interface {
	Enqueue(ctx context.Context, jobType string, payload any) (string, error)
	Get(ctx context.Context, id string) (queue.Status, bool, error)
	Cancel(ctx context.Context, id string) error
}

func enqueuePingHandler(jobs JobQueue) func(http.ResponseWriter, *http.Request, auth.User) {
	return func(w http.ResponseWriter, r *http.Request, _ auth.User) {
		id, err := jobs.Enqueue(r.Context(), "ping", map[string]any{})
		if err != nil {
			slog.Error("enqueue ping", "err", err)
			writeError(w, http.StatusInternalServerError, "queue_unavailable", "antrean job tidak tersedia")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
	}
}

func getJobHandler(jobs JobQueue) func(http.ResponseWriter, *http.Request, auth.User) {
	return func(w http.ResponseWriter, r *http.Request, _ auth.User) {
		st, ok, err := jobs.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			slog.Error("get job", "err", err)
			writeError(w, http.StatusInternalServerError, "queue_unavailable", "antrean job tidak tersedia")
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "job_not_found", "job tidak ditemukan atau sudah kedaluwarsa")
			return
		}
		writeJSON(w, http.StatusOK, st)
	}
}
