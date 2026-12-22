package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotation"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotator"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/dataset"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
)

// --- palsu ---

type fakeAnnotations struct {
	runs       map[string]*annotation.Run
	created    []annotation.NewRun
	createErr  error
	completed  map[string][]annotation.ResultRow
	completeEr error
	texts      annotation.TextPage
	filters    []annotation.TextFilter
	runningDS  map[string]bool
	runningMdl map[string]bool
	onCreate   func()
}

// newFakeAnnotations: OwnerID kosong = "u1".
func newFakeAnnotations(rs ...annotation.Run) *fakeAnnotations {
	f := &fakeAnnotations{runs: map[string]*annotation.Run{}, completed: map[string][]annotation.ResultRow{},
		runningDS: map[string]bool{}, runningMdl: map[string]bool{}}
	for _, r := range rs {
		r := r
		if r.OwnerID == "" {
			r.OwnerID = "u1"
		}
		f.runs[r.ID] = &r
	}
	return f
}

func (f *fakeAnnotations) Create(_ context.Context, n annotation.NewRun) (annotation.Run, error) {
	if f.createErr != nil {
		return annotation.Run{}, f.createErr
	}
	if _, ok, _ := f.Running(context.Background()); ok {
		return annotation.Run{}, annotation.ErrBusy
	}
	if f.onCreate != nil {
		f.onCreate()
	}
	f.created = append(f.created, n)
	id := "r" + string(rune('0'+len(f.created)))
	model := n.ModelID
	r := annotation.Run{ID: id, DatasetID: n.DatasetID, OwnerID: n.CreatedBy, ModelID: &model, ModelRepo: n.ModelRepo,
		ModelRevision: n.ModelRevision, Number: len(f.created), LabelMap: n.LabelMap,
		Status: annotation.StatusRunning, CreatedAt: testNow}
	f.runs[id] = &r
	return r, nil
}

