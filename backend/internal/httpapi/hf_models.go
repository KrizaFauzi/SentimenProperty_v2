package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotator"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/hf"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
)

// Model Hugging Face penanda sentimen (kartu "Model Hugging Face" di Model & Dataset).
// Alur: prompt/Feature-BE/MODEL_DATASET.md.

const downloadJobType = "download_hf_model"

// ModelStore menyimpan daftar model per akun dan file bersamanya (implementasi: annotator.Store). Method dengan
// owner hanya melihat milik akun itu; method *File mengubah file bersama (semua akun pemakainya ikut berubah).
type ModelStore interface {
	AddExisting(ctx context.Context, owner, repo string) (annotator.Model, bool, error)
	AddNew(ctx context.Context, owner string, n annotator.NewModel) (annotator.Model, bool, error)
	List(ctx context.Context, owner string) ([]annotator.Model, error)
	Get(ctx context.Context, owner, id string) (annotator.Model, error)
	Remove(ctx context.Context, owner, id string, deleteFiles func(ctx context.Context, storageKey string) error) error
	ClaimRetry(ctx context.Context, fileID string) (bool, error)
	SetFileJob(ctx context.Context, fileID, jobID string) error
	MarkFileReady(ctx context.Context, fileID string, size int64, files int, at time.Time) error
	MarkFileFailed(ctx context.Context, fileID, msg string) error
	SetLabelMap(ctx context.Context, id string, m map[string]string) error
}

// HFInspector memeriksa model di Hugging Face (implementasi: hf.Client).
type HFInspector interface {
	Inspect(ctx context.Context, repo, revision string) (hf.Info, error)
}

// ObjectStore membaca dan menghapus file model di SeaweedFS (implementasi: storage.Client).
type ObjectStore interface {
	ReadObject(ctx context.Context, bucket, key string) ([]byte, error)
	DeletePrefix(ctx context.Context, bucket, prefix string) error
}

type hfModelHandlers struct {
	models  ModelStore
	hub     HFInspector
	objects ObjectStore
	jobs    JobQueue
	runs    AnnotationStore
	// syncAnnotations menyelesaikan hasil anotasi yang berjalan sebelum pengaman hapus (router).
	syncAnnotations func(context.Context)
	bucket          string
	now             func() time.Time
}

func newHFModelHandlers(d Deps) *hfModelHandlers {
	h := &hfModelHandlers{models: d.Models, hub: d.HF, objects: d.Objects, jobs: d.Jobs, runs: d.Annotations,
		bucket: d.ModelsBucket, now: d.Now}
	if h.now == nil {
		h.now = time.Now
	}
	return h
}

type addedByJSON struct {
	Name string `json:"name"`
}

type hfModelJSON struct {
	ID            string            `json:"id"`
	Repo          string            `json:"repo"`
	Revision      string            `json:"revision"`
	Status        string            `json:"status"`
	Progress      int               `json:"progress"`
	Message       string            `json:"message"`
	SizeBytes     int64             `json:"size_bytes"`
	FileCount     int               `json:"file_count"`
	Labels        []annotator.Label `json:"labels"`
	LabelMap      map[string]string `json:"label_map"`
	ModelType     string            `json:"model_type"`
	License       string            `json:"license"`
	WeightsFormat string            `json:"weights_format"`
	Error         string            `json:"error"`
	AddedBy       *addedByJSON      `json:"added_by"`
	CreatedAt     time.Time         `json:"created_at"`
	DownloadedAt  *time.Time        `json:"downloaded_at"`
}

func toJSON(m annotator.Model, progress int, message string) hfModelJSON {
	out := hfModelJSON{
		ID: m.ID, Repo: m.Repo, Revision: m.Revision, Status: m.Status, Progress: progress, Message: message,
		SizeBytes: m.SizeBytes, FileCount: m.FileCount, Labels: m.Labels, ModelType: m.ModelType,
		License: m.License, WeightsFormat: m.WeightsFormat, Error: m.Error, CreatedAt: m.CreatedAt,
		DownloadedAt: m.DownloadedAt,
	}
	if out.Labels == nil {
		out.Labels = []annotator.Label{}
	}
	out.LabelMap = m.LabelMap
	if out.LabelMap == nil {
		out.LabelMap = map[string]string{}
	}
	if m.AddedByName != "" {
		out.AddedBy = &addedByJSON{Name: m.AddedByName}
	}
	return out
}

