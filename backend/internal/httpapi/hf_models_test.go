package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotator"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/hf"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
)

// --- palsu ---

// fakeModels meniru annotator.Store: daftar per akun (rows) dan file bersama (files, per FileID). Field file di
// rows disalin dari files setiap kali dibaca (view).
type fakeModels struct {
	rows  map[string]*annotator.Model
	files map[string]*annotator.Model
	order []string
	next  int
}

var fakeNames = map[string]string{"u1": "Ani", "u2": "Budi"}

// newFakeModels: OwnerID kosong = "u1", FileID kosong = "f-<id>"; model dengan FileID sama berbagi file
// (field file diambil dari model pertama).
func newFakeModels(ms ...annotator.Model) *fakeModels {
	f := &fakeModels{rows: map[string]*annotator.Model{}, files: map[string]*annotator.Model{}}
	for _, m := range ms {
		m := m
		if m.OwnerID == "" {
			m.OwnerID = "u1"
		}
		if m.FileID == "" {
			m.FileID = "f-" + m.ID
		}
		if _, ok := f.files[m.FileID]; !ok {
			file := m
			f.files[m.FileID] = &file
		}
		f.rows[m.ID] = &m
		f.order = append(f.order, m.ID)
	}
	return f
}

func (f *fakeModels) view(id string) annotator.Model {
	m := *f.rows[id]
	file := f.files[m.FileID]
	m.Repo, m.Revision, m.PipelineTag, m.ModelType = file.Repo, file.Revision, file.PipelineTag, file.ModelType
	m.License, m.WeightsFormat, m.Labels, m.SizeBytes = file.License, file.WeightsFormat, file.Labels, file.SizeBytes
	m.FileCount, m.StorageKey, m.Status, m.Error = file.FileCount, file.StorageKey, file.Status, file.Error
	m.JobID, m.DownloadedAt = file.JobID, file.DownloadedAt
	return m
}

func (f *fakeModels) hasRepo(owner, repo string) bool {
	for _, m := range f.rows {
		if m.OwnerID == owner && strings.EqualFold(f.files[m.FileID].Repo, repo) {
			return true
		}
	}
	return false
}

// usable: file siap pakai, atau bila tidak ada, yang sedang diunduh.
func (f *fakeModels) usable(repo string) string {
	found := ""
	for id, file := range f.files {
		if !strings.EqualFold(file.Repo, repo) {
			continue
		}
		if file.Status == annotator.StatusReady {
			return id
		}
		if file.Status == annotator.StatusDownloading {
			found = id
		}
	}
	return found
}

func (f *fakeModels) addRow(owner, fileID string) annotator.Model {
	f.next++
	m := annotator.Model{ID: fmt.Sprintf("new%d", f.next), OwnerID: owner, FileID: fileID,
		AddedByName: fakeNames[owner], CreatedAt: testNow}
	f.rows[m.ID] = &m
	f.order = append([]string{m.ID}, f.order...)
	return f.view(m.ID)
}

func (f *fakeModels) AddExisting(_ context.Context, owner, repo string) (annotator.Model, bool, error) {
	if f.hasRepo(owner, repo) {
		return annotator.Model{}, false, annotator.ErrDuplicate
	}
	if id := f.usable(repo); id != "" {
		return f.addRow(owner, id), true, nil
	}
	return annotator.Model{}, false, nil
}

func (f *fakeModels) AddNew(ctx context.Context, owner string, n annotator.NewModel) (annotator.Model, bool, error) {
	if m, ok, err := f.AddExisting(ctx, owner, n.Repo); err != nil || ok {
		return m, false, err
	}
	for id, file := range f.files {
		if strings.EqualFold(file.Repo, n.Repo) && file.Revision == n.Revision {
			file.Status, file.Error, file.JobID = annotator.StatusDownloading, "", ""
			return f.addRow(owner, id), true, nil
		}
	}
	f.next++
	id := fmt.Sprintf("f%d", f.next)
	f.files[id] = &annotator.Model{
		FileID: id, Repo: n.Repo, Revision: n.Revision, PipelineTag: n.PipelineTag, ModelType: n.ModelType,
		License: n.License, WeightsFormat: n.WeightsFormat, Labels: []annotator.Label{{ID: 0, Name: "positive"}},
		SizeBytes: n.SizeBytes, StorageKey: annotator.StorageKey(n.Repo, n.Revision), Status: annotator.StatusDownloading,
	}
	return f.addRow(owner, id), true, nil
}

