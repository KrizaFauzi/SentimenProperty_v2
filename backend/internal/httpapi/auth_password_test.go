package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mail"
)

// --- palsu ---

type fakeToken struct {
	userID, purpose string
	used            bool
}

type fakeAccounts struct {
	byEmail map[string]auth.Account
	tokens  map[string]*fakeToken
	nextID  int
	err     error
}

func newFakeAccounts() *fakeAccounts {
	return &fakeAccounts{byEmail: map[string]auth.Account{}, tokens: map[string]*fakeToken{}}
}

func (f *fakeAccounts) add(email, password string, verified bool) auth.Account {
	f.nextID++
	a := auth.Account{User: auth.User{ID: "u" + string(rune('0'+f.nextID)), Email: email, Name: "Ani"}, Verified: verified}
	if password != "" {
		h, err := auth.HashPassword(password)
		if err != nil {
			panic(err)
		}
		a.PasswordHash = h
	}
	f.byEmail[email] = a
	return a
}

func (f *fakeAccounts) byID(id string) (auth.Account, bool) {
	for _, a := range f.byEmail {
		if a.ID == id {
			return a, true
		}
	}
	return auth.Account{}, false
}

func (f *fakeAccounts) UserByEmail(_ context.Context, email string) (auth.Account, bool, error) {
	a, ok := f.byEmail[email]
	return a, ok, f.err
}

func (f *fakeAccounts) SavePendingUser(_ context.Context, in auth.SignupInput, passwordHash string) (auth.User, bool, error) {
	if f.err != nil {
		return auth.User{}, false, f.err
	}
	email := auth.NormalizeEmail(in.Email)
	if a, ok := f.byEmail[email]; ok && a.Verified {
		return a.User, true, nil
	}
	a, ok := f.byEmail[email]
	if !ok {
		f.nextID++
		a.ID = "u" + string(rune('0'+f.nextID))
	}
	a.Email, a.Name, a.PasswordHash = email, in.Name, passwordHash
	f.byEmail[email] = a
	return a.User, false, nil
}

func (f *fakeAccounts) CreateEmailToken(_ context.Context, userID, purpose, tokenHash string, _ time.Time) error {
	f.tokens[tokenHash] = &fakeToken{userID: userID, purpose: purpose}
	return f.err
}

func (f *fakeAccounts) VerifyEmail(_ context.Context, tokenHash string, _ time.Time) (auth.User, auth.VerifyResult, error) {
	t, ok := f.tokens[tokenHash]
	if !ok || t.purpose != auth.PurposeVerify {
		return auth.User{}, auth.VerifyInvalid, f.err
	}
	a, _ := f.byID(t.userID)
	if t.used {
		return a.User, auth.VerifyAlreadyUsed, f.err
	}
	t.used, a.Verified = true, true
	f.byEmail[a.Email] = a
	return a.User, auth.VerifyOK, f.err
}

func (f *fakeAccounts) ResetPassword(_ context.Context, tokenHash, passwordHash string, _ time.Time) (auth.User, bool, error) {
	t, ok := f.tokens[tokenHash]
	if !ok || t.purpose != auth.PurposeReset || t.used {
		return auth.User{}, false, f.err
	}
	a, _ := f.byID(t.userID)
	t.used, a.PasswordHash, a.Verified = true, passwordHash, true
	f.byEmail[a.Email] = a
	return a.User, true, f.err
}

type fakeMailer struct {
	sent []mail.Message
	err  error
}

func (f *fakeMailer) Send(_ context.Context, m mail.Message) error {
	f.sent = append(f.sent, m)
	return f.err
}

type fakeLimiter struct {
	deny   map[string]bool // awalan key yang ditolak
	hits   []string
	undone []string
	err    error
}