// downloadPayload adalah payload job download_hf_model (dibaca ml/src/ml/hfmodel.py). ModelID = id file bersama
// (model_files), hanya untuk log worker.
type downloadPayload struct {
	ModelID       string    `json:"model_id"`
	Repo          string    `json:"repo"`
	Revision      string    `json:"revision"`
	Files         []hf.File `json:"files"`
	WeightsFormat string    `json:"weights_format"`
	Bucket        string    `json:"bucket"`
	Prefix        string    `json:"prefix"`
}

// manifest adalah manifest.json yang ditulis worker paling akhir.
type manifest struct {
	Files []hf.File `json:"files"`
}

func dbError(w http.ResponseWriter, what string, err error) {
	slog.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "db_unavailable", "data model tidak dapat dibaca")
}

// hfError menulis galat pemeriksaan Hugging Face dengan pesan untuk kartu.
func hfError(w http.ResponseWriter, err error) {
	table := []struct {
		err    error
		status int
		code   string
		msg    string
	}{
		{hf.ErrNotFound, 422, "hf_not_found", "Model tidak ditemukan atau privat."},
		{hf.ErrGated, 422, "hf_gated", "Model ini butuh persetujuan akses di Hugging Face."},
		{hf.ErrNotClassifier, 422, "hf_not_classifier", "Bukan model klasifikasi teks."},
		{hf.ErrNoLabels, 422, "hf_no_labels", "Model tidak punya daftar label."},
		{hf.ErrNoWeights, 422, "hf_no_weights", "Model tidak punya file yang bisa dipakai."},
		{hf.ErrTooLarge, 422, "hf_too_large", "Model terlalu besar (maks 2 GB)."},
	}
	for _, e := range table {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code, e.msg)
			return
		}
	}
	slog.Warn("hugging face unavailable", "err", err)
	writeError(w, http.StatusBadGateway, "hf_unavailable", "Hugging Face sedang tidak bisa dihubungi. Coba lagi.")
}

// enqueue mengantrekan unduhan file model dan mencatat job-nya di file bersama.
func (h *hfModelHandlers) enqueue(ctx context.Context, m annotator.Model, info hf.Info) error {
	jobID, err := h.jobs.Enqueue(ctx, downloadJobType, downloadPayload{
		ModelID: m.FileID, Repo: info.Repo, Revision: info.Revision, Files: info.Files,
		WeightsFormat: info.WeightsFormat, Bucket: h.bucket, Prefix: m.StorageKey,
	})
	if err != nil {
		return err
	}
	return h.models.SetFileJob(ctx, m.FileID, jobID)
}

// queueDownMsg: antrean unduhan tidak bisa dipakai; disimpan di file agar akun lain yang memakainya melihat alasannya.
const queueDownMsg = "Antrean unduhan tidak tersedia. Coba lagi."