func (f *fakeModels) List(_ context.Context, owner string) ([]annotator.Model, error) {
	out := []annotator.Model{}
	for _, id := range f.order {
		if m, ok := f.rows[id]; ok && m.OwnerID == owner {
			out = append(out, f.view(id))
		}
	}
	return out, nil
}

func (f *fakeModels) Get(_ context.Context, owner, id string) (annotator.Model, error) {
	m, ok := f.rows[id]
	if !ok || m.OwnerID != owner {
		return annotator.Model{}, annotator.ErrNotFound
	}
	return f.view(id), nil
}

func (f *fakeModels) Remove(ctx context.Context, owner, id string, deleteFiles func(context.Context, string) error) error {
	m, err := f.Get(ctx, owner, id)
	if err != nil {
		return err
	}
	if m.Status == annotator.StatusDownloading {
		return annotator.ErrDownloading
	}
	others := 0
	for _, o := range f.rows {
		if o.FileID == m.FileID && o.ID != id {
			others++
		}
	}
	if others == 0 {
		if err := deleteFiles(ctx, m.StorageKey); err != nil {
			return err
		}
		delete(f.files, m.FileID)
	}
	delete(f.rows, id)
	return nil
}

func (f *fakeModels) ClaimRetry(_ context.Context, fileID string) (bool, error) {
	file, ok := f.files[fileID]
	if !ok || file.Status != annotator.StatusFailed {
		return false, nil
	}
	file.Status, file.Error, file.JobID = annotator.StatusDownloading, "", ""
	return true, nil
}

func (f *fakeModels) SetFileJob(_ context.Context, fileID, jobID string) error {
	file := f.files[fileID]
	file.Status, file.Error, file.JobID = annotator.StatusDownloading, "", jobID
	return nil
}

func (f *fakeModels) MarkFileReady(_ context.Context, fileID string, size int64, files int, at time.Time) error {
	file := f.files[fileID]
	file.Status, file.Error, file.SizeBytes, file.FileCount, file.DownloadedAt = annotator.StatusReady, "", size, files, &at
	return nil
}

func (f *fakeModels) MarkFileFailed(_ context.Context, fileID, msg string) error {
	file := f.files[fileID]
	file.Status, file.Error = annotator.StatusFailed, msg
	return nil
}

func (f *fakeModels) SetLabelMap(_ context.Context, id string, m map[string]string) error {
	if _, ok := f.rows[id]; !ok {
		return annotator.ErrNotFound
	}
	f.rows[id].LabelMap = m
	return nil
}

type fakeHF struct {
	info  hf.Info
	err   error
	calls []string
}

func (f *fakeHF) Inspect(_ context.Context, repo, revision string) (hf.Info, error) {
	f.calls = append(f.calls, repo+"@"+revision)
	return f.info, f.err
}

type fakeObjects struct {
	objects   map[string][]byte
	deleted   []string
	deleteErr error
}

func (f *fakeObjects) ReadObject(_ context.Context, bucket, key string) ([]byte, error) {
	b, ok := f.objects[bucket+"/"+key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return b, nil
}

func (f *fakeObjects) DeletePrefix(_ context.Context, bucket, prefix string) error {
	f.deleted = append(f.deleted, bucket+"/"+prefix)
	return f.deleteErr
}

type enqueued struct {
	jobType string
	payload map[string]any
}

type recJobs struct {
	statuses  map[string]queue.Status
	enqueued  []enqueued
	err       error
	gets      int
	cancelled []string
}

func (f *recJobs) Enqueue(ctx context.Context, jobType string, payload any) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	b, _ := json.Marshal(payload)
	var p map[string]any
	_ = json.Unmarshal(b, &p)
	f.enqueued = append(f.enqueued, enqueued{jobType, p})
	return fmt.Sprintf("job-%d", len(f.enqueued)), nil
}

func (f *recJobs) Get(_ context.Context, id string) (queue.Status, bool, error) {
	f.gets++
	st, ok := f.statuses[id]
	return st, ok, nil
}

func (f *recJobs) Cancel(_ context.Context, id string) error {
	if f.err != nil {
		return f.err
	}
	f.cancelled = append(f.cancelled, id)
	return nil
}

// --- perangkat test ---

var okInfo = hf.Info{
	Repo: "w11wo/x", Revision: "abc", PipelineTag: "text-classification", ModelType: "roberta", License: "mit",
	WeightsFormat: "safetensors", Labels: map[string]string{"0": "positive", "1": "negative"},
	Files: []hf.File{{Name: "config.json", Size: 10}, {Name: "model.safetensors", Size: 90}}, SizeBytes: 100,
}

