// Package httpapi berisi router dan handler HTTP backend.
package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mail"
)

// Deps adalah dependensi yang dibutuhkan router.
type Deps struct {
	Checks map[string]HealthCheck
	Jobs   JobQueue
	// Google nil = masuk dengan Google belum diatur (GOOGLE_* kosong).
	Google     GoogleAuth
	Sessions   SessionStore
	SessionTTL time.Duration
	// Auth email + sandi (prompt/Feature-BE/AUTH_DB.md). Mailer nil = daftar/lupa sandi 503 email_unconfigured;
	// Limiter nil = tanpa batas; RunBackground nil = go f() (test: jalankan langsung).
	Accounts      AccountStore
	Mailer        mail.Sender
	Limiter       RateLimiter
	AppBaseURL    string
	RunBackground func(func())
	// ClientIPHeader: header IP klien dari proxy terdepan; kosong = X-Real-IP.
	ClientIPHeader string
	// Model Hugging Face (kartu Model & Dataset).
	Models       ModelStore
	HF           HFInspector
	Objects      ObjectStore
	ModelsBucket string
	// Dataset CSV unggahan (kartu Unggah dataset di Model & Dataset).
	Datasets        DatasetStore
	DatasetFiles    DatasetFiles
	DatasetsBucket  string
	DatasetMaxBytes int64
	// Hasil anotasi (halaman Anotasi); file hasil worker di DatasetsBucket.
	Annotations     AnnotationStore
	AnnotationFiles AnnotationFiles
	// Training model (halaman Training); data latih di DatasetsBucket, model di ModelsBucket.
	Trainings     TrainingStore
	Preprocessor  Preprocessor
	TrainingFiles TrainingFiles
	// Tebakan model aktif (sumber label dashboard); nil hanya di test.
	Predictions PredictionStore
	// Ringkasan dashboard; SummaryCache nil = tanpa cache.
	Summary      SummaryStore
	SummaryCache SummaryCache
	// Now untuk test; nil = time.Now.
	Now func() time.Time
}

// NewRouter membangun handler HTTP untuk seluruh rute /api.
func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/livez", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("GET /api/health", healthHandler(d.Checks))
	user := func(next func(http.ResponseWriter, *http.Request, auth.User)) http.HandlerFunc {
		return requireUser(d.Sessions, d.Now, next)
	}
	// Demo job (halaman /health_info): wajib masuk agar antrean tidak bisa diisi siapa pun dari luar.
	mux.Handle("POST /api/jobs/ping", user(enqueuePingHandler(d.Jobs)))
	mux.Handle("GET /api/jobs/{id}", user(getJobHandler(d.Jobs)))
	a := newAuthHandlers(d)
	mux.HandleFunc("GET /api/auth/google/start", a.start)
	mux.HandleFunc("GET /api/auth/google/callback", a.callback)
	mux.HandleFunc("GET /api/auth/me", a.me)
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	mux.HandleFunc("POST /api/auth/signup", a.signup)
	mux.HandleFunc("GET /api/auth/verify", a.verify)
	mux.HandleFunc("POST /api/auth/verify/resend", a.resend)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/password/forgot", a.forgot)
	mux.HandleFunc("POST /api/auth/password/reset", a.reset)
	m := newHFModelHandlers(d)
	mux.Handle("GET /api/hf-models", user(m.list))
	mux.Handle("POST /api/hf-models", user(m.add))
	mux.Handle("POST /api/hf-models/{id}/retry", user(m.retry))
	mux.Handle("DELETE /api/hf-models/{id}", user(m.remove))
	ds := newDatasetHandlers(d)
	mux.Handle("GET /api/datasets", user(ds.list))
	mux.Handle("POST /api/datasets", user(ds.upload))
	mux.Handle("DELETE /api/datasets/{id}", user(ds.remove))
	an := newAnnotationHandlers(d)
	m.syncAnnotations, ds.syncAnnotations = an.syncRunning, an.syncRunning
	mux.Handle("GET /api/annotations", user(an.list))
	mux.Handle("POST /api/annotations", user(an.start))
	mux.Handle("GET /api/annotations/{id}/texts", user(an.texts))
	tr := newTrainingHandlers(d)
	ds.trainings, ds.trainingFiles, ds.syncTrainings = d.Trainings, d.TrainingFiles, func(ctx context.Context) { tr.syncRunning(ctx) }
	mux.Handle("GET /api/trainings/options", user(tr.options))
	mux.Handle("GET /api/trainings/sources", user(tr.sources))
	mux.Handle("POST /api/trainings/preview", user(tr.preview))
	mux.Handle("POST /api/trainings", user(tr.start))
	mux.Handle("GET /api/trainings", user(tr.list))
	mux.Handle("POST /api/trainings/{id}/cancel", user(tr.cancel))
	mux.Handle("POST /api/trainings/{id}/activate", user(tr.activate))
	mux.Handle("GET /api/pipeline", user(pipelineHandler(d.Predictions)))
	sm := newSummaryHandlers(d)
	mux.Handle("GET /api/summary", user(sm.get))
	mux.Handle("GET /api/summary/regions", user(sm.regions))
	mux.Handle("GET /api/map", user(sm.regionMap))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "rute tidak ditemukan")
	})
	return mux
}