func (f *fakeLimiter) denied(key string) bool {
	for p := range f.deny {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

func (f *fakeLimiter) Undo(_ context.Context, key string) error {
	f.undone = append(f.undone, key)
	return f.err
}

func (f *fakeLimiter) Hit(_ context.Context, key string, _ int, _ time.Duration) (bool, error) {
	f.hits = append(f.hits, key)
	return !f.denied(key), f.err
}

type pwEnv struct {
	accounts *fakeAccounts
	sessions *fakeSessions
	mailer   *fakeMailer
	limiter  *fakeLimiter
	router   http.Handler
}

func newPwEnv(t *testing.T, opts ...func(*Deps)) *pwEnv {
	t.Helper()
	e := &pwEnv{accounts: newFakeAccounts(), sessions: newFakeSessions(), mailer: &fakeMailer{}, limiter: &fakeLimiter{deny: map[string]bool{}}}
	d := authDeps(nil, e.sessions)
	d.Accounts, d.Mailer, d.Limiter = e.accounts, e.mailer, e.limiter
	d.AppBaseURL = "http://app.test"
	d.RunBackground = func(f func()) { f() }
	for _, o := range opts {
		o(&d)
	}
	e.router = NewRouter(d)
	return e
}

func (e *pwEnv) do(method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Real-IP", "10.0.0.1")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

// setSession mengembalikan cookie sp_session yang dipasang respons (bukan penghapusan), atau nil.
func setSession(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName && c.Value != "" {
			return c
		}
	}
	return nil
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var body struct {
		Error struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return body.Error.Code, body.Error.Fields
}

// tokenFrom mengambil ?token= dari tautan di isi email.
func tokenFrom(t *testing.T, m mail.Message, path string) string {
	t.Helper()
	i := strings.Index(m.Body, "http://app.test"+path+"?token=")
	if i < 0 {
		t.Fatalf("email tanpa tautan %s:\n%s", path, m.Body)
	}
	link := strings.Fields(m.Body[i:])[0]
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("token")
}

const signupBody = `{"name":"Ani","email":" Ani@X.com ","company":"PT A","password":"rahasia123"}`

// --- daftar ---

func TestSignup_SendsVerification(t *testing.T) {
	e := newPwEnv(t)
	rec := e.do("POST", "/api/auth/signup", signupBody)
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if len(e.mailer.sent) != 1 || e.mailer.sent[0].To != "ani@x.com" || e.mailer.sent[0].Subject != "Verifikasi email Sentimen Properti" {
		t.Fatalf("sent = %+v", e.mailer.sent)
	}
	tok := tokenFrom(t, e.mailer.sent[0], "/api/auth/verify")
	if ft := e.accounts.tokens[auth.HashToken(tok)]; ft == nil || ft.purpose != auth.PurposeVerify {
		t.Fatalf("token tidak tersimpan sebagai hash: %+v", e.accounts.tokens)
	}
	a := e.accounts.byEmail["ani@x.com"]
	if ok, _ := auth.VerifyPassword(a.PasswordHash, "rahasia123"); !ok {
		t.Fatal("hash sandi tersimpan tidak cocok")
	}
}

func TestSignup_ExistingVerifiedSameResponse(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "", true)
	rec := e.do("POST", "/api/auth/signup", signupBody)
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if len(e.mailer.sent) != 1 || e.mailer.sent[0].Subject != "Akun Sentimen Properti Anda sudah ada" {
		t.Fatalf("sent = %+v", e.mailer.sent)
	}
	if !strings.Contains(e.mailer.sent[0].Body, "http://app.test/forgot-password") {
		t.Fatalf("isi = %s", e.mailer.sent[0].Body)
	}
}

func TestSignup_InvalidInput(t *testing.T) {
	e := newPwEnv(t)
	rec := e.do("POST", "/api/auth/signup", `{"name":"","email":"ani@","company":"","password":"123"}`)
	code, fields := errCode(t, rec)
	if rec.Code != http.StatusBadRequest || code != "invalid_input" ||
		fields["name"] != "Isi nama lengkap Anda." || fields["email"] == "" || fields["password"] != "Kata sandi minimal 8 karakter." {
		t.Fatalf("status = %d, code = %s, fields = %v", rec.Code, code, fields)
	}
	if len(e.mailer.sent) != 0 {
		t.Fatal("email terkirim untuk isian salah")
	}
}

func TestSignup_MailerUnconfigured(t *testing.T) {
	e := newPwEnv(t, func(d *Deps) { d.Mailer = nil })
	rec := e.do("POST", "/api/auth/signup", signupBody)
	if code, _ := errCode(t, rec); rec.Code != http.StatusServiceUnavailable || code != "email_unconfigured" {
		t.Fatalf("status = %d, code = %s", rec.Code, code)
	}
}

func TestSignup_RateLimited(t *testing.T) {
	e := newPwEnv(t)
	e.limiter.deny["mail:email:"] = true
	rec := e.do("POST", "/api/auth/signup", signupBody)
	if code, _ := errCode(t, rec); rec.Code != http.StatusTooManyRequests || code != "too_many_requests" {
		t.Fatalf("status = %d, code = %s", rec.Code, code)
	}
	if len(e.mailer.sent) != 0 {
		t.Fatal("email terkirim walau dibatasi")
	}
}

func TestSignup_MailerErrorStillAccepted(t *testing.T) {
	e := newPwEnv(t)
	e.mailer.err = errors.New("smtp mati")
	if rec := e.do("POST", "/api/auth/signup", signupBody); rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestSignup_LimiterErrorAllows(t *testing.T) {
	e := newPwEnv(t)
	e.limiter.err = errors.New("redis mati")
	if rec := e.do("POST", "/api/auth/signup", signupBody); rec.Code != http.StatusAccepted || len(e.mailer.sent) != 1 {
		t.Fatalf("status = %d, sent = %d", rec.Code, len(e.mailer.sent))
	}
}

// --- kirim ulang & lupa sandi ---

func TestResend(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("belum@x.com", "rahasia123", false)
	e.accounts.add("sudah@x.com", "rahasia123", true)
	for _, c := range []struct {
		email string
		sent  int
	}{{"Belum@X.com", 1}, {"sudah@x.com", 1}, {"tidak@ada.com", 1}} {
		rec := e.do("POST", "/api/auth/verify/resend", `{"email":"`+c.email+`"}`)
		if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != "{}" {
			t.Fatalf("%s: status = %d", c.email, rec.Code)
		}
		if len(e.mailer.sent) != c.sent {
			t.Fatalf("%s: sent = %d, mau %d", c.email, len(e.mailer.sent), c.sent)
		}
	}
	if e.mailer.sent[0].To != "belum@x.com" {
		t.Fatalf("sent = %+v", e.mailer.sent)
	}
}

func TestForgot(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("google@x.com", "", true)
	rec := e.do("POST", "/api/auth/password/forgot", `{"email":"Google@x.com"}`)
	if rec.Code != http.StatusAccepted || len(e.mailer.sent) != 1 || e.mailer.sent[0].Subject != "Atur ulang kata sandi Sentimen Properti" {
		t.Fatalf("status = %d, sent = %+v", rec.Code, e.mailer.sent)
	}
	tokenFrom(t, e.mailer.sent[0], "/reset-password")
	rec = e.do("POST", "/api/auth/password/forgot", `{"email":"tidak@ada.com"}`)
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != "{}" || len(e.mailer.sent) != 1 {
		t.Fatalf("tak dikenal: status = %d, sent = %d", rec.Code, len(e.mailer.sent))
	}
	rec = e.do("POST", "/api/auth/password/forgot", `{"email":"bukan-email"}`)
	if code, fields := errCode(t, rec); rec.Code != http.StatusBadRequest || code != "invalid_input" || fields["email"] == "" {
		t.Fatalf("isian salah: %d %s %v", rec.Code, code, fields)
	}
}

// --- masuk ---

func TestLogin_Success(t *testing.T) {
	e := newPwEnv(t)
	a := e.accounts.add("ani@x.com", "rahasia123", true)
	rec := e.do("POST", "/api/auth/login", `{"email":"ani@x.com","password":"rahasia123"}`)
	if rec.Code != http.StatusOK || setSession(rec) == nil {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var u auth.User
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil || u.ID != a.ID {
		t.Fatalf("user = %+v, %v", u, err)
	}
	if _, ok := e.sessions.sessions[auth.HashToken(setSession(rec).Value)]; !ok {
		t.Fatal("sesi tidak tersimpan")
	}
}

func TestLogin_NormalizesEmail(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "rahasia123", true)
	if rec := e.do("POST", "/api/auth/login", `{"email":" Ani@X.com ","password":"rahasia123"}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestLogin_InvalidCredentials(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "rahasia123", true)
	e.accounts.add("google@x.com", "", true)
	for _, body := range []string{
		`{"email":"ani@x.com","password":"salah-sandi"}`,
		`{"email":"tidak@ada.com","password":"rahasia123"}`,
		`{"email":"google@x.com","password":"rahasia123"}`,
	} {
		e.limiter.hits = nil
		rec := e.do("POST", "/api/auth/login", body)
		if code, _ := errCode(t, rec); rec.Code != http.StatusUnauthorized || code != "invalid_credentials" {
			t.Fatalf("%s: status = %d, code = %s", body, rec.Code, code)
		}
		if len(e.limiter.hits) != 2 || setSession(rec) != nil {
			t.Fatalf("%s: hits = %v", body, e.limiter.hits)
		}
	}
}

func TestLogin_Unverified(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "rahasia123", false)
	rec := e.do("POST", "/api/auth/login", `{"email":"ani@x.com","password":"rahasia123"}`)
	if code, _ := errCode(t, rec); rec.Code != http.StatusForbidden || code != "email_unverified" || setSession(rec) != nil {
		t.Fatalf("status = %d, code = %s", rec.Code, code)
	}
	rec = e.do("POST", "/api/auth/login", `{"email":"ani@x.com","password":"salah-sandi"}`)
	if code, _ := errCode(t, rec); code != "invalid_credentials" {
		t.Fatalf("sandi salah pada akun belum terverifikasi: %s", code)
	}
}

func TestLogin_RateLimited(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "rahasia123", true)
	e.limiter.deny["login:ip:"] = true
	rec := e.do("POST", "/api/auth/login", `{"email":"ani@x.com","password":"rahasia123"}`)
	if code, _ := errCode(t, rec); rec.Code != http.StatusTooManyRequests || code != "too_many_attempts" || setSession(rec) != nil {
		t.Fatalf("status = %d, code = %s", rec.Code, code)
	}
}

// Percobaan dihitung sebelum sandi diperiksa (request paralel tidak lolos dari batas); masuk yang berhasil
// mengembalikan hitungannya, jadi yang tersisa hanya percobaan gagal.
func TestLogin_CountsBeforeVerifyAndForgivesSuccess(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "rahasia123", true)
	rec := e.do("POST", "/api/auth/login", `{"email":"ani@x.com","password":"rahasia123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(e.limiter.hits) != 2 || !sameKeys(e.limiter.undone, e.limiter.hits) {
		t.Fatalf("hits = %v, undone = %v", e.limiter.hits, e.limiter.undone)
	}
}

// Di belakang tunnel/CDN, IP klien ada di header proxy itu; X-Real-IP kiriman klien diabaikan.
func TestClientIP_ConfiguredHeader(t *testing.T) {
	e := newPwEnv(t, func(d *Deps) { d.ClientIPHeader = "CF-Connecting-IP" })
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"a@x.com","password":"salah-sandi"}`))
	req.Header.Set("X-Real-IP", "10.0.0.1")
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	e.router.ServeHTTP(httptest.NewRecorder(), req)
	if !slices.Contains(e.limiter.hits, "login:ip:203.0.113.9") {
		t.Fatalf("hits = %v", e.limiter.hits)
	}
}

func sameKeys(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, k := range got {
		seen[k] = true
	}
	for _, k := range want {
		if !seen[k] {
			return false
		}
	}
	return true
}

func TestReset_RateLimited(t *testing.T) {
	e := newPwEnv(t)
	e.limiter.deny["reset:ip:"] = true
	rec := e.do("POST", "/api/auth/password/reset", `{"token":"apa-saja","password":"sandi-baru-1"}`)
	if code, _ := errCode(t, rec); rec.Code != http.StatusTooManyRequests || code != "too_many_attempts" {
		t.Fatalf("status = %d, code = %s", rec.Code, code)
	}
}

func TestLogin_InvalidInput(t *testing.T) {
	e := newPwEnv(t)
	rec := e.do("POST", "/api/auth/login", `{"email":"","password":""}`)
	if code, fields := errCode(t, rec); rec.Code != http.StatusBadRequest || code != "invalid_input" ||
		fields["email"] != "Isi email Anda." || fields["password"] != "Isi kata sandi Anda." {
		t.Fatalf("status = %d, code = %s, fields = %v", rec.Code, code, fields)
	}
}

// --- verifikasi ---

func TestVerify(t *testing.T) {
	e := newPwEnv(t)
	e.do("POST", "/api/auth/signup", signupBody)
	tok := tokenFrom(t, e.mailer.sent[0], "/api/auth/verify")

	// Verifikasi tidak membuat sesi: pemilik email tetap harus membuktikan sandinya (orang lain bisa saja
	// mendaftar atau menimpa pendaftaran dengan email ini lebih dulu).
	rec := e.do("GET", "/api/auth/verify?token="+url.QueryEscape(tok), "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?notice=verified" || setSession(rec) != nil {
		t.Fatalf("pertama: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if !e.accounts.byEmail["ani@x.com"].Verified {
		t.Fatal("akun belum terverifikasi setelah tautan dibuka")
	}
	rec = e.do("GET", "/api/auth/verify?token="+url.QueryEscape(tok), "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?notice=verified" || setSession(rec) != nil {
		t.Fatalf("kedua: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, q := range []string{"?token=salah", ""} {
		rec = e.do("GET", "/api/auth/verify"+q, "")
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?error=verify_invalid" {
			t.Fatalf("%q: %d %s", q, rec.Code, rec.Header().Get("Location"))
		}
	}
}

// --- atur ulang ---

func forgotToken(t *testing.T, e *pwEnv, email string) string {
	t.Helper()
	e.mailer.sent = nil
	e.do("POST", "/api/auth/password/forgot", `{"email":"`+email+`"}`)
	if len(e.mailer.sent) != 1 {
		t.Fatalf("sent = %d", len(e.mailer.sent))
	}
	return tokenFrom(t, e.mailer.sent[0], "/reset-password")
}

func TestReset_Success(t *testing.T) {
	e := newPwEnv(t)
	a := e.accounts.add("ani@x.com", "sandi-lama-1", false)
	tok := forgotToken(t, e, "ani@x.com")
	rec := e.do("POST", "/api/auth/password/reset", `{"token":"`+tok+`","password":"sandi-baru-1"}`)
	if rec.Code != http.StatusOK || setSession(rec) == nil {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	got := e.accounts.byEmail["ani@x.com"]
	if ok, _ := auth.VerifyPassword(got.PasswordHash, "sandi-baru-1"); !ok || got.ID != a.ID {
		t.Fatalf("sandi tidak berganti: %+v", got)
	}
	rec = e.do("POST", "/api/auth/password/reset", `{"token":"`+tok+`","password":"sandi-baru-2"}`)
	if code, _ := errCode(t, rec); rec.Code != http.StatusBadRequest || code != "invalid_token" {
		t.Fatalf("kedua: %d %s", rec.Code, code)
	}
}

func TestReset_InvalidPassword(t *testing.T) {
	e := newPwEnv(t)
	e.accounts.add("ani@x.com", "sandi-lama-1", true)
	tok := forgotToken(t, e, "ani@x.com")
	rec := e.do("POST", "/api/auth/password/reset", `{"token":"`+tok+`","password":"1234567"}`)
	if code, fields := errCode(t, rec); rec.Code != http.StatusBadRequest || code != "invalid_input" || fields["password"] != "Kata sandi minimal 8 karakter." {
		t.Fatalf("%d %s %v", rec.Code, code, fields)
	}
	rec = e.do("POST", "/api/auth/password/reset", `{"token":"","password":"sandi-baru-1"}`)
	if code, _ := errCode(t, rec); rec.Code != http.StatusBadRequest || code != "invalid_token" {
		t.Fatalf("token kosong: %d %s", rec.Code, code)
	}
}

func TestReset_WhileSignedInAsOther(t *testing.T) {
	e := newPwEnv(t)
	a := e.accounts.add("ani@x.com", "sandi-lama-1", true)
	tok := forgotToken(t, e, "ani@x.com")
	other := &http.Cookie{Name: sessionCookieName, Value: "sesi-budi"}
	e.sessions.sessions[auth.HashToken("sesi-budi")] = fakeSession{user: auth.User{ID: "budi"}, expires: testNow.Add(time.Hour)}
	rec := e.do("POST", "/api/auth/password/reset", `{"token":"`+tok+`","password":"sandi-baru-1"}`, other)
	var u auth.User
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil || rec.Code != http.StatusOK || u.ID != a.ID {
		t.Fatalf("status = %d, user = %+v", rec.Code, u)
	}
	c := setSession(rec)
	if c == nil || c.Value == "sesi-budi" {
		t.Fatalf("cookie = %+v, mau sesi baru milik %s", c, a.ID)
	}
	if s := e.sessions.sessions[auth.HashToken(c.Value)]; s.user.ID != a.ID {
		t.Fatalf("sesi baru milik %q", s.user.ID)
	}
}

// --- body rusak ---

func TestPasswordRoutes_BadBody(t *testing.T) {
	e := newPwEnv(t)
	big := `{"email":"` + strings.Repeat("a", 5<<10) + `"}`
	for _, path := range []string{"/api/auth/signup", "/api/auth/login", "/api/auth/verify/resend", "/api/auth/password/forgot", "/api/auth/password/reset"} {
		for _, body := range []string{"{", big} {
			rec := e.do("POST", path, body)
			if code, _ := errCode(t, rec); rec.Code != http.StatusBadRequest || code != "invalid_input" {
				t.Fatalf("%s %d byte: %d %s", path, len(body), rec.Code, code)
			}
		}
	}
}
