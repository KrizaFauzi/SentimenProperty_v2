package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Parameter argon2id (rekomendasi OWASP). Parameter hash lama dibaca dari string tersimpan,
// jadi angka ini boleh dinaikkan tanpa membuat sandi lama tidak berlaku.
const (
	argonMemory  = 19456 // KiB
	argonTime    = 2
	argonThreads = 1
	argonSaltLen = 16
	argonKeyLen  = 32
)

var errBadHash = errors.New("format hash sandi tidak dikenal")

// argonSlots membatasi jumlah argon2 yang berjalan bersamaan (masing-masing ~19 MiB), agar banjir request
// masuk/daftar/atur ulang paralel mengantre alih-alih menghabiskan memori backend.
var argonSlots = make(chan struct{}, runtime.NumCPU())

func argonKey(pw, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	argonSlots <- struct{}{}
	defer func() { <-argonSlots }()
	return argon2.IDKey(pw, salt, time, memory, threads, keyLen)
}

var b64 = base64.RawStdEncoding

// HashPassword membuat hash argon2id dalam format PHC:
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argonKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword membandingkan sandi dengan hash tersimpan. Format rusak → error.
func VerifyPassword(encoded, pw string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil ||
		memory == 0 || time == 0 || threads == 0 {
		return false, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errBadHash
	}
	got := argonKey([]byte(pw), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// DummyVerify menjalankan satu verifikasi argon2id terhadap hash tetap. Dipakai saat email tidak
// dikenal, agar waktu respons masuk sama dengan saat sandi salah.
func DummyVerify(pw string) {
	dummyOnce.Do(func() {
		h, err := HashPassword("sandi-palsu-penyama-waktu")
		if err != nil {
			panic(err)
		}
		dummyHash = h
	})
	_, _ = VerifyPassword(dummyHash, pw)
}
