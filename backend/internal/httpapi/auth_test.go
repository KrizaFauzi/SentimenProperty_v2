package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
)

var testNow = time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

type fakeGoogle struct {
	profile     auth.Profile
	err         error
	called      bool
	gotCode     string
	gotVerifier string
}

func (f *fakeGoogle) AuthURL(state, verifier string) string {
	return "https://google.test/auth?state=" + state
}

func (f *fakeGoogle) Exchange(_ context.Context, code, verifier string) (auth.Profile, error) {
	f.called, f.gotCode, f.gotVerifier = true, code, verifier
	return f.profile, f.err
}

type fakeSession struct {
	user    auth.User
	expires time.Time
}

type fakeSessions struct {
	upserted []auth.Profile
	sessions map[string]fakeSession
	err      error
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{sessions: map[string]fakeSession{}}
}

func (f *fakeSessions) UpsertUser(_ context.Context, p auth.Profile) (auth.User, error) {
	f.upserted = append(f.upserted, p)
	return auth.User{ID: "u1", Email: p.Email, Name: p.Name}, f.err
}

func (f *fakeSessions) CreateSession(_ context.Context, userID, tokenHash string, expiresAt time.Time) error {
	f.sessions[tokenHash] = fakeSession{user: auth.User{ID: userID, Email: "a@x.com", Name: "Ani"}, expires: expiresAt}
	return f.err
}

func (f *fakeSessions) UserBySession(_ context.Context, tokenHash string, now time.Time) (auth.User, bool, error) {
	if f.err != nil {
		return auth.User{}, false, f.err
	}
	s, ok := f.sessions[tokenHash]
	if !ok || !s.expires.After(now) {
		return auth.User{}, false, nil
	}
	return s.user, true, nil
}

func (f *fakeSessions) DeleteSession(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)
	return f.err
}

var verifiedProfile = auth.Profile{Sub: "g-1", Email: "a@x.com", Name: "Ani", EmailVerified: true}

func authDeps(g GoogleAuth, s SessionStore) Deps {
	return Deps{Google: g, Sessions: s, SessionTTL: auth.SessionTTL, Now: func() time.Time { return testNow }}
}

func serve(h http.Handler, method, path string, cookies []*http.Cookie, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func oauthCookie(v string) []*http.Cookie {
	return []*http.Cookie{{Name: oauthCookieName, Value: v}}
}

func TestGoogleStart_Redirects(t *testing.T) {
	rec := serve(NewRouter(authDeps(&fakeGoogle{}, newFakeSessions())), http.MethodGet, "/api/auth/google/start", nil, nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("code = %d, want 302", rec.Code)
	}
	c := cookieNamed(rec, "sp_oauth")
	if c == nil || !c.HttpOnly || c.Path != "/api/auth/google" || c.MaxAge != 600 || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("sp_oauth = %+v", c)
	}
	state, verifier, ok := strings.Cut(c.Value, ".")
	if !ok || state == "" || verifier == "" {
		t.Fatalf("nilai sp_oauth = %q", c.Value)
	}
	if loc := rec.Header().Get("Location"); loc != "https://google.test/auth?state="+state {
		t.Fatalf("Location = %q", loc)
	}
}

