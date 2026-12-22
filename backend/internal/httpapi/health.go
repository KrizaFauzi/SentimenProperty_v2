package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// HealthCheck memeriksa satu dependensi; nil berarti sehat.
type HealthCheck func(ctx context.Context) error

const checkTimeout = 2 * time.Second

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func healthHandler(checks map[string]HealthCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp := healthResponse{Status: "ok", Checks: make(map[string]string, len(checks))}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for name, check := range checks {
			wg.Go(func() {
				ctx, cancel := context.WithTimeout(r.Context(), checkTimeout)
				defer cancel()
				result := "ok"
				if err := check(ctx); err != nil {
					// Detail error hanya ke log: respons publik tidak boleh membocorkan host/IP internal.
					slog.Warn("health check failed", "check", name, "err", err)
					result = "unavailable"
				}
				mu.Lock()
				defer mu.Unlock()
				resp.Checks[name] = result
				if result != "ok" {
					resp.Status = "degraded"
				}
			})
		}
		wg.Wait()

		status := http.StatusOK
		if resp.Status != "ok" {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, resp)
	}
}
