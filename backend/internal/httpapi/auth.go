package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mail"
)

const (
	sessionCookieName = "sp_session"
	// oauthCookieName menyimpan "state.verifier" selama pengguna di halaman Google.
	oauthCookieName = "sp_oauth"
	oauthCookiePath = "/api/auth/google"
	oauthCookieAge  = 10 * time.Minute

	afterLoginPath        = "/dashboard"
	loginFailedPath       = "/login?error=google"
	loginUnconfiguredPath = "/login?error=google_unconfigured"
)

// GoogleAuth adalah alur OAuth Google (implementasi: auth.Google).
type GoogleAuth interface {
	AuthURL(state, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (auth.Profile, error)
}

// SessionStore menyimpan pengguna dan sesi login (implementasi: auth.Store).
type SessionStore interface {
	UpsertUser(ctx context.Context, p auth.Profile) (auth.User, error)
	CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	UserBySession(ctx context.Context, tokenHash string, now time.Time) (auth.User, bool, error)
	DeleteSession(ctx context.Context, tokenHash string) error
}

type authHandlers struct {
	google   GoogleAuth
	sessions SessionStore
	ttl      time.Duration
	now      func() time.Time
	// Email + sandi (auth_password.go).
	accounts      AccountStore
	mailer        mail.Sender
	limiter       RateLimiter
	baseURL       string
	runBackground func(func())
	ipHeader      string
}

func newAuthHandlers(d Deps) *authHandlers {
	h := &authHandlers{
		google: d.Google, sessions: d.Sessions, ttl: d.SessionTTL, now: d.Now,
		accounts: d.Accounts, mailer: d.Mailer, limiter: d.Limiter, baseURL: d.AppBaseURL, runBackground: d.RunBackground,
		ipHeader: d.ClientIPHeader,
	}
	if h.ipHeader == "" {
		h.ipHeader = "X-Real-IP"
	}
	if h.now == nil {
		h.now = time.Now
	}
	if h.runBackground == nil {
		h.runBackground = func(f func()) { go f() }
	}
	if h.ttl == 0 {
		h.ttl = auth.SessionTTL
	}
	return h
}

// isHTTPS: di belakang proxy TLS (domain publik) r.TLS nil, jadi ikut X-Forwarded-Proto.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func setCookie(w http.ResponseWriter, r *http.Request, name, value, path string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// start mengarahkan browser ke halaman persetujuan Google.
func (h *authHandlers) start(w http.ResponseWriter, r *http.Request) {
	if h.google == nil {
		http.Redirect(w, r, loginUnconfiguredPath, http.StatusFound)
		return
	}
	state, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	setCookie(w, r, oauthCookieName, state+"."+verifier, oauthCookiePath, int(oauthCookieAge.Seconds()))
	http.Redirect(w, r, h.google.AuthURL(state, verifier), http.StatusFound)
}

// callback menerima pengguna kembali dari Google, menyimpan akun, dan membuat sesi.
func (h *authHandlers) callback(w http.ResponseWriter, r *http.Request) {
	setCookie(w, r, oauthCookieName, "", oauthCookiePath, -1)
	fail := func(reason string, args ...any) {
		slog.Warn("google login failed", append([]any{"reason", reason}, args...)...)
		http.Redirect(w, r, loginFailedPath, http.StatusFound)
	}

	if h.google == nil {
		fail("unconfigured")
		return
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		fail("provider_error", "error", e)
		return
	}
	c, err := r.Cookie(oauthCookieName)
	if err != nil {
		fail("missing_state_cookie")
		return
	}
	state, verifier, ok := strings.Cut(c.Value, ".")
	if !ok || state == "" || verifier == "" || q.Get("state") != state {
		fail("state_mismatch")
		return
	}
	code := q.Get("code")
	if code == "" {
		fail("missing_code")
		return
	}

	profile, err := h.google.Exchange(r.Context(), code, verifier)
	if err != nil {
		fail("exchange", "err", err)
		return
	}
	if !profile.EmailVerified {
		fail("email_unverified")
		return
	}
	user, err := h.sessions.UpsertUser(r.Context(), profile)
	if err != nil {
		fail("upsert_user", "err", err)
		return
	}
	if err := h.startSession(w, r, user.ID); err != nil {
		fail("create_session", "err", err)
		return
	}
	http.Redirect(w, r, afterLoginPath, http.StatusFound)
}

// startSession membuat sesi baru untuk userID dan memasang cookie sp_session.
func (h *authHandlers) startSession(w http.ResponseWriter, r *http.Request, userID string) error {
	token, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if err := h.sessions.CreateSession(r.Context(), userID, hash, h.now().Add(h.ttl)); err != nil {
		return err
	}
	setCookie(w, r, sessionCookieName, token, "/", int(h.ttl.Seconds()))
	return nil
}

// me mengembalikan pengguna yang sedang login.
func (h *authHandlers) me(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "belum masuk")
		return
	}
	user, ok, err := h.sessions.UserBySession(r.Context(), auth.HashToken(c.Value), h.now())
	if err != nil {
		slog.Error("find session", "err", err)
		writeError(w, http.StatusInternalServerError, "session_unavailable", "sesi tidak dapat diperiksa")
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "belum masuk")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// logout menghapus sesi dan cookie-nya. Cookie selalu dihapus, juga saat database gagal,
// agar browser ini tidak lagi memakai sesi tersebut.
func (h *authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	setCookie(w, r, sessionCookieName, "", "/", -1)
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if err := h.sessions.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			slog.Error("delete session", "err", err)
			writeError(w, http.StatusInternalServerError, "session_unavailable", "sesi tidak dapat dihapus")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