func TestGoogleStart_Unconfigured(t *testing.T) {
	rec := serve(NewRouter(authDeps(nil, newFakeSessions())), http.MethodGet, "/api/auth/google/start", nil, nil)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?error=google_unconfigured" {
		t.Fatalf("code = %d, Location = %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestGoogleCallback_Success(t *testing.T) {
	g := &fakeGoogle{profile: verifiedProfile}
	s := newFakeSessions()
	rec := serve(NewRouter(authDeps(g, s)), http.MethodGet, "/api/auth/google/callback?state=s1&code=c1", oauthCookie("s1.v1"), nil)

	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/dashboard" {
		t.Fatalf("code = %d, Location = %q", rec.Code, rec.Header().Get("Location"))
	}
	if g.gotCode != "c1" || g.gotVerifier != "v1" {
		t.Fatalf("exchange code = %q, verifier = %q", g.gotCode, g.gotVerifier)
	}
	if len(s.upserted) != 1 || s.upserted[0] != verifiedProfile {
		t.Fatalf("upserted = %+v", s.upserted)
	}
	c := cookieNamed(rec, "sp_session")
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 604800 || c.Secure {
		t.Fatalf("sp_session = %+v", c)
	}
	sess, ok := s.sessions[auth.HashToken(c.Value)]
	if !ok || sess.user.ID != "u1" || !sess.expires.Equal(testNow.Add(auth.SessionTTL)) {
		t.Fatalf("sessions = %+v", s.sessions)
	}
	if o := cookieNamed(rec, "sp_oauth"); o == nil || o.MaxAge >= 0 || o.Path != "/api/auth/google" {
		t.Fatalf("sp_oauth tidak dihapus: %+v", o)
	}
}

func assertCallbackFails(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?error=google" {
		t.Fatalf("code = %d, Location = %q", rec.Code, rec.Header().Get("Location"))
	}
	if cookieNamed(rec, "sp_session") != nil {
		t.Fatal("sp_session tidak boleh diset")
	}
	if o := cookieNamed(rec, "sp_oauth"); o == nil || o.MaxAge >= 0 {
		t.Fatalf("sp_oauth tidak dihapus: %+v", o)
	}
}

func TestGoogleCallback_StateMismatch(t *testing.T) {
	g := &fakeGoogle{profile: verifiedProfile}
	rec := serve(NewRouter(authDeps(g, newFakeSessions())), http.MethodGet, "/api/auth/google/callback?state=lain&code=c1", oauthCookie("s1.v1"), nil)
	assertCallbackFails(t, rec)
	if g.called {
		t.Fatal("Exchange tidak boleh dipanggil")
	}
}

func TestGoogleCallback_MissingCookie(t *testing.T) {
	g := &fakeGoogle{profile: verifiedProfile}
	rec := serve(NewRouter(authDeps(g, newFakeSessions())), http.MethodGet, "/api/auth/google/callback?state=s1&code=c1", nil, nil)
	assertCallbackFails(t, rec)
	if g.called {
		t.Fatal("Exchange tidak boleh dipanggil")
	}
}

func TestGoogleCallback_ProviderError(t *testing.T) {
	g := &fakeGoogle{profile: verifiedProfile}
	rec := serve(NewRouter(authDeps(g, newFakeSessions())), http.MethodGet, "/api/auth/google/callback?error=access_denied&state=s1", oauthCookie("s1.v1"), nil)
	assertCallbackFails(t, rec)
	if g.called {
		t.Fatal("Exchange tidak boleh dipanggil")
	}
}

func TestGoogleCallback_ExchangeError(t *testing.T) {
	g := &fakeGoogle{err: errors.New("google down")}
	rec := serve(NewRouter(authDeps(g, newFakeSessions())), http.MethodGet, "/api/auth/google/callback?state=s1&code=c1", oauthCookie("s1.v1"), nil)
	assertCallbackFails(t, rec)
}

func TestGoogleCallback_UnverifiedEmail(t *testing.T) {
	p := verifiedProfile
	p.EmailVerified = false
	s := newFakeSessions()
	rec := serve(NewRouter(authDeps(&fakeGoogle{profile: p}, s)), http.MethodGet, "/api/auth/google/callback?state=s1&code=c1", oauthCookie("s1.v1"), nil)
	assertCallbackFails(t, rec)
	if len(s.upserted) != 0 {
		t.Fatal("UpsertUser tidak boleh dipanggil")
	}
}

