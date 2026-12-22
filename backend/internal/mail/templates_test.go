package mail

import (
	"strings"
	"testing"
)

func TestTemplates(t *testing.T) {
	cases := []struct {
		msg     Message
		subject string
		has     []string
	}{
		{VerifyEmail("ani@x.com", "Ani", "http://h/api/auth/verify?token=abc"),
			"Verifikasi email Sentimen Properti", []string{"Ani", "http://h/api/auth/verify?token=abc", "24 jam"}},
		{ResetPassword("ani@x.com", "Ani", "http://h/reset-password?token=abc"),
			"Atur ulang kata sandi Sentimen Properti", []string{"Ani", "http://h/reset-password?token=abc", "1 jam"}},
		{AccountExists("ani@x.com", "Ani", "http://h/login", "http://h/forgot-password"),
			"Akun Sentimen Properti Anda sudah ada", []string{"Ani", "http://h/login", "http://h/forgot-password"}},
	}
	for _, c := range cases {
		if c.msg.To != "ani@x.com" || c.msg.Subject != c.subject {
			t.Errorf("pesan = %+v, mau subjek %q", c.msg, c.subject)
		}
		for _, s := range append(c.has, "Abaikan email ini bila Anda tidak memintanya.") {
			if !strings.Contains(c.msg.Body, s) {
				t.Errorf("%q: isi tidak memuat %q", c.subject, s)
			}
		}
	}
}

func TestBuildMessage_HeadersAndCRLF(t *testing.T) {
	raw := string(buildMessage("Sentimen Properti <noreply@localhost>", Message{To: "ani@x.com", Subject: "Atur ulang kata sandi", Body: "Halo\nAni"}))
	for _, s := range []string{
		"From: Sentimen Properti <noreply@localhost>\r\n",
		"To: ani@x.com\r\n",
		"Subject: Atur ulang kata sandi\r\n",
		"Content-Type: text/plain; charset=utf-8\r\n",
		"\r\n\r\nHalo\r\nAni",
	} {
		if !strings.Contains(raw, s) {
			t.Errorf("pesan mentah tidak memuat %q:\n%s", s, raw)
		}
	}
}
