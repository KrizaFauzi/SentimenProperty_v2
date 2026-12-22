package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotation"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mlclient"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

// Training model (halaman Training). Go mencatat training_runs, menulis data latih JSONL ke SeaweedFS lalu
// mengantrekan train_model; ml-worker melatih dan menulis result.json, yang diimpor SyncLoop atau GET /api/trainings.
// Aturan: prompt/Feature-BE/TRAINING.md.

const trainJobType = "train_model"

// TrainingStore menyimpan training (implementasi: training.Store).
type TrainingStore interface {
	Create(ctx context.Context, n training.NewRun) (training.Run, error)
	List(ctx context.Context, owner string) ([]training.Run, error)
	Get(ctx context.Context, owner, id string) (training.Run, error)
	SetJob(ctx context.Context, id, jobID string) error
	MarkFailed(ctx context.Context, id, msg string) error
	Complete(ctx context.Context, id string, res training.Result) error
	Activate(ctx context.Context, owner, id string) (training.Run, error)
	Delete(ctx context.Context, id string) error
	Running(ctx context.Context) (training.Run, bool, error)
	RunningForDataset(ctx context.Context, datasetID string) (bool, error)
	ArtifactsForDataset(ctx context.Context, datasetID string) ([]string, error)
	Sources(ctx context.Context, owner string) ([]training.Source, error)
	Data(ctx context.Context, annotationRunID string) ([]training.DataRow, error)
	Sample(ctx context.Context, annotationRunID string, rowNos []int, n int) ([]training.DataRow, error)
}

// Preprocessor meminta pratinjau preprocessing ke ml-api (implementasi: mlclient.Client).
type Preprocessor interface {
	Preprocess(ctx context.Context, library string, steps training.Preprocess, texts []string) ([][]mlclient.Token, error)
}

// TrainingFiles membaca, menulis, dan menghapus file training (implementasi: storage.Client).
type TrainingFiles interface {
	ReadObject(ctx context.Context, bucket, key string) ([]byte, error)
	PutObject(ctx context.Context, bucket, key string, body io.ReadSeeker, size int64, contentType string) error
	DeletePrefix(ctx context.Context, bucket, prefix string) error
}

type trainingHandlers struct {
	runs           TrainingStore
	files          TrainingFiles
	pre            Preprocessor
	annotations    AnnotationStore
	predictions    PredictionStore
	jobs           JobQueue
	datasetsBucket string
	modelsBucket   string
	now            func() time.Time
}

func newTrainingHandlers(d Deps) *trainingHandlers {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &trainingHandlers{runs: d.Trainings, files: d.TrainingFiles, pre: d.Preprocessor,
		annotations: d.Annotations, predictions: d.Predictions, jobs: d.Jobs, datasetsBucket: d.DatasetsBucket, modelsBucket: d.ModelsBucket, now: now}
}

// trainPayload adalah payload job train_model (dibaca ml/src/ml/train.py).
type trainPayload struct {
	TrainingID  string              `json:"training_id"`
	DataBucket  string              `json:"data_bucket"`
	DataKey     string              `json:"data_key"`
	ModelBucket string              `json:"model_bucket"`
	ModelPrefix string              `json:"model_prefix"`
	Algorithm   string              `json:"algorithm"`
	Library     string              `json:"library"`
	Preprocess  training.Preprocess `json:"preprocess"`
}

type trainingJSON struct {
	ID               string              `json:"id"`
	DatasetID        string              `json:"dataset_id"`
	FileName         string              `json:"file_name"`
	AnnotationRunID  string              `json:"annotation_run_id"`
	AnnotationNumber int                 `json:"annotation_number"`
	Algorithm        string              `json:"algorithm"`
	Library          string              `json:"library"`
	Preprocess       training.Preprocess `json:"preprocess"`
	Status           string              `json:"status"`
	Progress         int                 `json:"progress"`
	Step             string              `json:"step"`
	Message          string              `json:"message"`
	Version          *int                `json:"version"`
	IsActive         bool                `json:"is_active"`
	// Activation: "" | "running" (dataset sedang ditebak; model lama masih aktif) | "failed".
	Activation         string     `json:"activation"`
	ActivationProgress int        `json:"activation_progress"`
	ActivationError    string     `json:"activation_error"`
	Train              *int       `json:"train"`
	Test               *int       `json:"test"`
	Confusion          [][]int    `json:"confusion"`
	Error              string     `json:"error"`
	CreatedAt          time.Time  `json:"created_at"`
	FinishedAt         *time.Time `json:"finished_at"`
}

