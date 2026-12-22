package auth

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Batas panjang sandi, dihitung per karakter (rune), sama dengan PASSWORD_MIN/PASSWORD_MAX di
// frontend/src/lib/features/auth/signup.ts.
const (
	PasswordMin = 8
	PasswordMax = 128
)

const (
	nameMax    = 100
	companyMax = 100
	emailMax   = 254
)

// Sama dengan EMAIL_RE di frontend (signup.ts, login.ts).
var emailRE = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// SignupInput adalah isian form daftar.
type SignupInput struct {
	Name     string
	Email    string
	Company  string
	Password string
}

// NormalizeEmail adalah bentuk email yang disimpan dan dicari: tanpa spasi tepi, huruf kecil.
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// ValidateEmail mengembalikan pesan galat, atau "" bila sah.
func ValidateEmail(email string) string {
	email = strings.TrimSpace(email)
	switch {
	case email == "":
		return "Isi email Anda."
	case utf8.RuneCountInString(email) > emailMax:
		return "Email maksimal 254 karakter."
	case !emailRE.MatchString(email):
		return "Format email belum benar, contoh nama@gmail.com."
	}
	return ""
}

// ValidatePassword mengembalikan pesan galat, atau "" bila sah.
func ValidatePassword(pw string) string {
	n := utf8.RuneCountInString(pw)
	switch {
	case pw == "":
		return "Isi kata sandi."
	case n < PasswordMin:
		return "Kata sandi minimal 8 karakter."
	case n > PasswordMax:
		return "Kata sandi maksimal 128 karakter."
	}
	return ""
}

// ValidateSignup memeriksa isian daftar. Key: name, email, company, password; map kosong = sah.
func ValidateSignup(in SignupInput) map[string]string {
	errs := map[string]string{}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		errs["name"] = "Isi nama lengkap Anda."
	} else if utf8.RuneCountInString(name) > nameMax {
		errs["name"] = "Nama maksimal 100 karakter."
	}
	if msg := ValidateEmail(in.Email); msg != "" {
		errs["email"] = msg
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.Company)) > companyMax {
		errs["company"] = "Nama perusahaan maksimal 100 karakter."
	}
	if msg := ValidatePassword(in.Password); msg != "" {
		errs["password"] = msg
	}
	return errs
}