// sync menyelesaikan file downloading dari status job-nya dan mengembalikan progres yang ditampilkan.
// Galat sementara (Redis/Postgres/S3) hanya dicatat; file dibiarkan apa adanya.
func (h *hfModelHandlers) sync(ctx context.Context, m *annotator.Model) (int, string) {
	if m.Status != annotator.StatusDownloading || m.JobID == "" {
		return 0, ""
	}
	fail := func(msg string) (int, string) {
		if err := h.models.MarkFileFailed(ctx, m.FileID, msg); err != nil {
			slog.Error("mark model failed", "id", m.ID, "err", err)
			return 0, ""
		}
		m.Status, m.Error = annotator.StatusFailed, msg
		return 0, ""
	}
	st, ok, err := h.jobs.Get(ctx, m.JobID)
	if err != nil {
		slog.Error("get download job", "id", m.ID, "err", err)
		return 0, ""
	}
	if !ok {
		return fail("Status unduhan hilang. Coba lagi.")
	}
	switch st.Status {
	case "done":
		body, err := h.objects.ReadObject(ctx, h.bucket, m.StorageKey+"manifest.json")
		var man manifest
		if errors.Is(err, storage.ErrObjectNotFound) || (err == nil && json.Unmarshal(body, &man) != nil) {
			return fail("File model tidak lengkap. Coba lagi.")
		}
		if err != nil {
			slog.Error("read manifest", "id", m.ID, "err", err)
			return 100, ""
		}
		var size int64
		for _, f := range man.Files {
			size += f.Size
		}
		at := h.now().UTC()
		if err := h.models.MarkFileReady(ctx, m.FileID, size, len(man.Files), at); err != nil {
			slog.Error("mark model ready", "id", m.ID, "err", err)
			return 100, ""
		}
		m.Status, m.Error, m.SizeBytes, m.FileCount, m.DownloadedAt = annotator.StatusReady, "", size, len(man.Files), &at
		return 0, ""
	case "failed":
		return fail("Unduhan gagal: " + st.Message)
	default:
		return st.Progress, st.Message
	}
}

