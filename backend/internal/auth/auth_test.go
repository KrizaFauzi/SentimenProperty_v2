package auth

import "testing"

func TestNewToken(t *testing.T) {
	tok, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 43 {
		t.Fatalf("len(token) = %d, want 43", len(tok))
	}
	if hash != HashToken(tok) || len(hash) != 64 {
		t.Fatalf("hash = %q", hash)
	}
	tok2, _, _ := NewToken()
	if tok == tok2 {
		t.Fatal("dua token sama")
	}
}

func TestHashToken_Deterministic(t *testing.T) {
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Fatalf("HashToken(abc) = %s", got)
	}
}
