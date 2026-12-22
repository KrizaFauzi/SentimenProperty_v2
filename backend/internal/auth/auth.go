// Package auth berisi akun pengguna, sesi login, dan klien OAuth Google.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

// SessionTTL adalah umur sesi login (dan cookie sp_session).
const SessionTTL = 7 * 24 * time.Hour

// Profile adalah data pengguna dari Google.
type Profile struct {
	Sub           string
	Email         string
	Name          string
	EmailVerified bool
}

// User adalah akun pengguna yang tersimpan.
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// Token email (prompt/Feature-BE/AUTH_DB.md).
const (
	VerifyTTL     = 24 * time.Hour
	ResetTTL      = time.Hour
	PurposeVerify = "verify"
	PurposeReset  = "reset"
)

// Account adalah pengguna beserta data masuk dengan sandi.
type Account struct {
	User
	// PasswordHash kosong = akun belum punya sandi (mis. hanya Google).
	PasswordHash string
	Verified     bool
}

// VerifyResult adalah hasil memakai token verifikasi email.
type VerifyResult int

const (
	// VerifyInvalid: token tidak ada, salah tujuan, atau kedaluwarsa.
	VerifyInvalid VerifyResult = iota
	// VerifyOK: pemakaian pertama; email kini terverifikasi.
	VerifyOK
	// VerifyAlreadyUsed: token sah tapi sudah pernah dipakai (mis. oleh pemindai tautan).
	VerifyAlreadyUsed
)

// NewToken membuat token sesi acak (32 byte, base64url tanpa padding) beserta hash-nya.
func NewToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken adalah hex SHA-256 token: hanya nilai ini yang disimpan di database.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
