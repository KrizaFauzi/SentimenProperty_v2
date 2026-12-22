package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mail"
)

// Daftar, masuk, verifikasi email, dan atur ulang sandi (prompt/Feature-BE/AUTH_DB.md).
//
// Daftar, kirim ulang, dan lupa sandi selalu menjawab 202 {} yang sama, terdaftar atau tidak; email dikirim di
// latar belakang agar waktu respons juga tidak membocorkan ada/tidaknya akun.

// AccountStore menyimpan akun sandi dan token email (implementasi: auth.Store).
type AccountStore interface {
	UserByEmail(ctx context.Context, email string) (auth.Account, bool, error)
	SavePendingUser(ctx context.Context, in auth.SignupInput, passwordHash string) (auth.User, bool, error)
	CreateEmailToken(ctx context.Context, userID, purpose, tokenHash string, expiresAt time.Time) error
	VerifyEmail(ctx context.Context, tokenHash string, now time.Time) (auth.User, auth.VerifyResult, error)
	ResetPassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (auth.User, bool, error)
}

// RateLimiter menghitung percobaan per key (implementasi: ratelimit.Limiter).
type RateLimiter interface {
	Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
	Undo(ctx context.Context, key string) error
}

const (
	maxAuthBody = 4 << 10
	mailTimeout = 15 * time.Second

	loginWindow   = 15 * time.Minute
	loginPerEmail = 5
	loginPerIP    = 20
	mailWindow    = time.Hour
	mailPerEmail  = 3
	mailPerIP     = 10
	resetWindow   = time.Hour
	resetPerIP    = 20

	verifiedNoticePath = "/login?notice=verified"
	verifyInvalidPath  = "/login?error=verify_invalid"
)

var accepted = struct{}{}

// decodeAuthBody membaca body JSON ≤ 4 KiB; rusak/terlalu besar → 400 invalid_input.
func decodeAuthBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeFieldErrors(w, nil)
		return false
	}
	return true
}

// clientIP: header IP dari proxy terdepan (ipHeader; backend hanya bisa dijangkau lewat proxy / 127.0.0.1), lalu
// RemoteAddr. Header lain kiriman klien diabaikan.
func (h *authHandlers) clientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get(h.ipHeader)); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func (h *authHandlers) requireMailer(w http.ResponseWriter) bool {
	if h.mailer == nil {
		writeError(w, http.StatusServiceUnavailable, "email_unconfigured", "pengiriman email belum diatur di server")
		return false
	}
	return true
}

// hitAll menambah hitungan semua key; false bila salah satu melewati batas. Galat Redis → izinkan + log.
func (h *authHandlers) hitAll(ctx context.Context, window time.Duration, keys map[string]int) bool {
	if h.limiter == nil {
		return true
	}
	ok := true
	for key, limit := range keys {
		allowed, err := h.limiter.Hit(ctx, key, limit, window)
		if err != nil {
			slog.Error("rate limit", "err", err)
			continue
		}
		ok = ok && allowed
	}
	return ok
}

// undoAll mengembalikan satu hitungan tiap key. Galat Redis hanya ke log.
func (h *authHandlers) undoAll(ctx context.Context, keys map[string]int) {
	if h.limiter == nil {
		return
	}
	for key := range keys {
		if err := h.limiter.Undo(ctx, key); err != nil {
			slog.Error("rate limit undo", "err", err)
		}
	}
}

func (h *authHandlers) mailAllowed(r *http.Request, email string) bool {
	return h.hitAll(r.Context(), mailWindow, map[string]int{
		"mail:email:" + email:      mailPerEmail,
		"mail:ip:" + h.clientIP(r): mailPerIP,
	})
}

func (h *authHandlers) loginKeys(r *http.Request, email string) map[string]int {
	return map[string]int{"login:email:" + email: loginPerEmail, "login:ip:" + h.clientIP(r): loginPerIP}
}

// send mengirim email di latar belakang; galat hanya ke log (tanpa alamat email).
func (h *authHandlers) send(userID string, m mail.Message) {
	h.runBackground(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		if err := h.mailer.Send(ctx, m); err != nil {
			slog.Error("send mail", "user_id", userID, "subject", m.Subject, "err", err)
		}
	})
}

