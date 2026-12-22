package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/dataset"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/prediction"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

// Dataset CSV unggahan (kartu "Unggah dataset" di Model & Dataset). File ke SeaweedFS, metadata ke
// Postgres. Isi CSV tidak diperiksa di sini: browser sudah memeriksanya (checkCsv) dan mengirim
// angkanya. Alur: prompt/Feature-BE/DATASET-UPLOAD.md.

// DatasetStore menyimpan metadata dataset (implementasi: dataset.Store).
type DatasetStore interface {
	Create(ctx context.Context, n dataset.NewDataset) (dataset.Dataset, error)
	List(ctx context.Context, owner string) ([]dataset.Dataset, error)
	Get(ctx context.Context, owner, id string) (dataset.Dataset, error)
	Delete(ctx context.Context, owner, id string) error
}

// DatasetFiles menulis dan menghapus file CSV di SeaweedFS (implementasi: storage.Client).
type DatasetFiles interface {
	PutObject(ctx context.Context, bucket, key string, body io.ReadSeeker, size int64, contentType string) error
	DeleteObject(ctx context.Context, bucket, key string) error
}

// multipartSlack adalah ruang untuk field dan header multipart di atas batas ukuran file.
const multipartSlack = 1 << 20

// saveTimeout membatasi penyimpanan metadata (dan pembersihan file) setelah file tertulis.
const saveTimeout = 10 * time.Second

type datasetHandlers struct {
	store DatasetStore
	files DatasetFiles
	runs  AnnotationStore
	// syncAnnotations menyelesaikan hasil anotasi yang berjalan sebelum pengaman hapus (router).
	syncAnnotations func(context.Context)
	// Training: pengaman hapus dan pembersihan model hasil latih (router).
	trainings     TrainingStore
	trainingFiles TrainingFiles
	syncTrainings func(context.Context)
	predictions   PredictionStore
	jobs          JobQueue
	modelsBucket  string
	bucket        string
	maxBytes      int64
}

func newDatasetHandlers(d Deps) *datasetHandlers {
	return &datasetHandlers{store: d.Datasets, files: d.DatasetFiles, runs: d.Annotations, predictions: d.Predictions,
		jobs: d.Jobs, bucket: d.DatasetsBucket, maxBytes: d.DatasetMaxBytes, modelsBucket: d.ModelsBucket}
}

type datasetJSON struct {
	ID         string       `json:"id"`
	FileName   string       `json:"file_name"`
	SizeBytes  int64        `json:"size_bytes"`
	Rows       int          `json:"rows"`
	Skipped    int          `json:"skipped"`
	HasRegion  bool         `json:"has_region"`
	HasSource  bool         `json:"has_source"`
	HasDate    bool         `json:"has_date"`
	UploadedBy *addedByJSON `json:"uploaded_by"`
	CreatedAt  time.Time    `json:"created_at"`
	// Prediction: tebakan model aktif; null bila belum ada model aktif atau belum mulai ditebak.
	Prediction *datasetPredictionJSON `json:"prediction"`
}

func datasetToJSON(d dataset.Dataset) datasetJSON {
	out := datasetJSON{
		ID: d.ID, FileName: d.FileName, SizeBytes: d.SizeBytes, Rows: d.Rows, Skipped: d.Skipped,
		HasRegion: d.HasRegion, HasSource: d.HasSource, HasDate: d.HasDate, CreatedAt: d.CreatedAt,
	}
	if d.UploadedByName != "" {
		out.UploadedBy = &addedByJSON{Name: d.UploadedByName}
	}
	return out
}

func datasetDBError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "db_unavailable", "Data dataset tidak dapat dibaca.")
}

func (h *datasetHandlers) tooLarge(w http.ResponseWriter) {
	writeError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("File lebih dari %d MB.", h.maxBytes>>20))
}

func invalidUpload(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "invalid_upload", "Unggahan tidak lengkap atau rusak.")
}

func (h *datasetHandlers) list(w http.ResponseWriter, r *http.Request, user auth.User) {
	ds, err := h.store.List(r.Context(), user.ID)
	if err != nil {
		datasetDBError(w, "list datasets", err)
		return
	}
	preds, err := activePredictions(r.Context(), h.predictions, user.ID)
	if err != nil {
		datasetDBError(w, "list dataset predictions", err)
		return
	}
	out := make([]datasetJSON, 0, len(ds))
	for _, d := range ds {
		j := datasetToJSON(d)
		j.Prediction = preds[d.ID]
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, out)
}

// uploadFacts adalah angka hasil pemeriksaan browser yang ikut dikirim bersama file.
type uploadFacts struct {
	rows, skipped                 int
	hasRegion, hasSource, hasDate bool
}

