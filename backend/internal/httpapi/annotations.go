package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotation"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotator"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/dataset"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
)

// Hasil anotasi (halaman Anotasi). Go mencatat hasil lalu mengantrekan annotate_dataset; ml-worker menulis
// JSONL ke SeaweedFS; setelah job selesai, Go mengimpornya ke Postgres (sync: SyncLoop dan saat riwayat dibaca).
// Aturan: prompt/Feature-BE/hasil_anotasi.md.

const annotateJobType = "annotate_dataset"

// AnnotationStore menyimpan hasil anotasi (implementasi: annotation.Store).
type AnnotationStore interface {
	Create(ctx context.Context, n annotation.NewRun) (annotation.Run, error)
	List(ctx context.Context, owner, datasetID string) ([]annotation.Run, error)
	Get(ctx context.Context, owner, id string) (annotation.Run, error)
	SetJob(ctx context.Context, id, jobID string) error
	MarkFailed(ctx context.Context, id, msg string) error
	Complete(ctx context.Context, id string, rows []annotation.ResultRow) error
	Texts(ctx context.Context, id string, f annotation.TextFilter) (annotation.TextPage, error)
	RunningForDataset(ctx context.Context, datasetID string) (bool, error)
	RunningForModel(ctx context.Context, modelID string) (bool, error)
	Running(ctx context.Context) (annotation.Run, bool, error)
}

// AnnotationFiles membaca dan menghapus file hasil worker (implementasi: storage.Client).
type AnnotationFiles interface {
	ReadObject(ctx context.Context, bucket, key string) ([]byte, error)
	DeleteObject(ctx context.Context, bucket, key string) error
}

type annotationHandlers struct {
	runs           AnnotationStore
	files          AnnotationFiles
	datasets       DatasetStore
	models         ModelStore
	jobs           JobQueue
	datasetsBucket string
	modelsBucket   string
	now            func() time.Time
}

// staleWithoutJob: hasil running tanpa job selama ini dianggap gagal diantrekan (server mati di antara
// Create dan SetJob).
const staleWithoutJob = time.Minute

func newAnnotationHandlers(d Deps) *annotationHandlers {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &annotationHandlers{runs: d.Annotations, files: d.AnnotationFiles, datasets: d.Datasets,
		models: d.Models, jobs: d.Jobs, datasetsBucket: d.DatasetsBucket, modelsBucket: d.ModelsBucket, now: now}
}

type runCountsJSON struct {
	Pos int `json:"pos"`
	Neu int `json:"neu"`
	Neg int `json:"neg"`
}

type runJSON struct {
	ID         string            `json:"id"`
	DatasetID  string            `json:"dataset_id"`
	ModelID    *string           `json:"model_id"`
	ModelRepo  string            `json:"model_repo"`
	Number     int               `json:"number"`
	LabelMap   map[string]string `json:"label_map"`
	Status     string            `json:"status"`
	Progress   int               `json:"progress"`
	Message    string            `json:"message"`
	Error      string            `json:"error"`
	Total      int               `json:"total"`
	Counts     runCountsJSON     `json:"counts"`
	Skipped    int               `json:"skipped"`
	CreatedAt  time.Time         `json:"created_at"`
	FinishedAt *time.Time        `json:"finished_at"`
}

func runToJSON(r annotation.Run, progress int, message string) runJSON {
	lm := map[string]string(r.LabelMap)
	if lm == nil {
		lm = map[string]string{}
	}
	return runJSON{
		ID: r.ID, DatasetID: r.DatasetID, ModelID: r.ModelID, ModelRepo: r.ModelRepo, Number: r.Number,
		LabelMap: lm, Status: r.Status, Progress: progress, Message: message, Error: r.Error, Total: r.Total,
		Counts: runCountsJSON{Pos: r.Pos, Neu: r.Neu, Neg: r.Neg}, Skipped: r.Skipped,
		CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt,
	}
}

type textJSON struct {
	RowNo    int     `json:"row_no"`
	Teks     string  `json:"teks"`
	Daerah   string  `json:"daerah"`
	Sumber   string  `json:"sumber"`
	Tanggal  *string `json:"tanggal"`
	RawLabel string  `json:"raw_label"`
	Score    float32 `json:"score"`
	Kind     *string `json:"kind"`
}

