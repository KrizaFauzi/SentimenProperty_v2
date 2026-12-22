package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"golang.org/x/oauth2"
)

func testGoogle(srv *httptest.Server) *Google {
	return newGoogle(&oauth2.Config{
		ClientID:     "cid",
		ClientSecret: "secret",
		RedirectURL:  "http://localhost:5173/api/auth/google/callback",
		Scopes:       googleScopes,
		Endpoint: oauth2.Endpoint{
			AuthURL:   srv.URL + "/auth",
			TokenURL:  srv.URL + "/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}, srv.URL+"/userinfo")
}

func TestGoogle_AuthURL(t *testing.T) {
	g := NewGoogle("cid", "secret", "http://localhost:5173/api/auth/google/callback")
	u, err := url.Parse(g.AuthURL("st", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	checks := map[string]string{
		"client_id":             "cid",
		"redirect_uri":          "http://localhost:5173/api/auth/google/callback",
		"scope":                 "openid email profile",
		"state":                 "st",
		"code_challenge_method": "S256",
		"response_type":         "code",
	}
	for k, want := range checks {
		if got := q.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if q.Get("code_challenge") == "" {
		t.Error("code_challenge kosong")
	}
	if u.Host != "accounts.google.com" {
		t.Errorf("host = %s", u.Host)
	}
}

func TestGoogle_Exchange(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("code") != "c1" || r.Form.Get("code_verifier") != "v1" {
			http.Error(w, "bad form: "+r.Form.Encode(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at","token_type":"Bearer"}`))
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at" {
			http.Error(w, "no auth", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub": "g-1", "email": "a@x.com", "email_verified": true, "name": "Ani",
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p, err := testGoogle(srv).Exchange(context.Background(), "c1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	want := Profile{Sub: "g-1", Email: "a@x.com", Name: "Ani", EmailVerified: true}
	if p != want {
		t.Fatalf("profile = %+v", p)
	}
}

func TestGoogle_ExchangeUserinfoError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at","token_type":"Bearer"}`))
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if _, err := testGoogle(srv).Exchange(context.Background(), "c1", "v1"); err == nil {
		t.Fatal("want error")
	}
}