func (h *hfModelHandlers) list(w http.ResponseWriter, r *http.Request, user auth.User) {
	models, err := h.models.List(r.Context(), user.ID)
	if err != nil {
		dbError(w, "list models", err)
		return
	}
	out := make([]hfModelJSON, 0, len(models))
	for i := range models {
		p, msg := h.sync(r.Context(), &models[i])
		out = append(out, toJSON(models[i], p, msg))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *hfModelHandlers) add(w http.ResponseWriter, r *http.Request, user auth.User) {
	var body struct {
		Link string `json:"link"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	repo, ok := "", false
	if json.NewDecoder(r.Body).Decode(&body) == nil {
		repo, ok = hf.ParseLink(body.Link)
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_link", "Link model tidak dikenali.")
		return
	}
	ctx := r.Context()
	duplicate := func() { writeError(w, http.StatusConflict, "duplicate", "Model ini sudah ada di daftar.") }
	// File model ini sudah ada di sistem (akun lain sudah mengunduhnya, atau sedang): langsung terdaftar.
	m, ok, err := h.models.AddExisting(ctx, user.ID, repo)
	if errors.Is(err, annotator.ErrDuplicate) {
		duplicate()
		return
	}
	if err != nil {
		dbError(w, "add existing model", err)
		return
	}
	if ok {
		p, msg := h.sync(ctx, &m)
		writeJSON(w, http.StatusCreated, toJSON(m, p, msg))
		return
	}
	info, err := h.hub.Inspect(ctx, repo, "")
	if err != nil {
		hfError(w, err)
		return
	}
	m, download, err := h.models.AddNew(ctx, user.ID, annotator.NewModel{
		Repo: info.Repo, Revision: info.Revision, PipelineTag: info.PipelineTag, ModelType: info.ModelType,
		License: info.License, WeightsFormat: info.WeightsFormat, Labels: info.Labels, SizeBytes: info.SizeBytes,
	})
	if errors.Is(err, annotator.ErrDuplicate) {
		duplicate()
		return
	}
	if err != nil {
		dbError(w, "add new model", err)
		return
	}
	if download {
		// Baris sudah tercatat: jangan batal karena klien terputus, atau file tertahan downloading tanpa job.
		ctx = context.WithoutCancel(ctx)
		if err := h.enqueue(ctx, m, info); err != nil {
			slog.Error("enqueue model download", "id", m.ID, "err", err)
			if err := h.models.MarkFileFailed(ctx, m.FileID, queueDownMsg); err != nil {
				slog.Error("mark model file failed", "file", m.FileID, "err", err)
			}
			if err := h.models.Remove(ctx, user.ID, m.ID, h.deleteFiles); err != nil {
				slog.Error("remove model after enqueue failure", "id", m.ID, "err", err)
			}
			writeError(w, http.StatusServiceUnavailable, "queue_unavailable", queueDownMsg)
			return
		}
	}
	if m, err = h.models.Get(ctx, user.ID, m.ID); err != nil {
		dbError(w, "get model", err)
		return
	}
	writeJSON(w, http.StatusCreated, toJSON(m, 0, ""))
}

// deleteFiles menghapus semua objek file model di bucket models.
func (h *hfModelHandlers) deleteFiles(ctx context.Context, storageKey string) error {
	return h.objects.DeletePrefix(ctx, h.bucket, storageKey)
}

// find membaca model {id} milik user lalu menyelaraskan statusnya; false bila respons galat sudah ditulis.
func (h *hfModelHandlers) find(w http.ResponseWriter, r *http.Request, user auth.User) (annotator.Model, bool) {
	m, err := h.models.Get(r.Context(), user.ID, r.PathValue("id"))
	if errors.Is(err, annotator.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Model tidak ditemukan.")
		return m, false
	}
	if err != nil {
		dbError(w, "get model", err)
		return m, false
	}
	h.sync(r.Context(), &m)
	return m, true
}

func (h *hfModelHandlers) retry(w http.ResponseWriter, r *http.Request, user auth.User) {
	m, ok := h.find(w, r, user)
	if !ok {
		return
	}
	notFailed := func() {
		writeError(w, http.StatusConflict, "not_failed", "Hanya model yang gagal yang bisa diulang.")
	}
	if m.Status != annotator.StatusFailed {
		notFailed()
		return
	}
	ctx := r.Context()
	info, err := h.hub.Inspect(ctx, m.Repo, m.Revision)
	if err != nil {
		hfError(w, err)
		return
	}
	// File bersama: hanya satu ulangi yang mengantrekan unduhan (yang lain sudah diulang akun lain).
	claimed, err := h.models.ClaimRetry(ctx, m.FileID)
	if err != nil {
		dbError(w, "claim model retry", err)
		return
	}
	if !claimed {
		notFailed()
		return
	}
	ctx = context.WithoutCancel(ctx)
	if err := h.enqueue(ctx, m, info); err != nil {
		slog.Error("enqueue model retry", "id", m.ID, "err", err)
		if err := h.models.MarkFileFailed(ctx, m.FileID, queueDownMsg); err != nil {
			slog.Error("mark model file failed", "file", m.FileID, "err", err)
		}
		writeError(w, http.StatusServiceUnavailable, "queue_unavailable", queueDownMsg)
		return
	}
	if m, err = h.models.Get(ctx, user.ID, m.ID); err != nil {
		dbError(w, "get model", err)
		return
	}
	writeJSON(w, http.StatusAccepted, toJSON(m, 0, ""))
}

func (h *hfModelHandlers) remove(w http.ResponseWriter, r *http.Request, user auth.User) {
	m, ok := h.find(w, r, user)
	if !ok {
		return
	}
	downloading := func() {
		writeError(w, http.StatusConflict, "downloading", "Model sedang diunduh. Tunggu sampai selesai.")
	}
	if m.Status == annotator.StatusDownloading {
		downloading()
		return
	}
	if annotationRunning(w, r.Context(), h.runs, h.syncAnnotations, AnnotationStore.RunningForModel, m.ID, "Model") {
		return
	}
	// File ikut dihapus hanya bila tidak ada akun lain yang memakainya (annotator.Store.Remove).
	fileErr := false
	err := h.models.Remove(r.Context(), user.ID, m.ID, func(ctx context.Context, key string) error {
		err := h.deleteFiles(ctx, key)
		fileErr = err != nil
		return err
	})
	switch {
	case err == nil, errors.Is(err, annotator.ErrNotFound):
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, annotator.ErrDownloading):
		downloading()
	case fileErr:
		slog.Error("delete model files", "id", m.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "storage_unavailable", "File model tidak dapat dihapus.")
	default:
		dbError(w, "remove model", err)
	}
}