func (f *fakeAnnotations) List(_ context.Context, owner, datasetID string) ([]annotation.Run, error) {
	out := []annotation.Run{}
	for _, r := range f.runs {
		if r.DatasetID == datasetID && r.OwnerID == owner {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeAnnotations) Get(_ context.Context, owner, id string) (annotation.Run, error) {
	r, ok := f.runs[id]
	if !ok || r.OwnerID != owner {
		return annotation.Run{}, annotation.ErrNotFound
	}
	return *r, nil
}

func (f *fakeAnnotations) SetJob(_ context.Context, id, jobID string) error {
	f.runs[id].JobID = jobID
	return nil
}

func (f *fakeAnnotations) MarkFailed(_ context.Context, id, msg string) error {
	if r := f.runs[id]; r.Status == annotation.StatusRunning {
		r.Status, r.Error = annotation.StatusFailed, msg
	}
	return nil
}

func (f *fakeAnnotations) Complete(_ context.Context, id string, rows []annotation.ResultRow) error {
	if f.completeEr != nil {
		return f.completeEr
	}
	f.completed[id] = rows
	f.runs[id].Status, f.runs[id].Total = annotation.StatusDone, len(rows)
	return nil
}

func (f *fakeAnnotations) Texts(_ context.Context, id string, tf annotation.TextFilter) (annotation.TextPage, error) {
	if _, ok := f.runs[id]; !ok {
		return annotation.TextPage{}, annotation.ErrNotFound
	}
	f.filters = append(f.filters, tf)
	return f.texts, nil
}

func (f *fakeAnnotations) Running(_ context.Context) (annotation.Run, bool, error) {
	for _, r := range f.runs {
		if r.Status == annotation.StatusRunning {
			return *r, true, nil
		}
	}
	return annotation.Run{}, false, nil
}

func (f *fakeAnnotations) RunningForDataset(_ context.Context, id string) (bool, error) {
	for _, r := range f.runs {
		if r.Status == annotation.StatusRunning && r.DatasetID == id {
			return true, nil
		}
	}
	return f.runningDS[id], nil
}

func (f *fakeAnnotations) RunningForModel(_ context.Context, id string) (bool, error) {
	for _, r := range f.runs {
		if r.Status == annotation.StatusRunning && r.ModelID != nil && *r.ModelID == id {
			return true, nil
		}
	}
	return f.runningMdl[id], nil
}

type fakeAnnFiles struct {
	objects map[string][]byte
	deleted []string
}

func (f *fakeAnnFiles) ReadObject(_ context.Context, bucket, key string) ([]byte, error) {
	b, ok := f.objects[bucket+"/"+key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return b, nil
}

func (f *fakeAnnFiles) DeleteObject(_ context.Context, bucket, key string) error {
	f.deleted = append(f.deleted, bucket+"/"+key)
	return nil
}

// --- perangkat test ---

type annEnv struct {
	runs     *fakeAnnotations
	datasets *fakeDatasets
	models   *fakeModels
	files    *fakeAnnFiles
	jobs     *recJobs
	cookies  []*http.Cookie
	cookiesB []*http.Cookie // akun kedua (u2)
	router   http.Handler
}

func readyModel() annotator.Model {
	return annotator.Model{
		ID: "m1", Repo: "crypter70/IndoBERT", Revision: "rev1", Status: annotator.StatusReady,
		StorageKey: "annotators/crypter70/IndoBERT/rev1/",
		Labels:     []annotator.Label{{ID: 0, Name: "POSITIVE"}, {ID: 1, Name: "NEUTRAL"}, {ID: 2, Name: "NEGATIVE"}},
	}
}

func newAnnEnv(rs ...annotation.Run) *annEnv {
	s := newFakeSessions()
	notReady := readyModel()
	notReady.ID, notReady.Status = "m2", annotator.StatusDownloading
	e := &annEnv{
		runs:     newFakeAnnotations(rs...),
		datasets: newFakeDatasets(dataset.Dataset{ID: "d1", FileName: "dataset.csv", StorageKey: "d1.csv"}),
		models:   newFakeModels(readyModel(), notReady),
		files:    &fakeAnnFiles{objects: map[string][]byte{}},
		jobs:     &recJobs{statuses: map[string]queue.Status{}},
		cookies:  validSession(s, testNow.Add(time.Hour)),
		cookiesB: sessionFor(s, "tok-b", userB),
	}
	e.router = NewRouter(Deps{
		Sessions: s, Now: func() time.Time { return testNow }, Jobs: e.jobs,
		Models: e.models, ModelsBucket: "models", Objects: &fakeObjects{objects: map[string][]byte{}},
		Datasets: e.datasets, DatasetsBucket: "datasets", DatasetFiles: &fakeFiles{},
		Annotations: e.runs, AnnotationFiles: e.files,
	})
	return e
}

func (e *annEnv) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range e.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

type runBody struct {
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
	Counts     map[string]int    `json:"counts"`
	Skipped    int               `json:"skipped"`
	CreatedAt  time.Time         `json:"created_at"`
	FinishedAt *time.Time        `json:"finished_at"`
}

func decodeRuns(t *testing.T, rec *httptest.ResponseRecorder) []runBody {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out []runBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func running(id, jobID string) annotation.Run {
	model := "m1"
	return annotation.Run{ID: id, DatasetID: "d1", ModelID: &model, ModelRepo: "crypter70/IndoBERT",
		ModelRevision: "rev1", Number: 1, LabelMap: annotation.LabelMap{"POSITIVE": "pos"},
		Status: annotation.StatusRunning, JobID: jobID, CreatedAt: testNow}
}

const goodStart = `{"dataset_id":"d1","model_id":"m1","label_map":{"POSITIVE":"pos","NEUTRAL":"neu","NEGATIVE":"neg"}}`

// --- test ---

func TestAnnotationsOtherAccount(t *testing.T) {
	r := running("r1", "")
	r.Status = annotation.StatusDone
	e := newAnnEnv(r)
	e.cookies = e.cookiesB
	rec := e.do("GET", "/api/annotations?dataset_id=d1", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("list u2 = %d %s", rec.Code, rec.Body.String())
	}
	assertError(t, e.do("GET", "/api/annotations/r1/texts", ""), http.StatusNotFound, "not_found")
}

func TestStartAnnotationOtherAccountDataset(t *testing.T) {
	e := newAnnEnv()
	e.datasets.rows["d1"] = dataset.Dataset{ID: "d1", FileName: "dataset.csv", StorageKey: "d1.csv", OwnerID: "u2"}
	assertError(t, e.do("POST", "/api/annotations", goodStart), http.StatusNotFound, "dataset_not_found")
	if len(e.jobs.enqueued) != 0 {
		t.Fatalf("enqueued = %+v", e.jobs.enqueued)
	}
}

func TestStartAnnotationOtherAccountModel(t *testing.T) {
	e := newAnnEnv()
	other := readyModel()
	other.ID, other.OwnerID, other.FileID = "m9", "u2", "f-m1"
	e.models.rows["m9"] = &other
	body := `{"dataset_id":"d1","model_id":"m9","label_map":{"POSITIVE":"pos","NEUTRAL":"neu","NEGATIVE":"neg"}}`
	assertError(t, e.do("POST", "/api/annotations", body), http.StatusNotFound, "model_not_found")
	if len(e.jobs.enqueued) != 0 {
		t.Fatalf("enqueued = %+v", e.jobs.enqueued)
	}
}

func TestAnnotations_RequireLogin(t *testing.T) {
	e := newAnnEnv()
	e.cookies = nil
	for _, r := range [][2]string{{"GET", "/api/annotations?dataset_id=d1"}, {"POST", "/api/annotations"},
		{"GET", "/api/annotations/r1/texts"}} {
		assertError(t, e.do(r[0], r[1], `{}`), http.StatusUnauthorized, "unauthenticated")
	}
}

func TestAnnotations_StartOK(t *testing.T) {
	e := newAnnEnv()
	rec := e.do("POST", "/api/annotations", goodStart)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got runBody
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Status != "running" || got.Number != 1 || got.ModelRepo != "crypter70/IndoBERT" || got.ModelID == nil ||
		got.Counts == nil || got.FinishedAt != nil {
		t.Fatalf("run = %+v", got)
	}
	n := e.runs.created[0]
	if n.DatasetID != "d1" || n.ModelID != "m1" || n.ModelRevision != "rev1" || n.CreatedBy == "" {
		t.Fatalf("new run = %+v", n)
	}
	if len(e.jobs.enqueued) != 1 || e.jobs.enqueued[0].jobType != "annotate_dataset" {
		t.Fatalf("enqueued = %+v", e.jobs.enqueued)
	}
	want := map[string]any{
		"run_id": got.ID, "dataset_bucket": "datasets", "dataset_key": "d1.csv", "model_bucket": "models",
		"model_prefix": "annotators/crypter70/IndoBERT/rev1/", "result_bucket": "datasets",
		"result_key": "annotations/" + got.ID + ".jsonl",
	}
	if !reflect.DeepEqual(e.jobs.enqueued[0].payload, want) {
		t.Fatalf("payload = %v", e.jobs.enqueued[0].payload)
	}
	if e.runs.runs[got.ID].JobID != "job-1" {
		t.Fatalf("job id = %q", e.runs.runs[got.ID].JobID)
	}
	if lm := e.models.rows["m1"].LabelMap; lm["NEGATIVE"] != "neg" || len(lm) != 3 {
		t.Fatalf("model label_map = %v", lm)
	}
}

func TestAnnotations_StartErrors(t *testing.T) {
	cases := []struct {
		name, body string
		setup      func(e *annEnv)
		status     int
		code       string
	}{
		{"rusak", `{`, nil, 400, "invalid_request"},
		{"dataset", strings.Replace(goodStart, `"d1"`, `"dx"`, 1), nil, 404, "dataset_not_found"},
		{"model", strings.Replace(goodStart, `"m1"`, `"mx"`, 1), nil, 404, "model_not_found"},
		{"belum siap", strings.Replace(goodStart, `"m1"`, `"m2"`, 1), nil, 409, "model_not_ready"},
		{"pemetaan", `{"dataset_id":"d1","model_id":"m1","label_map":{"POSITIVE":"pos"}}`, nil, 400, "invalid_label_map"},
		{"sibuk", goodStart, func(e *annEnv) { e.runs.createErr = annotation.ErrBusy }, 409, "busy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newAnnEnv()
			if c.setup != nil {
				c.setup(e)
			}
			assertError(t, e.do("POST", "/api/annotations", c.body), c.status, c.code)
		})
	}
	e := newAnnEnv()
	e.jobs.err = errors.New("redis down")
	assertError(t, e.do("POST", "/api/annotations", goodStart), 503, "queue_unavailable")
	r := e.runs.runs["r1"]
	if r.Status != annotation.StatusFailed || r.Error != "Antrean anotasi tidak tersedia. Coba lagi." {
		t.Fatalf("run after queue failure = %+v", r)
	}
}

func TestAnnotations_ListNeedsDataset(t *testing.T) {
	assertError(t, newAnnEnv().do("GET", "/api/annotations", ""), 400, "invalid_request")
}

func TestAnnotations_ListSyncRunning(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "running", Progress: 42, Message: "970/2302"}
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if len(got) != 1 || got[0].Progress != 42 || got[0].Message != "970/2302" || got[0].Status != "running" {
		t.Fatalf("runs = %+v", got)
	}
}

func TestAnnotations_ListSyncDone(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done", Progress: 100}
	e.files.objects["datasets/annotations/r1.jsonl"] = []byte(
		`{"row_no":1,"teks":"a","daerah":"","sumber":"","tanggal":"","label":"POSITIVE","score":0.9}` + "\n")
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if len(got) != 1 || got[0].Status != "done" || got[0].Total != 1 {
		t.Fatalf("runs = %+v", got)
	}
	if rows := e.runs.completed["r1"]; len(rows) != 1 || rows[0].Label != "POSITIVE" {
		t.Fatalf("completed = %+v", rows)
	}
	if len(e.files.deleted) != 1 || e.files.deleted[0] != "datasets/annotations/r1.jsonl" {
		t.Fatalf("deleted = %v", e.files.deleted)
	}
}

func TestAnnotations_ListSyncDoneMissingFile(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done"}
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "failed" || got[0].Error != "Hasil anotasi tidak ditemukan. Coba lagi." {
		t.Fatalf("runs = %+v", got)
	}
}

func TestAnnotations_ListSyncLabelMismatch(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done"}
	e.files.objects["datasets/annotations/r1.jsonl"] = []byte(`{"row_no":1,"teks":"a","label":"LABEL_9","score":1}`)
	e.runs.completeEr = annotation.ErrLabelMismatch
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "failed" || got[0].Error != "Label model tidak cocok dengan pemetaan." {
		t.Fatalf("runs = %+v", got)
	}
}

func TestAnnotations_ListSyncTransientCompleteError(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done", Progress: 100}
	e.files.objects["datasets/annotations/r1.jsonl"] = []byte(`{"row_no":1,"teks":"a","label":"POSITIVE","score":1}`)
	e.runs.completeEr = errors.New("db down")
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "running" || len(e.files.deleted) != 0 {
		t.Fatalf("runs = %+v, deleted = %v", got, e.files.deleted)
	}
	if got[0].Progress != 100 || got[0].Message != "mengimpor hasil" {
		t.Fatalf("progress while importing = %d %q", got[0].Progress, got[0].Message)
	}
	if e.jobs.gets != 1 {
		t.Fatalf("job status dibaca %d kali per permintaan, want 1", e.jobs.gets)
	}
}

// Galat data (mis. pelanggaran PK/teks tak valid) tidak sembuh dengan mencoba lagi: hasil langsung gagal.
func TestAnnotations_ListSyncBadDataFails(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done", Progress: 100}
	e.files.objects["datasets/annotations/r1.jsonl"] = []byte(`{"row_no":1,"teks":"a","label":"POSITIVE","score":1}`)
	e.runs.completeEr = fmt.Errorf("complete run: %w", annotation.ErrBadData)
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "failed" || got[0].Error != "Hasil anotasi rusak. Coba lagi." {
		t.Fatalf("runs = %+v", got)
	}
}

// Hasil running di dataset lain ikut diselesaikan saat riwayat dataset mana pun dibaca.
func TestAnnotations_ListSyncsRunOfOtherDataset(t *testing.T) {
	other := running("r9", "j9")
	other.DatasetID = "d0"
	e := newAnnEnv(other)
	e.jobs.statuses["j9"] = queue.Status{Status: "failed", Message: "Model tidak bisa dimuat."}
	decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if r := e.runs.runs["r9"]; r.Status != annotation.StatusFailed {
		t.Fatalf("other run = %+v", r)
	}
}

// Hasil lain yang sebenarnya sudah selesai di worker tidak boleh membuat "sibuk" selamanya.
func TestAnnotations_StartAfterOtherRunFinished(t *testing.T) {
	other := running("r9", "j9")
	other.DatasetID = "d0"
	e := newAnnEnv(other)
	e.jobs.statuses["j9"] = queue.Status{Status: "failed", Message: "x"}
	if rec := e.do("POST", "/api/annotations", goodStart); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	e = newAnnEnv(other)
	e.jobs.statuses["j9"] = queue.Status{Status: "running", Progress: 10}
	assertError(t, e.do("POST", "/api/annotations", goodStart), 409, "busy")
}

// Klien terputus setelah hasil dibuat: job tetap diantrekan (context tidak ikut batal).
func TestAnnotations_StartSurvivesClientDisconnect(t *testing.T) {
	e := newAnnEnv()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.runs.onCreate = cancel
	req := httptest.NewRequest("POST", "/api/annotations", strings.NewReader(goodStart)).WithContext(ctx)
	for _, c := range e.cookies {
		req.AddCookie(c)
	}
	e.router.ServeHTTP(httptest.NewRecorder(), req)
	if r := e.runs.runs["r1"]; r == nil || r.JobID != "job-1" || r.Status != annotation.StatusRunning {
		t.Fatalf("run = %+v", r)
	}
}

// Hasil tanpa job (server mati di antara Create dan SetJob) diselesaikan sebagai gagal setelah 1 menit.
func TestAnnotations_ListFailsRunWithoutJob(t *testing.T) {
	fresh := running("r1", "")
	e := newAnnEnv(fresh)
	if got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", "")); got[0].Status != "running" {
		t.Fatalf("fresh run = %+v", got[0])
	}
	stale := running("r1", "")
	stale.CreatedAt = testNow.Add(-2 * time.Minute)
	e = newAnnEnv(stale)
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "failed" || got[0].Error != "Antrean anotasi tidak tersedia. Coba lagi." {
		t.Fatalf("stale run = %+v", got[0])
	}
}

func TestAnnotations_ListSyncFailedAndLost(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "failed", Message: "Model tidak bisa dimuat."}
	got := decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "failed" || got[0].Error != "Anotasi gagal: Model tidak bisa dimuat." {
		t.Fatalf("failed runs = %+v", got)
	}
	e = newAnnEnv(running("r1", "gone"))
	got = decodeRuns(t, e.do("GET", "/api/annotations?dataset_id=d1", ""))
	if got[0].Status != "failed" || got[0].Error != "Status anotasi hilang. Coba lagi." {
		t.Fatalf("lost runs = %+v", got)
	}
}