func trainingToJSON(r training.Run, progress int, message string) trainingJSON {
	step, _, _ := strings.Cut(message, ":")
	return trainingJSON{
		ID: r.ID, DatasetID: r.DatasetID, FileName: r.FileName, AnnotationRunID: r.AnnotationRunID,
		AnnotationNumber: r.AnnotationNumber, Algorithm: r.Algorithm, Library: r.Library, Preprocess: r.Preprocess,
		Status: r.Status, Progress: progress, Step: step, Message: message, Version: r.Version,
		IsActive: r.IsActive, Activation: r.Activation, ActivationError: r.ActivationError, Train: r.TrainCount, Test: r.TestCount, Confusion: r.Confusion, Error: r.Error,
		CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt,
	}
}

func trainingNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "Training tidak ditemukan.")
}

// cleanup menghapus data latih dan artefak model satu training; kegagalan hanya dicatat.
func (h *trainingHandlers) cleanup(ctx context.Context, id string, data, artifacts bool) {
	if data {
		if err := h.files.DeletePrefix(ctx, h.datasetsBucket, training.DataPrefix(id)); err != nil {
			slog.Warn("delete training data", "id", id, "err", err)
		}
	}
	if artifacts {
		if err := h.files.DeletePrefix(ctx, h.modelsBucket, training.ArtifactPrefix(id)); err != nil {
			slog.Warn("delete training artifacts", "id", id, "err", err)
		}
	}
}

// genericTrainFailure menggantikan pesan worker yang bukan pesan TrainError (mis. "max attempts exceeded").
const genericTrainFailure = "Training gagal. Coba lagi."

// userSafeTrainErrors adalah pesan TrainError worker (ml/src/ml/train.py) yang aman ditampilkan ke pengguna.
var userSafeTrainErrors = map[string]bool{
	"Payload tidak valid.":               true,
	"Data latih tidak bisa dibaca.":      true,
	"Teks kosong setelah preprocessing.": true,
	"Model tidak bisa disimpan.":         true,
}

func userSafeTrainError(msg string) bool { return userSafeTrainErrors[msg] }

// sync menyelesaikan training running dari status job-nya dan mengembalikan progres yang ditampilkan.
// Galat sementara hanya dicatat; training dibiarkan running. Galat data → gagal.
func (h *trainingHandlers) sync(ctx context.Context, r *training.Run) (int, string) {
	if r.Status != training.StatusRunning {
		return 0, ""
	}
	fail := func(msg string) (int, string) {
		if err := h.runs.MarkFailed(ctx, r.ID, msg); err != nil {
			slog.Error("mark training failed", "id", r.ID, "err", err)
			return 0, ""
		}
		// Sync latar dan permintaan halaman bisa bersamaan: bila yang lain sudah menyelesaikannya, modelnya jangan
		// ikut dibersihkan.
		if fresh, err := h.runs.Get(ctx, r.OwnerID, r.ID); err == nil && fresh.Status == training.StatusDone {
			*r = fresh
			return 0, ""
		}
		r.Status, r.Error = training.StatusFailed, msg
		h.cleanup(ctx, r.ID, true, true)
		return 0, ""
	}
	if r.JobID == "" {
		if h.now().Sub(r.CreatedAt) > staleWithoutJob {
			return fail("Antrean training tidak tersedia. Coba lagi.")
		}
		return 0, ""
	}
	st, ok, err := h.jobs.Get(ctx, r.JobID)
	if err != nil {
		slog.Error("get train job", "id", r.ID, "err", err)
		return 0, ""
	}
	if !ok {
		return fail("Status training hilang. Coba lagi.")
	}
	switch st.Status {
	case "done":
		body, err := h.files.ReadObject(ctx, h.modelsBucket, training.ResultKey(r.ID))
		if errors.Is(err, storage.ErrObjectNotFound) {
			return fail("Hasil training tidak ditemukan. Coba lagi.")
		}
		if err != nil {
			slog.Error("read training result", "id", r.ID, "err", err)
			return 100, importingMessage
		}
		res, err := training.ParseResult(body)
		if err != nil {
			slog.Error("parse training result", "id", r.ID, "err", err)
			return fail("Hasil training rusak. Coba lagi.")
		}
		if err := h.runs.Complete(ctx, r.ID, res); err != nil {
			slog.Error("complete training", "id", r.ID, "err", err)
			return 100, importingMessage
		}
		h.cleanup(ctx, r.ID, true, false)
		if fresh, err := h.runs.Get(ctx, r.OwnerID, r.ID); err == nil {
			*r = fresh
		} else {
			r.Status = training.StatusDone
		}
		return 0, ""
	case "failed":
		if !userSafeTrainError(st.Message) {
			slog.Error("training job failed", "id", r.ID, "message", st.Message)
			return fail(genericTrainFailure)
		}
		return fail("Training gagal: " + st.Message)
	default:
		return st.Progress, st.Message
	}
}

