package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const googleUserinfoURL = "https://openidconnect.googleapis.com/v1/userinfo"

var googleScopes = []string{"openid", "email", "profile"}

// Google menjalankan OAuth authorization code + PKCE ke Google dan mengambil profil pengguna.
type Google struct {
	cfg         *oauth2.Config
	userinfoURL string
}

// NewGoogle membuat klien OAuth Google dengan scope openid, email, profile.
func NewGoogle(clientID, clientSecret, redirectURL string) *Google {
	return newGoogle(&oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes:       googleScopes,
		Endpoint:     google.Endpoint,
	}, googleUserinfoURL)
}

func newGoogle(cfg *oauth2.Config, userinfoURL string) *Google {
	return &Google{cfg: cfg, userinfoURL: userinfoURL}
}

// AuthURL adalah alamat halaman persetujuan Google untuk state dan PKCE verifier ini.
func (g *Google) AuthURL(state, verifier string) string {
	return g.cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Exchange menukar code dari callback dengan token, lalu mengambil profil dari endpoint userinfo.
func (g *Google) Exchange(ctx context.Context, code, verifier string) (Profile, error) {
	tok, err := g.cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Profile{}, fmt.Errorf("google token exchange: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.userinfoURL, nil)
	if err != nil {
		return Profile{}, err
	}
	resp, err := g.cfg.Client(ctx, tok).Do(req)
	if err != nil {
		return Profile{}, fmt.Errorf("google userinfo: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Profile{}, fmt.Errorf("google userinfo: status %d", resp.StatusCode)
	}
	var body struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Profile{}, fmt.Errorf("google userinfo decode: %w", err)
	}
	if body.Sub == "" || body.Email == "" {
		return Profile{}, fmt.Errorf("google userinfo: sub/email kosong")
	}
	return Profile{Sub: body.Sub, Email: body.Email, Name: body.Name, EmailVerified: body.EmailVerified}, nil
}