type hfEnv struct {
	models   *fakeModels
	hub      *fakeHF
	objects  *fakeObjects
	jobs     *recJobs
	cookies  []*http.Cookie
	cookiesB []*http.Cookie // akun kedua (u2)
	router   http.Handler
}

func newHFEnv(ms ...annotator.Model) *hfEnv {
	s := newFakeSessions()
	e := &hfEnv{
		models:   newFakeModels(ms...),
		hub:      &fakeHF{info: okInfo},
		objects:  &fakeObjects{objects: map[string][]byte{}},
		jobs:     &recJobs{statuses: map[string]queue.Status{}},
		cookies:  validSession(s, testNow.Add(time.Hour)),
		cookiesB: sessionFor(s, "tok-b", userB),
	}
	e.router = NewRouter(Deps{
		Sessions: s, Now: func() time.Time { return testNow },
		Models: e.models, HF: e.hub, Objects: e.objects, Jobs: e.jobs, ModelsBucket: "models",
	})
	return e
}

func (e *hfEnv) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range e.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != status || body.Error.Code != code {
		t.Fatalf("got %d %q (%s), want %d %q", rec.Code, body.Error.Code, rec.Body.String(), status, code)
	}
}

type modelBody struct {
	ID            string                 `json:"id"`
	Repo          string                 `json:"repo"`
	Status        string                 `json:"status"`
	Progress      int                    `json:"progress"`
	Message       string                 `json:"message"`
	SizeBytes     int64                  `json:"size_bytes"`
	FileCount     int                    `json:"file_count"`
	Labels        []annotator.Label      `json:"labels"`
	Error         string                 `json:"error"`
	AddedBy       *struct{ Name string } `json:"added_by"`
	DownloadedAt  *time.Time             `json:"downloaded_at"`
	WeightsFormat string                 `json:"weights_format"`
}