// parseFacts membaca field multipart. false bila ada yang hilang atau bentuknya salah.
func parseFacts(values map[string][]string) (uploadFacts, bool) {
	field := func(k string) (string, bool) {
		v := values[k]
		if len(v) != 1 {
			return "", false
		}
		return v[0], true
	}
	count := func(k string) (int, bool) {
		s, ok := field(k)
		n, err := strconv.Atoi(s)
		return n, ok && err == nil && n >= 0
	}
	flag := func(k string) (bool, bool) {
		s, ok := field(k)
		return s == "true", ok && (s == "true" || s == "false")
	}
	var f uploadFacts
	var ok [5]bool
	f.rows, ok[0] = count("rows")
	f.skipped, ok[1] = count("skipped")
	f.hasRegion, ok[2] = flag("has_region")
	f.hasSource, ok[3] = flag("has_source")
	f.hasDate, ok[4] = flag("has_date")
	return f, ok == [5]bool{true, true, true, true, true}
}

func (h *datasetHandlers) upload(w http.ResponseWriter, r *http.Request, user auth.User) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxBytes+multipartSlack)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			h.tooLarge(w)
			return
		}
		invalidUpload(w)
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, hdr, err := r.FormFile("file")
	if err != nil {
		invalidUpload(w)
		return
	}
	defer file.Close()
	if hdr.Size > h.maxBytes {
		h.tooLarge(w)
		return
	}
	facts, ok := parseFacts(r.MultipartForm.Value)
	if !ok || !strings.HasSuffix(strings.ToLower(hdr.Filename), ".csv") {
		invalidUpload(w)
		return
	}

	id := uuid.NewString()
	key := dataset.StorageKey(id)
	if err := h.files.PutObject(r.Context(), h.bucket, key, file, hdr.Size, "text/csv"); err != nil {
		slog.Error("put dataset", "key", key, "err", err)
		writeError(w, http.StatusServiceUnavailable, "storage_unavailable", "File dataset tidak dapat disimpan.")
		return
	}
	// File sudah tertulis: selesaikan penyimpanan walau browser terputus, supaya file dan baris tidak berpisah.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), saveTimeout)
	defer cancel()
	d, err := h.store.Create(saveCtx, dataset.NewDataset{
		ID: id, FileName: hdr.Filename, StorageKey: key, SizeBytes: hdr.Size, Rows: facts.rows,
		Skipped: facts.skipped, HasRegion: facts.hasRegion, HasSource: facts.hasSource, HasDate: facts.hasDate,
		UploadedBy: user.ID,
	})
	if err != nil {
		// Jangan tinggalkan file tanpa baris metadata.
		if derr := h.files.DeleteObject(saveCtx, h.bucket, key); derr != nil {
			slog.Error("hapus dataset yatim", "key", key, "err", derr)
		}
		datasetDBError(w, "create dataset", err)
		return
	}
	writeJSON(w, http.StatusCreated, datasetToJSON(d))
}

func (h *datasetHandlers) remove(w http.ResponseWriter, r *http.Request, user auth.User) {
	d, err := h.store.Get(r.Context(), user.ID, r.PathValue("id"))
	if errors.Is(err, dataset.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Dataset tidak ditemukan.")
		return
	}
	if err != nil {
		datasetDBError(w, "get dataset", err)
		return
	}
	if annotationRunning(w, r.Context(), h.runs, h.syncAnnotations, AnnotationStore.RunningForDataset, d.ID, "Dataset") {
		return
	}
	if trainingRunning(w, r.Context(), h.trainings, h.syncTrainings, d.ID) {
		return
	}
	// Id model dibaca sebelum barisnya ikut terhapus (CASCADE).
	var models []string
	if h.trainings != nil && h.trainingFiles != nil {
		if models, err = h.trainings.ArtifactsForDataset(r.Context(), d.ID); err != nil {
			datasetDBError(w, "training artifacts", err)
			return
		}
	}
	// Tebakan yang berjalan tidak menahan hapus: job-nya dibatalkan setelah barisnya terhapus.
	var stale []prediction.Stale
	if h.predictions != nil {
		if stale, err = h.predictions.ForDataset(r.Context(), d.ID); err != nil {
			datasetDBError(w, "dataset predictions", err)
			return
		}
	}
	// Baris dulu, file sesudahnya: kegagalan di tengah hanya menyisakan file yatim (tercatat di log), bukan versi
	// model atau dataset yang filenya sudah hilang.
	if err := h.store.Delete(r.Context(), user.ID, d.ID); err != nil && !errors.Is(err, dataset.ErrNotFound) {
		datasetDBError(w, "delete dataset", err)
		return
	}
	ctx := context.WithoutCancel(r.Context())
	prediction.Discard(ctx, h.jobs, h.files, h.bucket, stale)
	for _, id := range models {
		if err := h.trainingFiles.DeletePrefix(ctx, h.modelsBucket, training.ArtifactPrefix(id)); err != nil {
			slog.Error("file model yatim", "id", id, "err", err)
		}
	}
	if err := h.files.DeleteObject(ctx, h.bucket, d.StorageKey); err != nil {
		slog.Error("file dataset yatim", "key", d.StorageKey, "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}