func TestGoogleCallback_Unconfigured(t *testing.T) {
	rec := serve(NewRouter(authDeps(nil, newFakeSessions())), http.MethodGet, "/api/auth/google/callback?state=s1&code=c1", oauthCookie("s1.v1"), nil)
	assertCallbackFails(t, rec)
}

func TestGoogleCallback_SecureBehindProxy(t *testing.T) {
	rec := serve(NewRouter(authDeps(&fakeGoogle{profile: verifiedProfile}, newFakeSessions())), http.MethodGet,
		"/api/auth/google/callback?state=s1&code=c1", oauthCookie("s1.v1"), map[string]string{"X-Forwarded-Proto": "https"})
	if c := cookieNamed(rec, "sp_session"); c == nil || !c.Secure {
		t.Fatalf("sp_session = %+v", c)
	}
}

func sessionCookie(token string) []*http.Cookie {
	return []*http.Cookie{{Name: sessionCookieName, Value: token}}
}

func TestMe_NoCookie(t *testing.T) {
	rec := serve(NewRouter(authDeps(nil, newFakeSessions())), http.MethodGet, "/api/auth/me", nil, nil)
	if rec.Code != http.StatusUnauthorized || decode[errorBody](t, rec).Error.Code != "unauthenticated" {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestMe_UnknownSession(t *testing.T) {
	rec := serve(NewRouter(authDeps(nil, newFakeSessions())), http.MethodGet, "/api/auth/me", sessionCookie("acak"), nil)
	if rec.Code != http.StatusUnauthorized || decode[errorBody](t, rec).Error.Code != "unauthenticated" {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestMe_Valid(t *testing.T) {
	s := newFakeSessions()
	s.sessions[auth.HashToken("tok")] = fakeSession{user: auth.User{ID: "u1", Email: "a@x.com", Name: "Ani"}, expires: testNow.Add(time.Hour)}
	rec := serve(NewRouter(authDeps(nil, s)), http.MethodGet, "/api/auth/me", sessionCookie("tok"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if got := decode[auth.User](t, rec); got != (auth.User{ID: "u1", Email: "a@x.com", Name: "Ani"}) {
		t.Fatalf("user = %+v", got)
	}
}

func TestMe_StoreError(t *testing.T) {
	s := newFakeSessions()
	s.err = errors.New("db down")
	rec := serve(NewRouter(authDeps(nil, s)), http.MethodGet, "/api/auth/me", sessionCookie("tok"), nil)
	if rec.Code != http.StatusInternalServerError || decode[errorBody](t, rec).Error.Code != "session_unavailable" {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestLogout(t *testing.T) {
	s := newFakeSessions()
	s.sessions[auth.HashToken("tok")] = fakeSession{expires: testNow.Add(time.Hour)}
	rec := serve(NewRouter(authDeps(nil, s)), http.MethodPost, "/api/auth/logout", sessionCookie("tok"), nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("code = %d, body = %q", rec.Code, rec.Body.String())
	}
	if len(s.sessions) != 0 {
		t.Fatal("sesi tidak terhapus")
	}
	if c := cookieNamed(rec, "sp_session"); c == nil || c.MaxAge >= 0 {
		t.Fatalf("sp_session tidak dihapus: %+v", c)
	}
}

func TestLogout_NoCookie(t *testing.T) {
	rec := serve(NewRouter(authDeps(nil, newFakeSessions())), http.MethodPost, "/api/auth/logout", nil, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("code = %d", rec.Code)
	}
}

func TestLogout_StoreErrorStillClearsCookie(t *testing.T) {
	s := newFakeSessions()
	s.err = errors.New("db down")
	rec := serve(NewRouter(authDeps(nil, s)), http.MethodPost, "/api/auth/logout", sessionCookie("tok"), nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code = %d, want 500", rec.Code)
	}
	if c := cookieNamed(rec, "sp_session"); c == nil || c.MaxAge >= 0 {
		t.Fatalf("sp_session tidak dihapus: %+v", c)
	}
}