func decodeList(t *testing.T, rec *httptest.ResponseRecorder) []modelBody {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out []modelBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func downloading(id, jobID string) annotator.Model {
	return annotator.Model{
		ID: id, Repo: "w11wo/" + id, Revision: "abc", Status: annotator.StatusDownloading, JobID: jobID,
		StorageKey: "annotators/w11wo/" + id + "/abc/", SizeBytes: 100, CreatedAt: testNow,
	}
}

// --- test ---

func TestHfModels_RequireLogin(t *testing.T) {
	e := newHFEnv()
	e.cookies = nil
	for _, r := range [][2]string{{"GET", "/api/hf-models"}, {"POST", "/api/hf-models"}, {"POST", "/api/hf-models/m1/retry"}, {"DELETE", "/api/hf-models/m1"}} {
		assertError(t, e.do(r[0], r[1], `{}`), http.StatusUnauthorized, "unauthenticated")
	}
}

func TestHfModels_AddOK(t *testing.T) {
	e := newHFEnv()
	rec := e.do("POST", "/api/hf-models", `{"link":"https://huggingface.co/w11wo/x"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var m modelBody
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if m.Status != "downloading" || m.Progress != 0 || m.Repo != "w11wo/x" || m.AddedBy == nil || m.AddedBy.Name != "Ani" {
		t.Fatalf("body = %+v", m)
	}
	if len(e.jobs.enqueued) != 1 || e.jobs.enqueued[0].jobType != "download_hf_model" {
		t.Fatalf("enqueued = %+v", e.jobs.enqueued)
	}
	p := e.jobs.enqueued[0].payload
	fileID := e.models.rows[m.ID].FileID
	if p["model_id"] != fileID || p["repo"] != "w11wo/x" || p["revision"] != "abc" || p["bucket"] != "models" ||
		p["prefix"] != "annotators/w11wo/x/abc/" || p["weights_format"] != "safetensors" {
		t.Fatalf("payload = %+v", p)
	}
	if files, _ := p["files"].([]any); len(files) != 2 {
		t.Fatalf("files = %+v", p["files"])
	}
	if got := e.models.files[fileID]; got.JobID != "job-1" {
		t.Fatalf("job id = %q", got.JobID)
	}
	if e.hub.calls[0] != "w11wo/x@" {
		t.Fatalf("inspect = %v", e.hub.calls)
	}
}

func TestHfModels_AddErrors(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		setup  func(e *hfEnv)
		status int
		code   string
	}{
		{"not json", `x`, nil, 400, "invalid_link"},
		{"no link", `{}`, nil, 400, "invalid_link"},
		{"github", `{"link":"https://github.com/a/b"}`, nil, 400, "invalid_link"},
		{"exists", `{"link":"W11WO/X"}`, func(e *hfEnv) {
			_, _, _ = e.models.AddNew(context.Background(), "u1", annotator.NewModel{Repo: "w11wo/x"})
		}, 409, "duplicate"},
		{"canonical dup", `{"link":"old/x"}`, func(e *hfEnv) {
			_, _, _ = e.models.AddNew(context.Background(), "u1", annotator.NewModel{Repo: "w11wo/x"})
		}, 409, "duplicate"},
		{"not found", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = hf.ErrNotFound }, 422, "hf_not_found"},
		{"gated", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = hf.ErrGated }, 422, "hf_gated"},
		{"classifier", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = hf.ErrNotClassifier }, 422, "hf_not_classifier"},
		{"labels", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = hf.ErrNoLabels }, 422, "hf_no_labels"},
		{"weights", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = hf.ErrNoWeights }, 422, "hf_no_weights"},
		{"large", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = hf.ErrTooLarge }, 422, "hf_too_large"},
		{"unavailable", `{"link":"a/b"}`, func(e *hfEnv) { e.hub.err = fmt.Errorf("%w: x", hf.ErrUnavailable) }, 502, "hf_unavailable"},
		{"queue", `{"link":"a/b"}`, func(e *hfEnv) { e.jobs.err = errors.New("redis") }, 503, "queue_unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newHFEnv()
			if tc.setup != nil {
				tc.setup(e)
			}
			before := len(e.models.rows)
			assertError(t, e.do("POST", "/api/hf-models", tc.body), tc.status, tc.code)
			if len(e.models.rows) != before {
				t.Fatalf("rows %d → %d", before, len(e.models.rows))
			}
			if tc.name == "exists" && len(e.hub.calls) != 0 {
				t.Fatalf("Inspect dipanggil untuk repo yang sudah ada")
			}
		})
	}
}

func TestHfModels_ListRunningProgress(t *testing.T) {
	e := newHFEnv(downloading("a", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "running", Progress: 42, Message: "mengunduh"}
	list := decodeList(t, e.do("GET", "/api/hf-models", ""))
	if len(list) != 1 || list[0].Status != "downloading" || list[0].Progress != 42 || list[0].Message != "mengunduh" {
		t.Fatalf("list = %+v", list)
	}
}

func TestHfModels_ListEmptyJobIDStaysDownloading(t *testing.T) {
	e := newHFEnv(downloading("a", ""))
	list := decodeList(t, e.do("GET", "/api/hf-models", ""))
	if list[0].Status != "downloading" || list[0].Progress != 0 || e.jobs.gets != 0 {
		t.Fatalf("list = %+v, gets = %d", list, e.jobs.gets)
	}
}

func TestHfModels_ListDoneMarksReady(t *testing.T) {
	e := newHFEnv(downloading("a", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done", Progress: 100}
	e.objects.objects["models/annotators/w11wo/a/abc/manifest.json"] =
		[]byte(`{"files":[{"name":"config.json","size":10},{"name":"model.safetensors","size":90}]}`)
	list := decodeList(t, e.do("GET", "/api/hf-models", ""))
	m := list[0]
	if m.Status != "ready" || m.SizeBytes != 100 || m.FileCount != 2 || m.DownloadedAt == nil || !m.DownloadedAt.Equal(testNow) {
		t.Fatalf("model = %+v", m)
	}
}

func TestHfModels_ListDoneWithoutManifestFails(t *testing.T) {
	e := newHFEnv(downloading("a", "j1"))
	e.jobs.statuses["j1"] = queue.Status{Status: "done", Progress: 100}
	list := decodeList(t, e.do("GET", "/api/hf-models", ""))
	if list[0].Status != "failed" || list[0].Error != "File model tidak lengkap. Coba lagi." {
		t.Fatalf("model = %+v", list[0])
	}
}

func TestHfModels_ListJobFailedOrMissing(t *testing.T) {
	e := newHFEnv(downloading("a", "j1"), downloading("b", "j-hilang"))
	e.jobs.statuses["j1"] = queue.Status{Status: "failed", Message: "boom"}
	list := decodeList(t, e.do("GET", "/api/hf-models", ""))
	got := map[string]modelBody{}
	for _, m := range list {
		got[m.ID] = m
	}
	if got["a"].Status != "failed" || got["a"].Error != "Unduhan gagal: boom" {
		t.Fatalf("a = %+v", got["a"])
	}
	if got["b"].Status != "failed" || got["b"].Error != "Status unduhan hilang. Coba lagi." {
		t.Fatalf("b = %+v", got["b"])
	}
}

func TestHfModels_Retry(t *testing.T) {
	failed := downloading("a", "j1")
	failed.Status, failed.Error = annotator.StatusFailed, "x"
	ready := downloading("b", "j0")
	ready.Status = annotator.StatusReady
	e := newHFEnv(failed, ready)

	rec := e.do("POST", "/api/hf-models/a/retry", "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if e.hub.calls[0] != "w11wo/a@abc" || len(e.jobs.enqueued) != 1 {
		t.Fatalf("calls = %v, enqueued = %+v", e.hub.calls, e.jobs.enqueued)
	}
	if got, _ := e.models.Get(context.Background(), "u1", "a"); got.Status != "downloading" || got.JobID != "job-1" || got.Error != "" {
		t.Fatalf("a = %+v", got)
	}
	assertError(t, e.do("POST", "/api/hf-models/b/retry", ""), http.StatusConflict, "not_failed")
	assertError(t, e.do("POST", "/api/hf-models/zzz/retry", ""), http.StatusNotFound, "not_found")
}

func TestHfModels_Delete(t *testing.T) {
	ready := downloading("a", "j0")
	ready.Status = annotator.StatusReady
	busy := downloading("b", "j1")
	e := newHFEnv(ready, busy)
	e.jobs.statuses["j1"] = queue.Status{Status: "running", Progress: 10}

	if rec := e.do("DELETE", "/api/hf-models/a", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(e.objects.deleted) != 1 || e.objects.deleted[0] != "models/annotators/w11wo/a/abc/" {
		t.Fatalf("deleted = %v", e.objects.deleted)
	}
	if _, ok := e.models.rows["a"]; ok {
		t.Fatal("baris a masih ada")
	}
	assertError(t, e.do("DELETE", "/api/hf-models/b", ""), http.StatusConflict, "downloading")
	assertError(t, e.do("DELETE", "/api/hf-models/zzz", ""), http.StatusNotFound, "not_found")

	failed := downloading("c", "j2")
	failed.Status = annotator.StatusFailed
	e = newHFEnv(failed)
	e.objects.deleteErr = errors.New("s3 down")
	assertError(t, e.do("DELETE", "/api/hf-models/c", ""), http.StatusInternalServerError, "storage_unavailable")
	if _, ok := e.models.rows["c"]; !ok {
		t.Fatal("baris c terhapus padahal file gagal dihapus")
	}
}

// --- pemisahan per akun, file bersama ---

// doB mengirim permintaan sebagai akun kedua (u2).
func (e *hfEnv) doB(method, path, body string) *httptest.ResponseRecorder {
	own := e.cookies
	e.cookies = e.cookiesB
	defer func() { e.cookies = own }()
	return e.do(method, path, body)
}

// ownedBy menyalin model untuk akun lain dengan file yang sama.
func ownedBy(m annotator.Model, id, owner string) annotator.Model {
	m.ID, m.OwnerID, m.FileID = id, owner, "f-shared"
	return m
}

func TestAddHFModelReusesReadyFile(t *testing.T) {
	ready := downloading("x", "j0")
	ready.Status = annotator.StatusReady
	e := newHFEnv(ownedBy(ready, "b1", "u2"))
	rec := e.do("POST", "/api/hf-models", `{"link":"https://huggingface.co/W11WO/X"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var m modelBody
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if m.Status != "ready" || m.Repo != "w11wo/x" || m.AddedBy == nil || m.AddedBy.Name != "Ani" {
		t.Fatalf("body = %+v", m)
	}
	if len(e.hub.calls) != 0 || len(e.jobs.enqueued) != 0 {
		t.Fatalf("inspect = %v, enqueued = %+v", e.hub.calls, e.jobs.enqueued)
	}
	if list := decodeList(t, e.do("GET", "/api/hf-models", "")); len(list) != 1 || list[0].ID != m.ID {
		t.Fatalf("list u1 = %+v", list)
	}
}

func TestAddHFModelJoinsDownload(t *testing.T) {
	e := newHFEnv(ownedBy(downloading("x", "j9"), "b1", "u2"))
	e.jobs.statuses["j9"] = queue.Status{Status: "running", Progress: 30}
	rec := e.do("POST", "/api/hf-models", `{"link":"w11wo/x"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var m modelBody
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if m.Status != "downloading" || len(e.hub.calls) != 0 || len(e.jobs.enqueued) != 0 {
		t.Fatalf("body = %+v, inspect = %v, enqueued = %+v", m, e.hub.calls, e.jobs.enqueued)
	}
	if list := decodeList(t, e.do("GET", "/api/hf-models", "")); len(list) != 1 || list[0].Progress != 30 {
		t.Fatalf("list u1 = %+v", list)
	}
}

func TestAddHFModelQueueDownRemovesUnsharedFile(t *testing.T) {
	e := newHFEnv()
	e.jobs.err = errors.New("redis")
	assertError(t, e.do("POST", "/api/hf-models", `{"link":"w11wo/x"}`), http.StatusServiceUnavailable, "queue_unavailable")
	if len(e.models.rows) != 0 || len(e.models.files) != 0 {
		t.Fatalf("rows = %d, files = %d", len(e.models.rows), len(e.models.files))
	}
}

func TestAddHFModelQueueDownKeepsSharedFile(t *testing.T) {
	failed := downloading("x", "j0")
	failed.Status, failed.Error = annotator.StatusFailed, "x"
	e := newHFEnv(ownedBy(failed, "b1", "u2"))
	e.jobs.err = errors.New("redis")
	assertError(t, e.do("POST", "/api/hf-models", `{"link":"w11wo/x"}`), http.StatusServiceUnavailable, "queue_unavailable")
	if len(e.models.rows) != 1 {
		t.Fatalf("rows = %+v", e.models.rows)
	}
	if f := e.models.files["f-shared"]; f == nil || f.Status != annotator.StatusFailed {
		t.Fatalf("file = %+v", f)
	}
}

func TestHFModelsOtherAccount(t *testing.T) {
	failed := downloading("a", "j0")
	failed.Status = annotator.StatusFailed
	e := newHFEnv(failed)
	if list := decodeList(t, e.doB("GET", "/api/hf-models", "")); len(list) != 0 {
		t.Fatalf("list u2 = %+v", list)
	}
	assertError(t, e.doB("DELETE", "/api/hf-models/a", ""), http.StatusNotFound, "not_found")
	assertError(t, e.doB("POST", "/api/hf-models/a/retry", ""), http.StatusNotFound, "not_found")
	if len(e.objects.deleted) != 0 || len(e.jobs.enqueued) != 0 {
		t.Fatalf("deleted = %v, enqueued = %+v", e.objects.deleted, e.jobs.enqueued)
	}
	if _, ok := e.models.rows["a"]; !ok {
		t.Fatal("model u1 terhapus oleh u2")
	}
}

func TestDeleteHFModelSharedKeepsFiles(t *testing.T) {
	ready := downloading("x", "j0")
	ready.Status = annotator.StatusReady
	e := newHFEnv(ownedBy(ready, "a1", "u1"), ownedBy(ready, "b1", "u2"))
	if rec := e.do("DELETE", "/api/hf-models/a1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if len(e.objects.deleted) != 0 {
		t.Fatalf("file dihapus selagi dipakai u2: %v", e.objects.deleted)
	}
	if list := decodeList(t, e.doB("GET", "/api/hf-models", "")); len(list) != 1 || list[0].Status != "ready" {
		t.Fatalf("list u2 = %+v", list)
	}
}

func TestRetrySharedFileSkipsIfAlreadyRetried(t *testing.T) {
	failed := downloading("x", "j0")
	failed.Status = annotator.StatusFailed
	e := newHFEnv(ownedBy(failed, "a1", "u1"), ownedBy(failed, "b1", "u2"))
	if rec := e.doB("POST", "/api/hf-models/b1/retry", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	e.jobs.statuses["job-1"] = queue.Status{Status: "running", Progress: 5}
	list := decodeList(t, e.do("GET", "/api/hf-models", ""))
	if len(list) != 1 || list[0].Status != "downloading" {
		t.Fatalf("list u1 = %+v", list)
	}
	assertError(t, e.do("POST", "/api/hf-models/a1/retry", ""), http.StatusConflict, "not_failed")
	if len(e.jobs.enqueued) != 1 {
		t.Fatalf("enqueued = %+v", e.jobs.enqueued)
	}
}