type textCountsJSON struct {
	All     int `json:"all"`
	Pos     int `json:"pos"`
	Neu     int `json:"neu"`
	Neg     int `json:"neg"`
	Ignored int `json:"ignored"`
}

type textPageJSON struct {
	Total  int            `json:"total"`
	Counts textCountsJSON `json:"counts"`
	Items  []textJSON     `json:"items"`
}

// annotatePayload adalah payload job annotate_dataset (dibaca ml/src/ml/annotate.py).
type annotatePayload struct {
	RunID         string `json:"run_id"`
	DatasetBucket string `json:"dataset_bucket"`
	DatasetKey    string `json:"dataset_key"`
	ModelBucket   string `json:"model_bucket"`
	ModelPrefix   string `json:"model_prefix"`
	ResultBucket  string `json:"result_bucket"`
	ResultKey     string `json:"result_key"`
}

func resultKey(runID string) string { return "annotations/" + runID + ".jsonl" }

func runNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", "Hasil anotasi tidak ditemukan.")
}

// sync menyelesaikan hasil running dari status job-nya dan mengembalikan progres yang ditampilkan.
// Galat sementara (Redis/Postgres/S3) hanya dicatat; hasil dibiarkan running. Galat data → gagal.
func (h *annotationHandlers) sync(ctx context.Context, r *annotation.Run) (int, string) {
	if r.Status != annotation.StatusRunning {
		return 0, ""
	}
	fail := func(msg string) (int, string) {
		if err := h.runs.MarkFailed(ctx, r.ID, msg); err != nil {
			slog.Error("mark annotation failed", "id", r.ID, "err", err)
			return 0, ""
		}
		// Sync latar dan permintaan halaman bisa bersamaan: yang lain mungkin sudah menyelesaikannya lebih dulu.
		if fresh, err := h.runs.Get(ctx, r.OwnerID, r.ID); err == nil && fresh.Status == annotation.StatusDone {
			*r = fresh
			return 0, ""
		}
		r.Status, r.Error = annotation.StatusFailed, msg
		return 0, ""
	}
	if r.JobID == "" {
		if h.now().Sub(r.CreatedAt) > staleWithoutJob {
			return fail("Antrean anotasi tidak tersedia. Coba lagi.")
		}
		return 0, ""
	}
	st, ok, err := h.jobs.Get(ctx, r.JobID)
	if err != nil {
		slog.Error("get annotate job", "id", r.ID, "err", err)
		return 0, ""
	}
	if !ok {
		return fail("Status anotasi hilang. Coba lagi.")
	}
	switch st.Status {
	case "done":
		key := resultKey(r.ID)
		body, err := h.files.ReadObject(ctx, h.datasetsBucket, key)
		if errors.Is(err, storage.ErrObjectNotFound) {
			return fail("Hasil anotasi tidak ditemukan. Coba lagi.")
		}
		if err != nil {
			slog.Error("read annotation result", "id", r.ID, "err", err)
			return 100, importingMessage
		}
		rows, err := annotation.ParseResults(body)
		if err != nil {
			slog.Error("parse annotation result", "id", r.ID, "err", err)
			return fail("Hasil anotasi rusak. Coba lagi.")
		}
		err = h.runs.Complete(ctx, r.ID, rows)
		if errors.Is(err, annotation.ErrLabelMismatch) {
			return fail("Label model tidak cocok dengan pemetaan.")
		}
		if errors.Is(err, annotation.ErrBadData) {
			slog.Error("complete annotation: bad data", "id", r.ID, "err", err)
			return fail("Hasil anotasi rusak. Coba lagi.")
		}
		if err != nil {
			slog.Error("complete annotation", "id", r.ID, "err", err)
			return 100, importingMessage
		}
		if err := h.files.DeleteObject(ctx, h.datasetsBucket, key); err != nil {
			slog.Warn("delete annotation result", "id", r.ID, "err", err)
		}
		if fresh, err := h.runs.Get(ctx, r.OwnerID, r.ID); err == nil {
			*r = fresh
		} else {
			r.Status = annotation.StatusDone
		}
		return 0, ""
	case "failed":
		return fail("Anotasi gagal: " + st.Message)
	default:
		return st.Progress, st.Message
	}
}

// importingMessage: job selesai, impor ke Postgres belum berhasil (akan dicoba lagi pada permintaan berikutnya).
const importingMessage = "mengimpor hasil"

