package auth

import (
	"strings"
	"testing"
	"time"
)

// Hash/verifikasi argon2 (19 MiB tiap panggilan) menunggu slot kosong, jadi banjir request paralel tidak
// menghabiskan memori backend.
func TestArgon_WaitsForFreeSlot(t *testing.T) {
	for range cap(argonSlots) {
		argonSlots <- struct{}{}
	}
	done := make(chan struct{})
	go func() {
		_, _ = HashPassword("rahasia123")
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("HashPassword jalan padahal semua slot terpakai")
	case <-time.After(100 * time.Millisecond):
	}
	for range cap(argonSlots) {
		<-argonSlots
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("HashPassword tidak jalan setelah slot kosong")
	}
}

func TestHashPassword_RoundTrip(t *testing.T) {
	h1, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash = %q", h1)
	}
	ok, err := VerifyPassword(h1, "rahasia123")
	if err != nil || !ok {
		t.Fatalf("verify sama = %v, %v", ok, err)
	}
	ok, err = VerifyPassword(h1, "rahasia124")
	if err != nil || ok {
		t.Fatalf("verify beda = %v, %v", ok, err)
	}
	h2, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("dua hash sandi sama harus berbeda (salt acak)")
	}
}

func TestVerifyPassword_Malformed(t *testing.T) {
	for _, enc := range []string{"", "$argon2id$rusak", "$bcrypt$v=19$m=1,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=x,t=2,p=1$AAAA$AAAA"} {
		if _, err := VerifyPassword(enc, "x"); err == nil {
			t.Errorf("VerifyPassword(%q) tanpa error", enc)
		}
	}
}

func TestDummyVerify_DoesNotPanic(t *testing.T) {
	DummyVerify("apa saja")
}
