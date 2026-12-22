package mail

import "fmt"

const ignoreLine = "Abaikan email ini bila Anda tidak memintanya."

// VerifyEmail adalah email berisi tautan verifikasi setelah daftar (berlaku 24 jam).
func VerifyEmail(to, name, link string) Message {
	return Message{
		To:      to,
		Subject: "Verifikasi email Sentimen Properti",
		Body: fmt.Sprintf(`Halo %s,

Terima kasih sudah mendaftar di Sentimen Properti. Buka tautan berikut untuk memverifikasi email Anda, lalu masuk
dengan kata sandi yang Anda buat:

%s

Tautan berlaku 24 jam dan hanya bisa dipakai sekali.

%s
`, name, link, ignoreLine),
	}
}

// ResetPassword adalah email berisi tautan atur ulang sandi (berlaku 1 jam).
func ResetPassword(to, name, link string) Message {
	return Message{
		To:      to,
		Subject: "Atur ulang kata sandi Sentimen Properti",
		Body: fmt.Sprintf(`Halo %s,

Kami menerima permintaan untuk membuat kata sandi baru akun Sentimen Properti Anda. Buka tautan berikut:

%s

Tautan berlaku 1 jam dan hanya bisa dipakai sekali. Setelah sandi diganti, semua perangkat lain akan keluar.

%s
`, name, link, ignoreLine),
	}
}

// AccountExists dikirim saat seseorang mendaftar dengan email yang sudah punya akun.
func AccountExists(to, name, loginLink, forgotLink string) Message {
	return Message{
		To:      to,
		Subject: "Akun Sentimen Properti Anda sudah ada",
		Body: fmt.Sprintf(`Halo %s,

Ada permintaan daftar dengan email ini, tetapi akun Sentimen Properti Anda sudah ada. Masuk di:

%s

Lupa kata sandi, atau selama ini masuk dengan Google dan ingin memakai sandi? Buat sandi baru di:

%s

%s
`, name, loginLink, forgotLink, ignoreLine),
	}
}