// Hasil anotasi hanya dipakai Training: tidak ada lagi "anotasi aktif".
func TestAnnotations_ActivateRemoved(t *testing.T) {
	done := running("r1", "j1")
	done.Status = annotation.StatusDone
	e := newAnnEnv(done)
	assertError(t, e.do("POST", "/api/annotations/r1/activate", ""), 404, "not_found")
}

func TestAnnotations_Texts(t *testing.T) {
	done := running("r1", "j1")
	done.Status = annotation.StatusDone
	e := newAnnEnv(done, running("r2", "j2"))
	pos := "pos"
	day := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	e.runs.texts = annotation.TextPage{Total: 1, Counts: annotation.TextCounts{All: 2, Pos: 1, Ignored: 1},
		Items: []annotation.Text{{RowNo: 1, Teks: "a", Daerah: "Kota Surabaya", Tanggal: &day, RawLabel: "POSITIVE", Score: 0.5, Kind: &pos}}}
	rec := e.do("GET", "/api/annotations/r1/texts?kind=pos&q=50%25+DP&offset=10&limit=1000", "")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	want := `{"total":1,"counts":{"all":2,"pos":1,"neu":0,"neg":0,"ignored":1},"items":[{"row_no":1,"teks":"a","daerah":"Kota Surabaya","sumber":"","tanggal":"2025-01-02","raw_label":"POSITIVE","score":0.5,"kind":"pos"}]}`
	if strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if f := e.runs.filters[0]; f != (annotation.TextFilter{Kind: "pos", Query: "50% DP", Offset: 10, Limit: 500}) {
		t.Fatalf("filter = %+v", f)
	}
	assertError(t, e.do("GET", "/api/annotations/r1/texts?kind=x", ""), 400, "invalid_request")
	assertError(t, e.do("GET", "/api/annotations/r1/texts?offset=-1", ""), 400, "invalid_request")
	assertError(t, e.do("GET", "/api/annotations/r2/texts", ""), 409, "not_done")
	assertError(t, e.do("GET", "/api/annotations/zz/texts", ""), 404, "not_found")
}

