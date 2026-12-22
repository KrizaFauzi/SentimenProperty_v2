package auth

import (
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	if got := NormalizeEmail(" Ani@X.com "); got != "ani@x.com" {
		t.Fatalf("NormalizeEmail = %q", got)
	}
}

func TestValidateSignup(t *testing.T) {
	ok := SignupInput{Name: "Ani", Email: "ani@x.com", Company: "", Password: "rahasia123"}
	long := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name  string
		edit  func(*SignupInput)
		field string
		want  string
	}{
		{"nama kosong", func(in *SignupInput) { in.Name = "  " }, "name", "Isi nama lengkap Anda."},
		{"nama 101", func(in *SignupInput) { in.Name = strings.Repeat("é", 101) }, "name", "Nama maksimal 100 karakter."},
		{"email kosong", func(in *SignupInput) { in.Email = "" }, "email", "Isi email Anda."},
		{"email format", func(in *SignupInput) { in.Email = "ani@" }, "email", "Format email belum benar, contoh nama@gmail.com."},
		{"email 255", func(in *SignupInput) { in.Email = long(245) + "@gmail.com" }, "email", "Email maksimal 254 karakter."},
		{"perusahaan 101", func(in *SignupInput) { in.Company = strings.Repeat("é", 101) }, "company", "Nama perusahaan maksimal 100 karakter."},
		{"sandi kosong", func(in *SignupInput) { in.Password = "" }, "password", "Isi kata sandi."},
		{"sandi 7", func(in *SignupInput) { in.Password = "😀😀😀😀😀😀😀" }, "password", "Kata sandi minimal 8 karakter."},
		{"sandi 129", func(in *SignupInput) { in.Password = strings.Repeat("😀", 129) }, "password", "Kata sandi maksimal 128 karakter."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := ok
			c.edit(&in)
			got := ValidateSignup(in)
			if got[c.field] != c.want || len(got) != 1 {
				t.Fatalf("ValidateSignup = %v, mau %s=%q", got, c.field, c.want)
			}
		})
	}
	t.Run("sah", func(t *testing.T) {
		in := ok
		in.Email = " Ani@X.com "
		in.Password = strings.Repeat("😀", 8)
		if got := ValidateSignup(in); len(got) != 0 {
			t.Fatalf("ValidateSignup = %v", got)
		}
	})
	t.Run("sandi 128 sah", func(t *testing.T) {
		if msg := ValidatePassword(strings.Repeat("😀", 128)); msg != "" {
			t.Fatalf("ValidatePassword = %q", msg)
		}
	})
}
