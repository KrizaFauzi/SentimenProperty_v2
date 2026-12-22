package httpapi

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
)

// validSession membuat sesi valid di store palsu dan mengembalikan cookie-nya.
func validSession(s *fakeSessions, expires time.Time) []*http.Cookie {
	s.sessions[auth.HashToken("tok")] = fakeSession{user: auth.User{ID: "u1", Email: "a@x.com", Name: "Ani"}, expires: expires}
	return []*http.Cookie{{Name: sessionCookieName, Value: "tok"}}
}

// sessionFor membuat sesi valid untuk akun lain (mis. akun kedua "u2") dengan token sendiri.
func sessionFor(s *fakeSessions, token string, u auth.User) []*http.Cookie {
	s.sessions[auth.HashToken(token)] = fakeSession{user: u, expires: testNow.Add(time.Hour)}
	return []*http.Cookie{{Name: sessionCookieName, Value: token}}
}

// userB adalah akun kedua di test pemisahan data per akun.
var userB = auth.User{ID: "u2", Email: "b@x.com", Name: "Budi"}

func TestRequireUser(t *testing.T) {
	var got *auth.User
	handler := func(s *fakeSessions) http.Handler {
		return requireUser(s, func() time.Time { return testNow }, func(w http.ResponseWriter, _ *http.Request, u auth.User) {
			got = &u
			w.WriteHeader(http.StatusNoContent)
		})
	}

	s := newFakeSessions()
	rec := serve(handler(s), http.MethodGet, "/x", nil, nil)
	assertError(t, rec, http.StatusUnauthorized, "unauthenticated")

	s = newFakeSessions()
	rec = serve(handler(s), http.MethodGet, "/x", validSession(s, testNow.Add(-time.Minute)), nil)
	assertError(t, rec, http.StatusUnauthorized, "unauthenticated")

	s = newFakeSessions()
	cookies := validSession(s, testNow.Add(time.Hour))
	s.err = errors.New("db down")
	rec = serve(handler(s), http.MethodGet, "/x", cookies, nil)
	assertError(t, rec, http.StatusInternalServerError, "session_unavailable")

	s = newFakeSessions()
	got = nil
	rec = serve(handler(s), http.MethodGet, "/x", validSession(s, testNow.Add(time.Hour)), nil)
	if rec.Code != http.StatusNoContent || got == nil || got.ID != "u1" {
		t.Fatalf("code = %d, user = %+v", rec.Code, got)
	}
}