func TestDatasets_DeleteBlockedWhileAnnotating(t *testing.T) {
	e := newAnnEnv()
	e.runs.runningDS["d1"] = true
	assertError(t, e.do("DELETE", "/api/datasets/d1", ""), 409, "annotation_running")
	if _, ok := e.datasets.rows["d1"]; !ok {
		t.Fatal("dataset terhapus")
	}
}

// Pengaman hapus tidak percaya status running yang basi: job yang sudah gagal diselesaikan dulu.
func TestDeleteGuardsSyncFinishedRun(t *testing.T) {
	e := newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "failed", Message: "x"}
	if rec := e.do("DELETE", "/api/hf-models/m1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("model delete status %d: %s", rec.Code, rec.Body.String())
	}
	e = newAnnEnv(running("r1", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "failed", Message: "x"}
	if rec := e.do("DELETE", "/api/datasets/d1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("dataset delete status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHfModels_DeleteBlockedWhileAnnotating(t *testing.T) {
	e := newAnnEnv()
	e.runs.runningMdl["m1"] = true
	assertError(t, e.do("DELETE", "/api/hf-models/m1", ""), 409, "annotation_running")
	if _, ok := e.models.rows["m1"]; !ok {
		t.Fatal("model terhapus")
	}
}

func TestHfModels_ListIncludesLabelMap(t *testing.T) {
	m := readyModel()
	m.LabelMap = map[string]string{"POSITIVE": "pos"}
	e := newHFEnv(m, downloading("b", ""))
	rec := e.do("GET", "/api/hf-models", "")
	var out []struct {
		ID       string            `json:"id"`
		LabelMap map[string]string `json:"label_map"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out) != 2 {
		t.Fatalf("body = %s", rec.Body.String())
	}
	for _, o := range out {
		if o.LabelMap == nil || (o.ID == "m1" && o.LabelMap["POSITIVE"] != "pos") {
			t.Fatalf("label_map = %+v (%s)", o, rec.Body.String())
		}
	}
}
