package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
)

// requireUser hanya meneruskan permintaan yang membawa cookie sesi valid; selain itu 401
// (atau 500 bila sesi tidak bisa diperiksa).
func requireUser(s SessionStore, now func() time.Time, next func(http.ResponseWriter, *http.Request, auth.User)) http.HandlerFunc {
	if now == nil {
		now = time.Now
	}
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil || c.Value == "" {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "belum masuk")
			return
		}
		user, ok, err := s.UserBySession(r.Context(), auth.HashToken(c.Value), now())
		if err != nil {
			slog.Error("find session", "err", err)
			writeError(w, http.StatusInternalServerError, "session_unavailable", "sesi tidak dapat diperiksa")
			return
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "belum masuk")
			return
		}
		next(w, r, user)
	}
}