// syncRunning menyelesaikan training yang sedang berjalan (bila ada) dan mengembalikan id serta progresnya.
func (h *trainingHandlers) syncRunning(ctx context.Context) (id string, progress int, message string) {
	if h.runs == nil {
		return "", 0, ""
	}
	run, ok, err := h.runs.Running(ctx)
	if err != nil {
		slog.Error("running training", "err", err)
		return "", 0, ""
	}
	if !ok {
		return "", 0, ""
	}
	progress, message = h.sync(ctx, &run)
	return run.ID, progress, message
}

func (h *trainingHandlers) options(w http.ResponseWriter, _ *http.Request, _ auth.User) {
	writeJSON(w, http.StatusOK, map[string]any{"algorithms": training.Algorithms, "libraries": training.Libraries})
}

type sourceRunJSON struct {
	ID         string     `json:"id"`
	Number     int        `json:"number"`
	ModelRepo  string     `json:"model_repo"`
	FinishedAt *time.Time `json:"finished_at"`
	Pos        int        `json:"pos"`
	Neu        int        `json:"neu"`
	Neg        int        `json:"neg"`
}

type sourceJSON struct {
	DatasetID string          `json:"dataset_id"`
	FileName  string          `json:"file_name"`
	HasRegion bool            `json:"has_region"`
	Runs      []sourceRunJSON `json:"runs"`
}

func (h *trainingHandlers) sources(w http.ResponseWriter, r *http.Request, user auth.User) {
	srcs, err := h.runs.Sources(r.Context(), user.ID)
	if err != nil {
		dbError(w, "training sources", err)
		return
	}
	out := make([]sourceJSON, 0, len(srcs))
	for _, s := range srcs {
		runs := make([]sourceRunJSON, 0, len(s.Runs))
		for _, sr := range s.Runs {
			runs = append(runs, sourceRunJSON{ID: sr.ID, Number: sr.Number, ModelRepo: sr.ModelRepo,
				FinishedAt: sr.FinishedAt, Pos: sr.Pos, Neu: sr.Neu, Neg: sr.Neg})
		}
		out = append(out, sourceJSON{DatasetID: s.DatasetID, FileName: s.FileName, HasRegion: s.HasRegion, Runs: runs})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *trainingHandlers) list(w http.ResponseWriter, r *http.Request, user auth.User) {
	syncedID, syncedP, syncedMsg := h.syncRunning(r.Context())
	runs, err := h.runs.List(r.Context(), user.ID)
	if err != nil {
		dbError(w, "list trainings", err)
		return
	}
	out := make([]trainingJSON, 0, len(runs))
	for i := range runs {
		p, msg := syncedP, syncedMsg
		if runs[i].ID != syncedID {
			p, msg = h.sync(r.Context(), &runs[i])
		}
		if runs[i].Status != training.StatusRunning {
			p, msg = 0, ""
		}
		j := trainingToJSON(runs[i], p, msg)
		if runs[i].Activation == training.ActivationRunning {
			j.ActivationProgress = activationProgress(r.Context(), h.predictions, h.jobs, user.ID, runs[i].ID)
		}
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, out)
}

// preprocessBody membaca sakelar preprocessing; semua field wajib.
type preprocessBody struct {
	CaseFolding  *bool `json:"caseFolding"`
	CleanSymbols *bool `json:"cleanSymbols"`
	Stopwords    *bool `json:"stopwords"`
	Lemmatize    *bool `json:"lemmatize"`
}

func (p *preprocessBody) steps() (training.Preprocess, bool) {
	if p == nil || p.CaseFolding == nil || p.CleanSymbols == nil || p.Stopwords == nil || p.Lemmatize == nil {
		return training.Preprocess{}, false
	}
	return training.Preprocess{CaseFolding: *p.CaseFolding, CleanSymbols: *p.CleanSymbols,
		Stopwords: *p.Stopwords, Lemmatize: *p.Lemmatize}, true
}

func invalidTrainRequest(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "invalid_request", "Permintaan tidak valid.")
}

