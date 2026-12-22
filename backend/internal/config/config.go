// Package config membaca konfigurasi backend dari environment variable.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultAddr adalah alamat listen backend jika BACKEND_ADDR kosong.
const DefaultAddr = ":8080"

// Config adalah seluruh konfigurasi runtime backend.
type Config struct {
	Addr           string
	DatabaseURL    string
	RedisURL       string
	S3Endpoint     string
	S3Region       string
	S3AccessKey    string
	S3SecretKey    string
	BucketDatasets string
	BucketModels   string
	MLAPIURL       string
	JobStatusTTL   time.Duration
	// HFMaxModelBytes adalah batas total file model Hugging Face yang boleh diunduh.
	HFMaxModelBytes int64
	// DatasetMaxBytes adalah batas ukuran file CSV unggahan (sama dengan MAX_CSV_BYTES frontend).
	DatasetMaxBytes int64
	// Masuk dengan Google: ketiganya kosong = nonaktif.
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	// Auth email + sandi (prompt/Feature-BE/AUTH_DB.md): SMTP_HOST kosong = nonaktif.
	// AppBaseURL adalah origin di tautan email, tanpa "/" di akhir.
	AppBaseURL   string
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	// SMTPTLS: none | starttls | tls.
	SMTPTLS string
	// ClientIPHeader: header berisi IP klien yang ditulis proxy terdepan (rate limit per IP). Bawaan X-Real-IP
	// (nginx `make up`, proxy vite `make dev`); di belakang Cloudflare isi CF-Connecting-IP.
	ClientIPHeader string
}

// EmailEnabled bernilai true bila SMTP diatur (daftar & lupa sandi bisa mengirim email).
func (c Config) EmailEnabled() bool {
	return c.SMTPHost != ""
}

// GoogleEnabled bernilai true bila kredensial OAuth Google lengkap.
func (c Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && c.GoogleRedirectURL != ""
}

// Load membaca Config dari environment. Variabel wajib yang kosong menghasilkan error.
func Load() (Config, error) {
	var errs []error
	required := func(key string) string {
		v := os.Getenv(key)
		if v == "" {
			errs = append(errs, fmt.Errorf("%s wajib diisi", key))
		}
		return v
	}

	cfg := Config{
		Addr:           withDefault("BACKEND_ADDR", DefaultAddr),
		DatabaseURL:    required("DATABASE_URL"),
		RedisURL:       required("REDIS_URL"),
		S3Endpoint:     required("S3_ENDPOINT"),
		S3Region:       withDefault("S3_REGION", "us-east-1"),
		S3AccessKey:    required("S3_ACCESS_KEY"),
		S3SecretKey:    required("S3_SECRET_KEY"),
		BucketDatasets: withDefault("S3_BUCKET_DATASETS", "datasets"),
		BucketModels:   withDefault("S3_BUCKET_MODELS", "models"),
		MLAPIURL:       required("ML_API_URL"),
	}

	cfg.GoogleClientID = os.Getenv("GOOGLE_CLIENT_ID")
	cfg.GoogleClientSecret = os.Getenv("GOOGLE_CLIENT_SECRET")
	cfg.GoogleRedirectURL = os.Getenv("GOOGLE_REDIRECT_URL")
	anyGoogle := cfg.GoogleClientID != "" || cfg.GoogleClientSecret != "" || cfg.GoogleRedirectURL != ""
	if anyGoogle && !cfg.GoogleEnabled() {
		errs = append(errs, errors.New("GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, GOOGLE_REDIRECT_URL harus diisi semua atau dikosongkan semua"))
	}

	ttl, err := strconv.Atoi(withDefault("JOB_STATUS_TTL_SECONDS", "604800"))
	if err != nil || ttl <= 0 {
		errs = append(errs, errors.New("JOB_STATUS_TTL_SECONDS harus bilangan bulat positif"))
	}
	cfg.JobStatusTTL = time.Duration(ttl) * time.Second

	maxBytes, err := strconv.ParseInt(withDefault("HF_MAX_MODEL_BYTES", "2147483648"), 10, 64)
	if err != nil || maxBytes <= 0 {
		errs = append(errs, errors.New("HF_MAX_MODEL_BYTES harus bilangan bulat positif"))
	}
	cfg.HFMaxModelBytes = maxBytes

	datasetMax, err := strconv.ParseInt(withDefault("DATASET_MAX_BYTES", "31457280"), 10, 64)
	if err != nil || datasetMax <= 0 {
		errs = append(errs, errors.New("DATASET_MAX_BYTES harus bilangan bulat positif"))
	}
	cfg.DatasetMaxBytes = datasetMax

	errs = append(errs, loadSMTP(&cfg)...)
	cfg.ClientIPHeader = withDefault("CLIENT_IP_HEADER", "X-Real-IP")

	return cfg, errors.Join(errs...)
}

func withDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadSMTP membaca APP_BASE_URL + SMTP_*. Semua kosong = auth email nonaktif; terisi sebagian = galat.
func loadSMTP(cfg *Config) []error {
	var errs []error
	cfg.AppBaseURL = strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
	cfg.SMTPHost = os.Getenv("SMTP_HOST")
	cfg.SMTPUsername = os.Getenv("SMTP_USERNAME")
	cfg.SMTPPassword = os.Getenv("SMTP_PASSWORD")
	cfg.SMTPFrom = os.Getenv("SMTP_FROM")
	cfg.SMTPTLS = withDefault("SMTP_TLS", "none")
	port := os.Getenv("SMTP_PORT")

	if cfg.SMTPHost == "" {
		if port != "" || cfg.SMTPFrom != "" || cfg.SMTPUsername != "" || cfg.SMTPPassword != "" {
			errs = append(errs, errors.New("SMTP_HOST wajib diisi bila SMTP_PORT/SMTP_FROM/SMTP_USERNAME/SMTP_PASSWORD diisi"))
		}
		return errs
	}
	p, err := strconv.Atoi(port)
	if err != nil || p <= 0 || p > 65535 {
		errs = append(errs, errors.New("SMTP_PORT harus nomor port 1–65535"))
	}
	cfg.SMTPPort = p
	if cfg.SMTPFrom == "" {
		errs = append(errs, errors.New("SMTP_FROM wajib diisi bila SMTP_HOST diisi"))
	}
	if cfg.AppBaseURL == "" {
		errs = append(errs, errors.New("APP_BASE_URL wajib diisi bila SMTP_HOST diisi"))
	}
	switch cfg.SMTPTLS {
	case "none", "starttls", "tls":
	default:
		errs = append(errs, errors.New("SMTP_TLS harus none, starttls, atau tls"))
	}
	return errs
}
