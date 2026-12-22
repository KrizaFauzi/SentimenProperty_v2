// Package mail mengirim email akun (verifikasi, atur ulang sandi) lewat SMTP.
package mail

import "context"

// Message adalah satu email teks biasa.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender mengirim email. Implementasi: SMTP; test memakai sender palsu.
type Sender interface {
	Send(ctx context.Context, m Message) error
}