// doneAnnotation membaca hasil anotasi milik owner dan menulis 404/409 bila tidak ada (atau milik akun lain)
// atau belum selesai.
func (h *trainingHandlers) doneAnnotation(w http.ResponseWriter, ctx context.Context, owner, id string) (annotation.Run, bool) {
	run, err := h.annotations.Get(ctx, owner, id)
	if errors.Is(err, annotation.ErrNotFound) {
		runNotFound(w)
		return run, false
	}
	if err != nil {
		dbError(w, "get annotation", err)
		return run, false
	}
	if run.Status != annotation.StatusDone {
		writeError(w, http.StatusConflict, "not_done", "Hasil anotasi belum selesai.")
		return run, false
	}
	return run, true
}

func (h *trainingHandlers) start(w http.ResponseWriter, r *http.Request, user auth.User) {
	var body struct {
		AnnotationRunID string          `json:"annotation_run_id"`
		Algorithm       string          `json:"algorithm"`
		Library         string          `json:"library"`
		Preprocess      *preprocessBody `json:"preprocess"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AnnotationRunID == "" {
		invalidTrainRequest(w)
		return
	}
	steps, ok := body.Preprocess.steps()
	if !ok {
		invalidTrainRequest(w)
		return
	}
	if !training.KnownAlgorithm(body.Algorithm) {
		writeError(w, http.StatusBadRequest, "invalid_algorithm", "Algoritma tidak dikenal.")
		return
	}
	if !training.KnownLibrary(body.Library) {
		writeError(w, http.StatusBadRequest, "invalid_library", "Pustaka bahasa tidak dikenal.")
		return
	}
	ctx := r.Context()
	ann, ok := h.doneAnnotation(w, ctx, user.ID, body.AnnotationRunID)
	if !ok {
		return
	}
	if ann.Pos < training.MinPerLabel || ann.Neu < training.MinPerLabel || ann.Neg < training.MinPerLabel {
		writeError(w, http.StatusUnprocessableEntity, "too_few_texts", "Tiap label butuh minimal 10 teks.")
		return
	}
	newRun := training.NewRun{DatasetID: ann.DatasetID, AnnotationRunID: ann.ID, Algorithm: body.Algorithm,
		Library: body.Library, Preprocess: steps, CreatedBy: user.ID}
	run, err := h.runs.Create(ctx, newRun)
	if errors.Is(err, training.ErrBusy) {
		// Mungkin yang "berjalan" sudah selesai di worker tapi belum diimpor: selesaikan, lalu coba sekali lagi.
		h.syncRunning(ctx)
		run, err = h.runs.Create(ctx, newRun)
	}
	if errors.Is(err, training.ErrBusy) {
		writeError(w, http.StatusConflict, "busy", "Sedang ada training lain. Tunggu sampai selesai.")
		return
	}
	if err != nil {
		dbError(w, "create training", err)
		return
	}
	// Baris sudah tercatat: sisa langkah tidak boleh batal karena klien terputus.
	ctx = context.WithoutCancel(ctx)
	abort := func(prefix bool, status int, code, msg string) {
		if err := h.runs.Delete(ctx, run.ID); err != nil {
			slog.Error("delete training", "id", run.ID, "err", err)
		}
		if prefix {
			h.cleanup(ctx, run.ID, true, false)
		}
		writeError(w, status, code, msg)
	}
	rows, err := h.runs.Data(ctx, ann.ID)
	var put error
	if err == nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		for _, row := range rows {
			if err = enc.Encode(row); err != nil {
				break
			}
		}
		if err == nil {
			b := buf.Bytes()
			put = h.files.PutObject(ctx, h.datasetsBucket, training.DataKey(run.ID), bytes.NewReader(b), int64(len(b)),
				"application/x-ndjson")
		}
	}
	if err != nil || put != nil {
		slog.Error("write training data", "id", run.ID, "err", err, "put", put)
		abort(put != nil, http.StatusServiceUnavailable, "storage_unavailable", "Data latih tidak bisa disiapkan. Coba lagi.")
		return
	}
	jobID, err := h.jobs.Enqueue(ctx, trainJobType, trainPayload{
		TrainingID: run.ID, DataBucket: h.datasetsBucket, DataKey: training.DataKey(run.ID),
		ModelBucket: h.modelsBucket, ModelPrefix: training.ArtifactPrefix(run.ID), Algorithm: run.Algorithm,
		Library: run.Library, Preprocess: run.Preprocess,
	})
	if err == nil {
		if err = h.runs.SetJob(ctx, run.ID, jobID); err != nil {
			// Job sudah di antrean tapi tidak tercatat: batalkan agar worker tidak menjalankannya.
			if cerr := h.jobs.Cancel(ctx, jobID); cerr != nil {
				slog.Error("cancel orphan training job", "id", run.ID, "job", jobID, "err", cerr)
			}
			if errors.Is(err, training.ErrNotRunning) {
				// Baris sudah ditandai gagal (klien lain menyelesaikannya saat unggah lama): jangan dihapus.
				slog.Warn("training no longer running before job was recorded", "id", run.ID)
				h.cleanup(ctx, run.ID, true, false)
				writeError(w, http.StatusServiceUnavailable, "queue_unavailable", "Antrean training tidak tersedia. Coba lagi.")
				return
			}
		}
	}
	if err != nil {
		slog.Error("enqueue training", "id", run.ID, "err", err)
		abort(true, http.StatusServiceUnavailable, "queue_unavailable", "Antrean training tidak tersedia. Coba lagi.")
		return
	}
	run.JobID = jobID
	writeJSON(w, http.StatusAccepted, trainingToJSON(run, 0, ""))
}

// activate mulai mengaktifkan satu versi (Model & Dataset): 202 selama semua dataset akun ditebak model itu
// (prediction.Runner), lalu dashboard berpindah ke hasilnya. 200 bila modelnya memang sudah aktif.
func (h *trainingHandlers) activate(w http.ResponseWriter, r *http.Request, user auth.User) {
	run, err := h.runs.Activate(r.Context(), user.ID, r.PathValue("id"))
	switch {
	case errors.Is(err, training.ErrNotFound):
		trainingNotFound(w)
	case errors.Is(err, training.ErrNotDone):
		writeError(w, http.StatusConflict, "not_done", "Training belum selesai.")
	case err != nil:
		dbError(w, "activate training", err)
	default:
		status := http.StatusAccepted
		if run.IsActive {
			status = http.StatusOK
		}
		writeJSON(w, status, trainingToJSON(run, 0, ""))
	}
}

func (h *trainingHandlers) cancel(w http.ResponseWriter, r *http.Request, user auth.User) {
	ctx := r.Context()
	run, err := h.runs.Get(ctx, user.ID, r.PathValue("id"))
	if errors.Is(err, training.ErrNotFound) {
		trainingNotFound(w)
		return
	}
	if err != nil {
		dbError(w, "get training", err)
		return
	}
	if run.Status != training.StatusRunning {
		writeError(w, http.StatusConflict, "not_running", "Training sudah tidak berjalan.")
		return
	}
	ctx = context.WithoutCancel(ctx)
	if run.JobID != "" {
		if err := h.jobs.Cancel(ctx, run.JobID); err != nil {
			slog.Error("cancel training job", "id", run.ID, "err", err)
			writeError(w, http.StatusServiceUnavailable, "queue_unavailable", "Antrean training tidak tersedia. Coba lagi.")
			return
		}
	}
	err = h.runs.Delete(ctx, run.ID)
	if errors.Is(err, training.ErrNotRunning) {
		// Selesai diimpor di antara Get dan Delete: jangan sentuh objek model.
		writeError(w, http.StatusConflict, "not_running", "Training sudah tidak berjalan.")
		return
	}
	if errors.Is(err, training.ErrNotFound) {
		trainingNotFound(w)
		return
	}
	if err != nil {
		dbError(w, "delete training", err)
		return
	}
	h.cleanup(ctx, run.ID, true, true)
	w.WriteHeader(http.StatusNoContent)
}

type previewTokenJSON struct {
	Original string  `json:"original"`
	Result   *string `json:"result"`
}

type previewItemJSON struct {
	RowNo  int                `json:"row_no"`
	Teks   string             `json:"teks"`
	Tokens []previewTokenJSON `json:"tokens"`
}

const previewRows = 2

func (h *trainingHandlers) preview(w http.ResponseWriter, r *http.Request, user auth.User) {
	var body struct {
		AnnotationRunID string          `json:"annotation_run_id"`
		Library         string          `json:"library"`
		Preprocess      *preprocessBody `json:"preprocess"`
		RowNos          []int           `json:"row_nos"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AnnotationRunID == "" ||
		!training.KnownLibrary(body.Library) || len(body.RowNos) > previewRows {
		invalidTrainRequest(w)
		return
	}
	for _, n := range body.RowNos {
		if n <= 0 {
			invalidTrainRequest(w)
			return
		}
	}
	steps, ok := body.Preprocess.steps()
	if !ok {
		invalidTrainRequest(w)
		return
	}
	ctx := r.Context()
	ann, ok := h.doneAnnotation(w, ctx, user.ID, body.AnnotationRunID)
	if !ok {
		return
	}
	rows, err := h.runs.Sample(ctx, ann.ID, body.RowNos, previewRows)
	if err != nil {
		dbError(w, "sample training texts", err)
		return
	}
	out := make([]previewItemJSON, 0, len(rows))
	if len(rows) > 0 {
		texts := make([]string, len(rows))
		for i, row := range rows {
			texts[i] = row.Teks
		}
		res, err := h.pre.Preprocess(ctx, body.Library, steps, texts)
		if errors.Is(err, mlclient.ErrInvalid) {
			invalidTrainRequest(w)
			return
		}
		if err == nil && len(res) != len(rows) {
			err = errors.New("jumlah hasil pratinjau tidak sama dengan jumlah teks")
		}
		if err != nil {
			slog.Error("preview preprocess", "err", err)
			writeError(w, http.StatusServiceUnavailable, "ml_unavailable", "Pratinjau tidak tersedia.")
			return
		}
		for i, row := range rows {
			toks := make([]previewTokenJSON, 0, len(res[i]))
			for _, t := range res[i] {
				toks = append(toks, previewTokenJSON{Original: t.Original, Result: t.Result})
			}
			out = append(out, previewItemJSON{RowNo: row.RowNo, Teks: row.Teks, Tokens: toks})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// trainingRunning: true (dan respons 409 sudah ditulis) bila hapus dataset harus ditolak karena training berjalan.
func trainingRunning(w http.ResponseWriter, ctx context.Context, store TrainingStore, sync func(context.Context),
	datasetID string) bool {
	if store == nil {
		return false
	}
	if sync != nil {
		sync(ctx)
	}
	busy, err := store.RunningForDataset(ctx, datasetID)
	if err != nil {
		dbError(w, "training running", err)
		return true
	}
	if busy {
		writeError(w, http.StatusConflict, "training_running", "Dataset sedang dipakai training. Tunggu sampai selesai.")
		return true
	}
	return false
}