// syncRunning menyelesaikan hasil yang sedang berjalan di dataset mana pun. Dipanggil sebelum keputusan yang
// bergantung pada "ada anotasi berjalan" (riwayat, mulai, hapus dataset/model), agar hasil yang sebenarnya
// sudah selesai di worker tidak menahan semuanya hanya karena riwayat datasetnya belum dibuka.
func (h *annotationHandlers) syncRunning(ctx context.Context) {
	h.syncRunningRun(ctx)
}

// syncRunningRun seperti syncRunning, dan mengembalikan id hasil yang disinkronkan beserta progresnya.
func (h *annotationHandlers) syncRunningRun(ctx context.Context) (id string, progress int, message string) {
	if h.runs == nil {
		return "", 0, ""
	}
	run, ok, err := h.runs.Running(ctx)
	if err != nil {
		slog.Error("running annotation", "err", err)
		return "", 0, ""
	}
	if !ok {
		return "", 0, ""
	}
	progress, message = h.sync(ctx, &run)
	return run.ID, progress, message
}

func (h *annotationHandlers) list(w http.ResponseWriter, r *http.Request, user auth.User) {
	datasetID := r.URL.Query().Get("dataset_id")
	if datasetID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "dataset_id wajib diisi.")
		return
	}
	syncedID, syncedP, syncedMsg := h.syncRunningRun(r.Context())
	runs, err := h.runs.List(r.Context(), user.ID, datasetID)
	if err != nil {
		dbError(w, "list annotations", err)
		return
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].Number > runs[j].Number })
	out := make([]runJSON, 0, len(runs))
	for i := range runs {
		p, msg := syncedP, syncedMsg
		if runs[i].ID != syncedID {
			p, msg = h.sync(r.Context(), &runs[i])
		} else if runs[i].Status != annotation.StatusRunning {
			p, msg = 0, ""
		}
		out = append(out, runToJSON(runs[i], p, msg))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *annotationHandlers) start(w http.ResponseWriter, r *http.Request, user auth.User) {
	var body struct {
		DatasetID string              `json:"dataset_id"`
		ModelID   string              `json:"model_id"`
		LabelMap  annotation.LabelMap `json:"label_map"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DatasetID == "" || body.ModelID == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Permintaan tidak valid.")
		return
	}
	ctx := r.Context()
	d, err := h.datasets.Get(ctx, user.ID, body.DatasetID)
	if errors.Is(err, dataset.ErrNotFound) {
		writeError(w, http.StatusNotFound, "dataset_not_found", "Dataset tidak ditemukan.")
		return
	}
	if err != nil {
		dbError(w, "get dataset", err)
		return
	}
	m, err := h.models.Get(ctx, user.ID, body.ModelID)
	if errors.Is(err, annotator.ErrNotFound) {
		writeError(w, http.StatusNotFound, "model_not_found", "Model tidak ditemukan.")
		return
	}
	if err != nil {
		dbError(w, "get model", err)
		return
	}
	if m.Status != annotator.StatusReady {
		writeError(w, http.StatusConflict, "model_not_ready", "Model belum siap pakai.")
		return
	}
	labels := make([]string, len(m.Labels))
	for i, l := range m.Labels {
		labels[i] = l.Name
	}
	if body.LabelMap.Validate(labels) != nil {
		writeError(w, http.StatusBadRequest, "invalid_label_map",
			"Pilih sentimen untuk setiap label model; minimal satu bukan Abaikan.")
		return
	}
	newRun := annotation.NewRun{
		DatasetID: d.ID, ModelID: m.ID, ModelRepo: m.Repo, ModelRevision: m.Revision, LabelMap: body.LabelMap,
		CreatedBy: user.ID,
	}
	run, err := h.runs.Create(ctx, newRun)
	if errors.Is(err, annotation.ErrBusy) {
		// Mungkin yang "berjalan" sudah selesai di worker tapi belum diimpor: selesaikan, lalu coba sekali lagi.
		h.syncRunning(ctx)
		run, err = h.runs.Create(ctx, newRun)
	}
	if errors.Is(err, annotation.ErrBusy) {
		writeError(w, http.StatusConflict, "busy", "Sedang ada anotasi lain yang berjalan. Tunggu sampai selesai.")
		return
	}
	if err != nil {
		dbError(w, "create annotation", err)
		return
	}
	// Hasil sudah tercatat: sisa langkah tidak boleh batal karena klien terputus, atau hasil tertahan running.
	ctx = context.WithoutCancel(ctx)
	if err := h.models.SetLabelMap(ctx, m.ID, body.LabelMap); err != nil {
		slog.Warn("save label map", "model", m.ID, "err", err)
	}
	jobID, err := h.jobs.Enqueue(ctx, annotateJobType, annotatePayload{
		RunID: run.ID, DatasetBucket: h.datasetsBucket, DatasetKey: d.StorageKey, ModelBucket: h.modelsBucket,
		ModelPrefix: m.StorageKey, ResultBucket: h.datasetsBucket, ResultKey: resultKey(run.ID),
	})
	if err == nil {
		err = h.runs.SetJob(ctx, run.ID, jobID)
	}
	if err != nil {
		slog.Error("enqueue annotation", "id", run.ID, "err", err)
		if err := h.runs.MarkFailed(ctx, run.ID, "Antrean anotasi tidak tersedia. Coba lagi."); err != nil {
			slog.Error("mark annotation failed", "id", run.ID, "err", err)
		}
		writeError(w, http.StatusServiceUnavailable, "queue_unavailable", "Antrean anotasi tidak tersedia. Coba lagi.")
		return
	}
	run.JobID = jobID
	writeJSON(w, http.StatusAccepted, runToJSON(run, 0, ""))
}

var textKinds = map[string]bool{"": true, "pos": true, "neu": true, "neg": true, "ignored": true}

func queryInt(v string) (int, bool) {
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 0
}

func (h *annotationHandlers) texts(w http.ResponseWriter, r *http.Request, user auth.User) {
	q := r.URL.Query()
	offset, okOffset := queryInt(q.Get("offset"))
	limit, okLimit := queryInt(q.Get("limit"))
	kind := q.Get("kind")
	if !okOffset || !okLimit || !textKinds[kind] {
		writeError(w, http.StatusBadRequest, "invalid_request", "Filter tidak valid.")
		return
	}
	ctx := r.Context()
	run, err := h.runs.Get(ctx, user.ID, r.PathValue("id"))
	if errors.Is(err, annotation.ErrNotFound) {
		runNotFound(w)
		return
	}
	if err != nil {
		dbError(w, "get annotation", err)
		return
	}
	if run.Status != annotation.StatusDone {
		writeError(w, http.StatusConflict, "not_done", "Hasil anotasi belum selesai.")
		return
	}
	page, err := h.runs.Texts(ctx, run.ID, annotation.TextFilter{
		Kind: kind, Query: q.Get("q"), Offset: offset, Limit: min(limit, annotation.MaxLimit),
	})
	if errors.Is(err, annotation.ErrNotFound) {
		runNotFound(w)
		return
	}
	if err != nil {
		dbError(w, "list annotation texts", err)
		return
	}
	out := textPageJSON{Total: page.Total, Counts: textCountsJSON(page.Counts), Items: make([]textJSON, 0, len(page.Items))}
	for _, t := range page.Items {
		var day *string
		if t.Tanggal != nil {
			s := t.Tanggal.Format(time.DateOnly)
			day = &s
		}
		out.Items = append(out.Items, textJSON{RowNo: t.RowNo, Teks: t.Teks, Daerah: t.Daerah, Sumber: t.Sumber,
			Tanggal: day, RawLabel: t.RawLabel, Score: t.Score, Kind: t.Kind})
	}
	writeJSON(w, http.StatusOK, out)
}

// annotationRunning: true (dan respons 409 sudah ditulis) bila hapus harus ditolak karena anotasi berjalan.
// running = RunningForDataset / RunningForModel; store nil = fitur anotasi tidak dipasang (test lama).
func annotationRunning(w http.ResponseWriter, ctx context.Context, store AnnotationStore, sync func(context.Context),
	running func(AnnotationStore, context.Context, string) (bool, error), id, what string) bool {
	if store == nil {
		return false
	}
	if sync != nil {
		sync(ctx)
	}
	busy, err := running(store, ctx, id)
	if err != nil {
		dbError(w, "annotation running", err)
		return true
	}
	if busy {
		writeError(w, http.StatusConflict, "annotation_running", what+" sedang dipakai anotasi. Tunggu sampai selesai.")
		return true
	}
	return false
}
