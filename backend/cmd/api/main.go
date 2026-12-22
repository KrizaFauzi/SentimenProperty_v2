// Command api adalah server HTTP backend sentimen properti.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotation"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotator"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/config"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/dataset"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/hf"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/httpapi"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mail"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mlclient"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/parserdaerah"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/prediction"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/ratelimit"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

// workerPollInterval: jeda antar-pemeriksaan hasil job worker di latar.
const workerPollInterval = 3 * time.Second

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pool, err := db.Open(startCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(startCtx, pool); err != nil {
		return err
	}

	sums := summary.NewStore(pool)
	daerahList, err := sums.Daerah(startCtx)
	if err != nil {
		return err
	}
	daerahParser, err := parserdaerah.New(daerahList)
	if err != nil {
		return err
	}
	if err := sums.RebuildAliases(startCtx, daerahParser); err != nil {
		return err
	}
	predictions := prediction.NewStore(pool, daerahParser)
	// Hanya bekerja setelah aturan aspek berubah; batas waktu sendiri karena membaca semua teks.
	aspectCtx, cancelAspects := context.WithTimeout(ctx, 5*time.Minute)
	defer cancelAspects()
	if err := predictions.RebuildAspects(aspectCtx); err != nil {
		return err
	}

	store, err := storage.New(startCtx, cfg)
	if err != nil {
		return err
	}
	if err := store.EnsureBuckets(startCtx, cfg.BucketDatasets, cfg.BucketModels); err != nil {
		return err
	}

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(redisOpts)
	defer rdb.Close()

	ml := mlclient.New(cfg.MLAPIURL, &http.Client{Timeout: 5 * time.Second})

	// Biarkan nil bila belum diatur: interface berisi pointer nil tidak sama dengan nil.
	var google httpapi.GoogleAuth
	if cfg.GoogleEnabled() {
		google = auth.NewGoogle(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	} else {
		slog.Warn("google auth disabled: GOOGLE_CLIENT_ID/SECRET/REDIRECT_URL kosong")
	}
	var mailer mail.Sender
	if cfg.EmailEnabled() {
		mailer = mail.NewSMTP(mail.SMTPConfig{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
			From: cfg.SMTPFrom, TLS: cfg.SMTPTLS,
		})
	} else {
		slog.Warn("email auth disabled: SMTP_HOST kosong (daftar & lupa sandi menjawab 503)")
	}
	accounts := auth.NewStore(pool)
	jobs := queue.New(rdb, cfg.JobStatusTTL)
	trainings := training.NewStore(pool)

	deps := httpapi.Deps{
		Checks: map[string]httpapi.HealthCheck{
			"postgres": pool.Ping,
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
			"storage":  store.Ping,
			"ml_api":   ml.Health,
		},
		Jobs:            jobs,
		Google:          google,
		Sessions:        accounts,
		SessionTTL:      auth.SessionTTL,
		Accounts:        accounts,
		Mailer:          mailer,
		Limiter:         ratelimit.New(rdb),
		AppBaseURL:      cfg.AppBaseURL,
		ClientIPHeader:  cfg.ClientIPHeader,
		Models:          annotator.NewStore(pool),
		HF:              hf.New(cfg.HFMaxModelBytes),
		Objects:         store,
		ModelsBucket:    cfg.BucketModels,
		Datasets:        dataset.NewStore(pool),
		DatasetFiles:    store,
		DatasetsBucket:  cfg.BucketDatasets,
		Annotations:     annotation.NewStore(pool),
		Predictions:     predictions,
		Summary:         sums,
		SummaryCache:    summary.NewRedisCache(rdb),
		AnnotationFiles: store,
		Trainings:       trainings,
		Preprocessor:    ml,
		TrainingFiles:   store,
		DatasetMaxBytes: cfg.DatasetMaxBytes,
	}

	// Hasil worker disimpan dan tebakan model aktif dijaga lengkap tanpa menunggu ada halaman yang dibuka.
	go httpapi.SyncLoop(ctx, deps, workerPollInterval)
	runner := prediction.Runner{Runs: predictions, Activations: trainings, Jobs: jobs, Files: store,
		DatasetsBucket: cfg.BucketDatasets, ModelsBucket: cfg.BucketModels}
	go runner.Loop(ctx, workerPollInterval)

	srv := &http.Server{Addr: cfg.Addr, Handler: httpapi.NewRouter(deps), ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdownCtx)
}

// healthcheck dipakai HEALTHCHECK container (image distroless tidak punya shell/curl).
// Alamatnya mengikuti BACKEND_ADDR agar tetap benar jika port server diubah.
func healthcheck() int {
	addr := os.Getenv("BACKEND_ADDR")
	if addr == "" {
		addr = config.DefaultAddr
	}
	url, err := livezURL(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(url)
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// livezURL mengubah alamat listen (mis. ":8080", "0.0.0.0:8080") menjadi URL
// /api/livez yang bisa dipanggil dari dalam container yang sama.
func livezURL(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("BACKEND_ADDR tidak valid %q: %w", addr, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/api/livez", nil
}