// sendToken membuat token email untuk u lalu mengirim tautannya.
func (h *authHandlers) sendToken(ctx context.Context, u auth.User, purpose string) error {
	token, hash, err := auth.NewToken()
	if err != nil {
		return err
	}
	ttl := auth.VerifyTTL
	if purpose == auth.PurposeReset {
		ttl = auth.ResetTTL
	}
	if err := h.accounts.CreateEmailToken(ctx, u.ID, purpose, hash, h.now().Add(ttl)); err != nil {
		return err
	}
	q := "?token=" + url.QueryEscape(token)
	if purpose == auth.PurposeReset {
		h.send(u.ID, mail.ResetPassword(u.Email, u.Name, h.baseURL+"/reset-password"+q))
	} else {
		h.send(u.ID, mail.VerifyEmail(u.Email, u.Name, h.baseURL+"/api/auth/verify"+q))
	}
	return nil
}

func accountUnavailable(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "account_unavailable", "akun tidak dapat diproses")
}

// signup: POST /api/auth/signup {name, email, company, password}.
func (h *authHandlers) signup(w http.ResponseWriter, r *http.Request) {
	if !h.requireMailer(w) {
		return
	}
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Company  string `json:"company"`
		Password string `json:"password"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}
	in := auth.SignupInput{Name: body.Name, Email: body.Email, Company: body.Company, Password: body.Password}
	if errs := auth.ValidateSignup(in); len(errs) > 0 {
		writeFieldErrors(w, errs)
		return
	}
	in.Email = auth.NormalizeEmail(in.Email)
	if !h.mailAllowed(r, in.Email) {
		writeError(w, http.StatusTooManyRequests, "too_many_requests", "terlalu banyak permintaan email")
		return
	}
	// Hash selalu dibuat (juga untuk email yang sudah terdaftar) agar waktu respons sama.
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		accountUnavailable(w, "hash password", err)
		return
	}
	u, verified, err := h.accounts.SavePendingUser(r.Context(), in, hash)
	if err != nil {
		accountUnavailable(w, "save pending user", err)
		return
	}
	if verified {
		h.send(u.ID, mail.AccountExists(u.Email, u.Name, h.baseURL+"/login", h.baseURL+"/forgot-password"))
	} else if err := h.sendToken(r.Context(), u, auth.PurposeVerify); err != nil {
		accountUnavailable(w, "create verify token", err)
		return
	}
	writeJSON(w, http.StatusAccepted, accepted)
}

// emailRequest membaca {email} untuk kirim ulang / lupa sandi. false = respons sudah ditulis.
func (h *authHandlers) emailRequest(w http.ResponseWriter, r *http.Request) (auth.Account, bool, bool) {
	if !h.requireMailer(w) {
		return auth.Account{}, false, false
	}
	var body struct {
		Email string `json:"email"`
	}
	if !decodeAuthBody(w, r, &body) {
		return auth.Account{}, false, false
	}
	if msg := auth.ValidateEmail(body.Email); msg != "" {
		writeFieldErrors(w, map[string]string{"email": msg})
		return auth.Account{}, false, false
	}
	email := auth.NormalizeEmail(body.Email)
	if !h.mailAllowed(r, email) {
		writeError(w, http.StatusTooManyRequests, "too_many_requests", "terlalu banyak permintaan email")
		return auth.Account{}, false, false
	}
	acc, found, err := h.accounts.UserByEmail(r.Context(), email)
	if err != nil {
		accountUnavailable(w, "find user by email", err)
		return auth.Account{}, false, false
	}
	return acc, found, true
}

// resend: POST /api/auth/verify/resend {email}. Hanya akun sandi yang belum terverifikasi yang dikirimi.
func (h *authHandlers) resend(w http.ResponseWriter, r *http.Request) {
	acc, found, ok := h.emailRequest(w, r)
	if !ok {
		return
	}
	if found && !acc.Verified && acc.PasswordHash != "" {
		if err := h.sendToken(r.Context(), acc.User, auth.PurposeVerify); err != nil {
			accountUnavailable(w, "create verify token", err)
			return
		}
	}
	writeJSON(w, http.StatusAccepted, accepted)
}

// forgot: POST /api/auth/password/forgot {email}. Semua akun (juga Google-only) boleh membuat sandi.
func (h *authHandlers) forgot(w http.ResponseWriter, r *http.Request) {
	acc, found, ok := h.emailRequest(w, r)
	if !ok {
		return
	}
	if found {
		if err := h.sendToken(r.Context(), acc.User, auth.PurposeReset); err != nil {
			accountUnavailable(w, "create reset token", err)
			return
		}
	}
	writeJSON(w, http.StatusAccepted, accepted)
}

// login: POST /api/auth/login {email, password}.
func (h *authHandlers) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}
	fields := map[string]string{}
	if msg := auth.ValidateEmail(body.Email); msg != "" {
		fields["email"] = msg
	}
	if body.Password == "" {
		fields["password"] = "Isi kata sandi Anda."
	}
	if len(fields) > 0 {
		writeFieldErrors(w, fields)
		return
	}
	email := auth.NormalizeEmail(body.Email)
	// Dihitung sebelum sandi diperiksa, agar request paralel tidak lolos dari batas; masuk yang berhasil
	// mengembalikan hitungannya.
	keys := h.loginKeys(r, email)
	if !h.hitAll(r.Context(), loginWindow, keys) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "terlalu banyak percobaan masuk")
		return
	}
	acc, found, err := h.accounts.UserByEmail(r.Context(), email)
	if err != nil {
		accountUnavailable(w, "find user by email", err)
		return
	}
	match := false
	if found && acc.PasswordHash != "" {
		match, err = auth.VerifyPassword(acc.PasswordHash, body.Password)
		if err != nil {
			slog.Error("verify password", "user_id", acc.ID, "err", err)
		}
	} else {
		auth.DummyVerify(body.Password)
	}
	if !match {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email atau kata sandi salah")
		return
	}
	if !acc.Verified {
		writeError(w, http.StatusForbidden, "email_unverified", "email belum diverifikasi")
		return
	}
	if err := h.startSession(w, r, acc.ID); err != nil {
		slog.Error("create session", "err", err)
		writeError(w, http.StatusInternalServerError, "session_unavailable", "sesi tidak dapat dibuat")
		return
	}
	h.undoAll(r.Context(), keys)
	writeJSON(w, http.StatusOK, acc.User)
}

// verify: GET /api/auth/verify?token= (tautan di email verifikasi). Sengaja tidak membuat sesi: orang lain bisa
// saja mendaftar (atau menimpa pendaftaran yang belum terverifikasi) dengan email ini lebih dulu dan memegang
// sandinya, jadi pemilik email tetap harus masuk dengan sandi. Ini juga mencegah pemindai tautan email mendapat sesi.
func (h *authHandlers) verify(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Redirect(w, r, verifyInvalidPath, http.StatusFound)
		return
	}
	_, res, err := h.accounts.VerifyEmail(r.Context(), auth.HashToken(token), h.now())
	if err != nil {
		slog.Error("verify email", "err", err)
		http.Redirect(w, r, verifyInvalidPath, http.StatusFound)
		return
	}
	switch res {
	case auth.VerifyOK, auth.VerifyAlreadyUsed:
		// Dipakai kedua kali (mis. pemindai tautan lebih dulu): email tetap terverifikasi.
		http.Redirect(w, r, verifiedNoticePath, http.StatusFound)
	default:
		http.Redirect(w, r, verifyInvalidPath, http.StatusFound)
	}
}

// reset: POST /api/auth/password/reset {token, password}.
func (h *authHandlers) reset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeAuthBody(w, r, &body) {
		return
	}
	if msg := auth.ValidatePassword(body.Password); msg != "" {
		writeFieldErrors(w, map[string]string{"password": msg})
		return
	}
	invalid := func() {
		writeError(w, http.StatusBadRequest, "invalid_token", "tautan sudah tidak berlaku")
	}
	if body.Token == "" {
		invalid()
		return
	}
	// Tiap permintaan menjalankan argon2: batasi per IP agar token asal-asalan tidak membakar CPU/memori.
	if !h.hitAll(r.Context(), resetWindow, map[string]int{"reset:ip:" + h.clientIP(r): resetPerIP}) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "terlalu banyak percobaan")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		accountUnavailable(w, "hash password", err)
		return
	}
	u, ok, err := h.accounts.ResetPassword(r.Context(), auth.HashToken(body.Token), hash, h.now())
	if err != nil {
		accountUnavailable(w, "reset password", err)
		return
	}
	if !ok {
		invalid()
		return
	}
	if err := h.startSession(w, r, u.ID); err != nil {
		slog.Error("create session", "err", err)
		writeError(w, http.StatusInternalServerError, "session_unavailable", "sesi tidak dapat dibuat")
		return
	}
	writeJSON(w, http.StatusOK, u)
}
