package prediction

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

const jobType = "predict_dataset"

// Payload adalah payload job predict_dataset (dibaca ml/src/ml/predict.py).
type Payload struct {
	PredictionID  string `json:"prediction_id"`
	DatasetBucket string `json:"dataset_bucket"`
	DatasetKey    string `json:"dataset_key"`
	ModelBucket   string `json:"model_bucket"`
	ModelKey      string `json:"model_key"`
	ResultBucket  string `json:"result_bucket"`
	ResultKey     string `json:"result_key"`
}

// Runs adalah penyimpanan yang dibutuhkan Runner (implementasi: Store).
type Runs interface {
	Prune(ctx context.Context) ([]Stale, error)
	Ensure(ctx context.Context) error
	Running(ctx context.Context) ([]Run, error)
	SetJob(ctx context.Context, id, jobID string) error
	MarkFailed(ctx context.Context, id, msg string) error
	Complete(ctx context.Context, id string, rows []Row) error
}

// Activations menyelesaikan aktivasi model yang semua tebakannya sudah ada (implementasi: training.Store).
type Activations interface {
	SettleActivations(ctx context.Context) error
}

// Jobs adalah antrean job (implementasi: queue.Queue).
type Jobs interface {
	Enqueue(ctx context.Context, jobType string, payload any) (string, error)
	Get(ctx context.Context, id string) (queue.Status, bool, error)
	Cancel(ctx context.Context, id string) error
}

// Files membaca dan menghapus file hasil worker (implementasi: storage.Client).
type Files interface {
	ReadObject(ctx context.Context, bucket, key string) ([]byte, error)
	DeleteObject(ctx context.Context, bucket, key string) error
}

// Runner menjaga agar setiap dataset punya tebakan dari model aktif akunnya, tanpa menunggu ada halaman yang
// dibuka. Setiap putaran membaca keadaan dari database, jadi aman terputus kapan saja.
type Runner struct {
	Runs                         Runs
	Activations                  Activations
	Jobs                         Jobs
	Files                        Files
	DatasetsBucket, ModelsBucket string
}

// Loop menjalankan Tick setiap interval sampai ctx selesai.
func (r *Runner) Loop(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := r.Tick(ctx); err != nil && ctx.Err() == nil {
			slog.Error("prediction tick", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Canceller membatalkan job (implementasi: queue.Queue).
type Canceller interface {
	Cancel(ctx context.Context, id string) error
}

// Deleter menghapus satu file (implementasi: storage.Client).
type Deleter interface {
	DeleteObject(ctx context.Context, bucket, key string) error
}

// Discard membatalkan job tebakan yang barisnya sudah dihapus dan membuang file hasilnya bila sudah tertulis.
// Kegagalan hanya dicatat.
func Discard(ctx context.Context, jobs Canceller, files Deleter, bucket string, stale []Stale) {
	for _, s := range stale {
		if err := jobs.Cancel(ctx, s.JobID); err != nil {
			slog.Warn("cancel prediction job", "id", s.ID, "err", err)
		}
		if err := files.DeleteObject(ctx, bucket, ResultKey(s.ID)); err != nil {
			slog.Warn("delete prediction result", "id", s.ID, "err", err)
		}
	}
}

// Tick: buang tebakan yang tidak dipakai lagi, buat yang belum ada, majukan yang berjalan, lalu selesaikan
// aktivasi. Galat pada satu tebakan tidak menahan yang lain.
func (r *Runner) Tick(ctx context.Context) error {
	stale, err := r.Runs.Prune(ctx)
	if err != nil {
		return err
	}
	Discard(ctx, r.Jobs, r.Files, r.DatasetsBucket, stale)
	if err := r.Runs.Ensure(ctx); err != nil {
		return err
	}
	running, err := r.Runs.Running(ctx)
	if err != nil {
		return err
	}
	for _, run := range running {
		if err := r.advance(ctx, run); err != nil {
			slog.Error("advance prediction", "id", run.ID, "err", err)
		}
	}
	return r.Activations.SettleActivations(ctx)
}

// advance memajukan satu tebakan. Galat yang dikembalikan bersifat sementara: dicoba lagi pada putaran berikutnya.
func (r *Runner) advance(ctx context.Context, run Run) error {
	if run.JobID == "" {
		id, err := r.Jobs.Enqueue(ctx, jobType, Payload{
			PredictionID: run.ID, DatasetBucket: r.DatasetsBucket, DatasetKey: run.DatasetKey,
			ModelBucket: r.ModelsBucket, ModelKey: training.ArtifactPrefix(run.TrainingID) + "model.joblib",
			ResultBucket: r.DatasetsBucket, ResultKey: ResultKey(run.ID),
		})
		if err != nil {
			return err
		}
		err = r.Runs.SetJob(ctx, run.ID, id)
		if errors.Is(err, ErrNotFound) { // dataset atau modelnya dihapus di antara keduanya
			Discard(ctx, r.Jobs, r.Files, r.DatasetsBucket, []Stale{{ID: run.ID, JobID: id}})
			return nil
		}
		return err
	}
	st, ok, err := r.Jobs.Get(ctx, run.JobID)
	if err != nil {
		return err
	}
	if !ok {
		// Status hilang (Redis dikosongkan): antrekan ulang.
		return r.Runs.SetJob(ctx, run.ID, "")
	}
	switch st.Status {
	case "failed":
		return r.Runs.MarkFailed(ctx, run.ID, st.Message)
	case "done":
		return r.importResult(ctx, run)
	default:
		return nil
	}
}

func (r *Runner) importResult(ctx context.Context, run Run) error {
	key := ResultKey(run.ID)
	body, err := r.Files.ReadObject(ctx, r.DatasetsBucket, key)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return r.Runs.MarkFailed(ctx, run.ID, "Hasil tebakan tidak ditemukan.")
	}
	if err != nil {
		return err
	}
	rows, err := ParseRows(body)
	if err == nil {
		err = r.Runs.Complete(ctx, run.ID, rows)
		if err != nil && !errors.Is(err, ErrBadData) && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		slog.Error("import prediction", "id", run.ID, "err", err)
		if err := r.Runs.MarkFailed(ctx, run.ID, "Hasil tebakan rusak."); err != nil {
			return err
		}
	}
	if err := r.Files.DeleteObject(ctx, r.DatasetsBucket, key); err != nil {
		slog.Warn("delete prediction result", "id", run.ID, "err", err)
	}
	return nil
}
