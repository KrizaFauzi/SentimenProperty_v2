//go:build integration

package auth

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
)

func newTestStore(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE users CASCADE"); err != nil {
		t.Fatal(err)
	}
	return NewStore(pool), pool
}

func TestStore_UpsertCreatesUser(t *testing.T) {
	s, _ := newTestStore(t)
	u, err := s.UpsertUser(context.Background(), Profile{Sub: "g-1", Email: "a@x.com", Name: "Ani", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == "" || u.Email != "a@x.com" || u.Name != "Ani" {
		t.Fatalf("user = %+v", u)
	}
}

func TestStore_UpsertUpdatesExisting(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	first, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "a@x.com", Name: "Ani"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "ani@x.com", Name: "Ani S"})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.Email != "ani@x.com" || second.Name != "Ani S" {
		t.Fatalf("first = %+v, second = %+v", first, second)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}
}

func TestStore_SessionLifecycle(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	u, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "a@x.com", Name: "Ani"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreateSession(ctx, u.ID, "h1", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.UserBySession(ctx, "h1", now)
	if err != nil || !ok || got != u {
		t.Fatalf("UserBySession = %+v, %v, %v", got, ok, err)
	}
	if err := s.DeleteSession(ctx, "h1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.UserBySession(ctx, "h1", now); err != nil || ok {
		t.Fatalf("setelah hapus: ok = %v, err = %v", ok, err)
	}
	if err := s.DeleteSession(ctx, "h1"); err != nil {
		t.Fatalf("hapus kedua: %v", err)
	}
}

func TestStore_ExpiredSessionNotFound(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	u, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "a@x.com", Name: "Ani"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreateSession(ctx, u.ID, "h1", now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.UserBySession(ctx, "h1", now); err != nil || ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
}

func pendingInput(name string) SignupInput {
	return SignupInput{Name: name, Email: "ani@x.com", Company: "PT A", Password: "tidak-dipakai-store"}
}

func passwordHashOf(t *testing.T, pool *pgxpool.Pool, id string) *string {
	t.Helper()
	var h *string
	if err := pool.QueryRow(context.Background(), "SELECT password_hash FROM users WHERE id = $1", id).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestStore_SavePendingUser_NewThenOverwrite(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	u1, verified, err := s.SavePendingUser(ctx, pendingInput("Ani"), "hash-1")
	if err != nil || verified {
		t.Fatalf("simpan pertama: %v, verified = %v", err, verified)
	}
	acc, ok, err := s.UserByEmail(ctx, "ani@x.com")
	if err != nil || !ok || acc.Verified || acc.PasswordHash != "hash-1" || acc.ID != u1.ID {
		t.Fatalf("UserByEmail = %+v, %v, %v", acc, ok, err)
	}
	in := pendingInput("Ani S")
	in.Company = "PT B"
	u2, verified, err := s.SavePendingUser(ctx, in, "hash-2")
	if err != nil || verified || u2.ID != u1.ID || u2.Name != "Ani S" {
		t.Fatalf("simpan kedua: %+v, %v, %v", u2, verified, err)
	}
	if h := passwordHashOf(t, pool, u1.ID); h == nil || *h != "hash-2" {
		t.Fatalf("hash = %v", h)
	}
	var company string
	if err := pool.QueryRow(ctx, "SELECT company FROM users WHERE id = $1", u1.ID).Scan(&company); err != nil || company != "PT B" {
		t.Fatalf("company = %q, %v", company, err)
	}
}

func TestStore_SavePendingUser_VerifiedUnchanged(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	g, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "ani@x.com", Name: "Ani Google", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	u, verified, err := s.SavePendingUser(ctx, pendingInput("Penyusup"), "hash-x")
	if err != nil || !verified || u.ID != g.ID || u.Name != "Ani Google" {
		t.Fatalf("SavePendingUser = %+v, %v, %v", u, verified, err)
	}
	if h := passwordHashOf(t, pool, g.ID); h != nil {
		t.Fatalf("password_hash = %q, mau NULL", *h)
	}
}

func TestStore_UserByEmail_Unknown(t *testing.T) {
	s, _ := newTestStore(t)
	if _, ok, err := s.UserByEmail(context.Background(), "tidak@ada.com"); err != nil || ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
}

func TestStore_VerifyEmail(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	u, _, err := s.SavePendingUser(ctx, pendingInput("Ani"), "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreateEmailToken(ctx, u.ID, PurposeVerify, "v1", now.Add(VerifyTTL)); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateEmailToken(ctx, u.ID, PurposeReset, "r1", now.Add(ResetTTL)); err != nil {
		t.Fatal(err)
	}
	if _, res, err := s.VerifyEmail(ctx, "r1", now); err != nil || res != VerifyInvalid {
		t.Fatalf("token reset untuk verifikasi: %v, %v", res, err)
	}
	if _, res, err := s.VerifyEmail(ctx, "v1", now.Add(VerifyTTL+time.Hour)); err != nil || res != VerifyInvalid {
		t.Fatalf("kedaluwarsa: %v, %v", res, err)
	}
	got, res, err := s.VerifyEmail(ctx, "v1", now)
	if err != nil || res != VerifyOK || got.ID != u.ID {
		t.Fatalf("pertama: %+v, %v, %v", got, res, err)
	}
	if acc, _, _ := s.UserByEmail(ctx, "ani@x.com"); !acc.Verified {
		t.Fatal("belum terverifikasi setelah VerifyOK")
	}
	if _, res, err := s.VerifyEmail(ctx, "v1", now); err != nil || res != VerifyAlreadyUsed {
		t.Fatalf("kedua: %v, %v", res, err)
	}
	if _, res, err := s.VerifyEmail(ctx, "tidak-ada", now); err != nil || res != VerifyInvalid {
		t.Fatalf("tak dikenal: %v, %v", res, err)
	}
}

func TestStore_CreateEmailToken_ReplacesOld(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	u, _, err := s.SavePendingUser(ctx, pendingInput("Ani"), "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreateEmailToken(ctx, u.ID, PurposeVerify, "lama", now.Add(VerifyTTL)); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateEmailToken(ctx, u.ID, PurposeVerify, "baru", now.Add(VerifyTTL)); err != nil {
		t.Fatal(err)
	}
	if _, res, _ := s.VerifyEmail(ctx, "lama", now); res != VerifyInvalid {
		t.Fatalf("token lama: %v", res)
	}
	if _, res, _ := s.VerifyEmail(ctx, "baru", now); res != VerifyOK {
		t.Fatalf("token baru: %v", res)
	}
}

func TestStore_ResetPassword(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	u, _, err := s.SavePendingUser(ctx, pendingInput("Ani"), "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, h := range []string{"s1", "s2"} {
		if err := s.CreateSession(ctx, u.ID, h, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateEmailToken(ctx, u.ID, PurposeReset, "r1", now.Add(ResetTTL)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.ResetPassword(ctx, "r1", "hash-baru", now.Add(ResetTTL+time.Minute)); err != nil || ok {
		t.Fatalf("kedaluwarsa: ok = %v, err = %v", ok, err)
	}
	got, ok, err := s.ResetPassword(ctx, "r1", "hash-baru", now)
	if err != nil || !ok || got.ID != u.ID {
		t.Fatalf("ResetPassword = %+v, %v, %v", got, ok, err)
	}
	var sessions int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM sessions WHERE user_id = $1", u.ID).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sesi tersisa = %d, %v", sessions, err)
	}
	acc, _, _ := s.UserByEmail(ctx, "ani@x.com")
	if acc.PasswordHash != "hash-baru" || !acc.Verified {
		t.Fatalf("akun = %+v", acc)
	}
	if _, ok, err := s.ResetPassword(ctx, "r1", "hash-lagi", now); err != nil || ok {
		t.Fatalf("kedua: ok = %v, err = %v", ok, err)
	}
}

func TestMigration_EmailUniqueIgnoresCase(t *testing.T) {
	_, pool := newTestStore(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "INSERT INTO users (google_sub, email, name) VALUES ('g-1', 'a@x.com', 'A')"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO users (google_sub, email, name) VALUES ('g-2', 'A@x.com', 'B')"); err == nil {
		t.Fatal("email beda huruf besar diterima, mau galat unik")
	}
}

func countUsers(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM users").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStore_UpsertLinksVerifiedPasswordAccount(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	u, _, err := s.SavePendingUser(ctx, pendingInput("Ani"), "hash-1")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreateEmailToken(ctx, u.ID, PurposeVerify, "v1", now.Add(VerifyTTL)); err != nil {
		t.Fatal(err)
	}
	if _, res, _ := s.VerifyEmail(ctx, "v1", now); res != VerifyOK {
		t.Fatalf("verifikasi: %v", res)
	}
	g, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "Ani@X.com", Name: "Ani Google", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	if g.ID != u.ID || g.Name != "Ani Google" || g.Email != "ani@x.com" || countUsers(t, pool) != 1 {
		t.Fatalf("UpsertUser = %+v (akun sandi %s)", g, u.ID)
	}
	if h := passwordHashOf(t, pool, u.ID); h == nil || *h != "hash-1" {
		t.Fatalf("password_hash = %v, mau tetap hash-1", h)
	}
}

func TestStore_UpsertClearsUnverifiedPassword(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	u, _, err := s.SavePendingUser(ctx, pendingInput("Penyusup"), "hash-penyusup")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreateEmailToken(ctx, u.ID, PurposeVerify, "v1", now.Add(VerifyTTL)); err != nil {
		t.Fatal(err)
	}
	g, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "ani@x.com", Name: "Ani", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	if g.ID != u.ID || g.Name != "Ani" {
		t.Fatalf("UpsertUser = %+v", g)
	}
	if h := passwordHashOf(t, pool, u.ID); h != nil {
		t.Fatalf("password_hash = %q, mau NULL", *h)
	}
	acc, _, _ := s.UserByEmail(ctx, "ani@x.com")
	if !acc.Verified {
		t.Fatal("akun belum terverifikasi setelah masuk Google")
	}
	if _, res, _ := s.VerifyEmail(ctx, "v1", now); res != VerifyInvalid {
		t.Fatalf("token verifikasi penyusup = %v, mau VerifyInvalid", res)
	}
}

func TestStore_UpsertAfterMigrationMixedCase(t *testing.T) {
	s, pool := newTestStore(t)
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx,
		"INSERT INTO users (google_sub, email, name, email_verified_at) VALUES ('g-1', 'Ani@X.com', 'Ani', now()) RETURNING id::text",
	).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET email = lower(email)"); err != nil {
		t.Fatal(err)
	}
	u, err := s.UpsertUser(ctx, Profile{Sub: "g-1", Email: "Ani@X.com", Name: "Ani", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != id || countUsers(t, pool) != 1 {
		t.Fatalf("UpsertUser = %+v, id lama %s, users = %d", u, id, countUsers(t, pool))
	}
}
