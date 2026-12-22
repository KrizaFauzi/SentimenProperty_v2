package config

import (
	"strings"
	"testing"
	"time"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("S3_ENDPOINT", "http://localhost:8333")
	t.Setenv("S3_ACCESS_KEY", "a")
	t.Setenv("S3_SECRET_KEY", "b")
	t.Setenv("ML_API_URL", "http://localhost:8000")
	for _, k := range []string{"APP_BASE_URL", "SMTP_HOST", "SMTP_PORT", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM", "SMTP_TLS", "CLIENT_IP_HEADER"} {
		t.Setenv(k, "")
	}
}

func setSMTP(t *testing.T) {
	t.Helper()
	t.Setenv("APP_BASE_URL", "http://localhost:3000/")
	t.Setenv("SMTP_HOST", "localhost")
	t.Setenv("SMTP_PORT", "1025")
	t.Setenv("SMTP_FROM", "Sentimen Properti <noreply@localhost>")
}

func TestLoad_ClientIPHeader(t *testing.T) {
	setRequired(t)
	cfg, err := Load()
	if err != nil || cfg.ClientIPHeader != "X-Real-IP" {
		t.Fatalf("bawaan = %q, err = %v", cfg.ClientIPHeader, err)
	}
	t.Setenv("CLIENT_IP_HEADER", "CF-Connecting-IP")
	cfg, err = Load()
	if err != nil || cfg.ClientIPHeader != "CF-Connecting-IP" {
		t.Fatalf("diisi = %q, err = %v", cfg.ClientIPHeader, err)
	}
}

func TestLoad_SMTPDisabledByDefault(t *testing.T) {
	setRequired(t)
	cfg, err := Load()
	if err != nil || cfg.EmailEnabled() {
		t.Fatalf("EmailEnabled = %v, err = %v", cfg.EmailEnabled(), err)
	}
}

func TestLoad_SMTPComplete(t *testing.T) {
	setRequired(t)
	setSMTP(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.EmailEnabled() || cfg.SMTPPort != 1025 || cfg.SMTPTLS != "none" || cfg.AppBaseURL != "http://localhost:3000" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoad_SMTPPartial(t *testing.T) {
	cases := map[string]func(t *testing.T){
		"tanpa port":     func(t *testing.T) { t.Setenv("SMTP_PORT", "") },
		"tanpa from":     func(t *testing.T) { t.Setenv("SMTP_FROM", "") },
		"tanpa base url": func(t *testing.T) { t.Setenv("APP_BASE_URL", "") },
		"port salah":     func(t *testing.T) { t.Setenv("SMTP_PORT", "abc") },
		"tls salah":      func(t *testing.T) { t.Setenv("SMTP_TLS", "foo") },
		"from tanpa host": func(t *testing.T) {
			t.Setenv("SMTP_HOST", "")
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			setSMTP(t)
			edit(t)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SMTP") && !strings.Contains(err.Error(), "APP_BASE_URL") {
				t.Fatalf("err = %v, mau galat SMTP/APP_BASE_URL", err)
			}
		})
	}
}

func TestLoad_Defaults(t *testing.T) {
	setRequired(t)
	t.Setenv("BACKEND_ADDR", "")
	t.Setenv("JOB_STATUS_TTL_SECONDS", "")
	t.Setenv("S3_REGION", "")
	t.Setenv("S3_BUCKET_DATASETS", "")
	t.Setenv("S3_BUCKET_MODELS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", cfg.Addr)
	}
	if cfg.JobStatusTTL != 7*24*time.Hour {
		t.Errorf("JobStatusTTL = %v, want 168h", cfg.JobStatusTTL)
	}
	if cfg.S3Region != "us-east-1" || cfg.BucketDatasets != "datasets" || cfg.BucketModels != "models" {
		t.Errorf("unexpected S3 defaults: %+v", cfg)
	}
}

func TestLoad_MissingRequired(t *testing.T) {
	setRequired(t)
	t.Setenv("DATABASE_URL", "")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("err = %v, want mention of DATABASE_URL", err)
	}
}

func TestLoad_InvalidTTL(t *testing.T) {
	setRequired(t)
	t.Setenv("JOB_STATUS_TTL_SECONDS", "abc")

	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "JOB_STATUS_TTL_SECONDS") {
		t.Fatalf("err = %v, want mention of JOB_STATUS_TTL_SECONDS", err)
	}
}

func setGoogle(t *testing.T, id, secret, redirect string) {
	t.Helper()
	t.Setenv("GOOGLE_CLIENT_ID", id)
	t.Setenv("GOOGLE_CLIENT_SECRET", secret)
	t.Setenv("GOOGLE_REDIRECT_URL", redirect)
}

func TestLoad_GoogleDisabled(t *testing.T) {
	setRequired(t)
	setGoogle(t, "", "", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GoogleEnabled() {
		t.Fatal("GoogleEnabled() = true, want false")
	}
}

func TestLoad_GoogleEnabled(t *testing.T) {
	setRequired(t)
	setGoogle(t, "cid", "secret", "http://localhost:5173/api/auth/google/callback")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.GoogleEnabled() || cfg.GoogleClientID != "cid" || cfg.GoogleClientSecret != "secret" ||
		cfg.GoogleRedirectURL != "http://localhost:5173/api/auth/google/callback" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoad_GooglePartial(t *testing.T) {
	setRequired(t)
	setGoogle(t, "cid", "", "")
	_, err := Load()
	want := "GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET, GOOGLE_REDIRECT_URL harus diisi semua atau dikosongkan semua"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoad_HFMaxModelBytes(t *testing.T) {
	setRequired(t)
	t.Setenv("HF_MAX_MODEL_BYTES", "")
	cfg, err := Load()
	if err != nil || cfg.HFMaxModelBytes != 2147483648 {
		t.Fatalf("default = %d, %v", cfg.HFMaxModelBytes, err)
	}
	t.Setenv("HF_MAX_MODEL_BYTES", "10")
	if cfg, err = Load(); err != nil || cfg.HFMaxModelBytes != 10 {
		t.Fatalf("10 = %d, %v", cfg.HFMaxModelBytes, err)
	}
	for _, v := range []string{"0", "x", "-1"} {
		t.Setenv("HF_MAX_MODEL_BYTES", v)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "HF_MAX_MODEL_BYTES") {
			t.Fatalf("%q: err = %v", v, err)
		}
	}
}

func TestLoad_DatasetMaxBytes(t *testing.T) {
	setRequired(t)
	t.Setenv("DATASET_MAX_BYTES", "")
	cfg, err := Load()
	if err != nil || cfg.DatasetMaxBytes != 31457280 {
		t.Fatalf("default = %d, %v", cfg.DatasetMaxBytes, err)
	}
	t.Setenv("DATASET_MAX_BYTES", "10")
	if cfg, err = Load(); err != nil || cfg.DatasetMaxBytes != 10 {
		t.Fatalf("10 = %d, %v", cfg.DatasetMaxBytes, err)
	}
	for _, v := range []string{"0", "x", "-1"} {
		t.Setenv("DATASET_MAX_BYTES", v)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DATASET_MAX_BYTES") {
			t.Fatalf("%q: err = %v", v, err)
		}
	}
}
