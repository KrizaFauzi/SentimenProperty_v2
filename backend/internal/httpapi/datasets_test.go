package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/dataset"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
)

// --- palsu ---

type fakeDatasets struct {
	deleteErr error
	rows      map[string]dataset.Dataset
	order     []string
	created   []dataset.NewDataset
	createErr error
}

// newFakeDatasets: OwnerID kosong = "u1".
func newFakeDatasets(ds ...dataset.Dataset) *fakeDatasets {
	f := &fakeDatasets{rows: map[string]dataset.Dataset{}}
	for _, d := range ds {
		if d.OwnerID == "" {
			d.OwnerID = "u1"
		}
		f.rows[d.ID] = d
		f.order = append(f.order, d.ID)
	}
	return f
}

func (f *fakeDatasets) Create(ctx context.Context, n dataset.NewDataset) (dataset.Dataset, error) {
	f.created = append(f.created, n)
	if err := ctx.Err(); err != nil {
		return dataset.Dataset{}, err
	}
	if f.createErr != nil {
		return dataset.Dataset{}, f.createErr
	}
	d := dataset.Dataset{
		ID: n.ID, FileName: n.FileName, StorageKey: n.StorageKey, SizeBytes: n.SizeBytes, Rows: n.Rows,
		Skipped: n.Skipped, HasRegion: n.HasRegion, HasSource: n.HasSource, HasDate: n.HasDate,
		OwnerID: n.UploadedBy, UploadedByName: "Ani", CreatedAt: testNow,
	}
	f.rows[d.ID] = d
	f.order = append([]string{d.ID}, f.order...)
	return d, nil
}

func (f *fakeDatasets) List(_ context.Context, owner string) ([]dataset.Dataset, error) {
	out := []dataset.Dataset{}
	for _, id := range f.order {
		if d, ok := f.rows[id]; ok && d.OwnerID == owner {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *fakeDatasets) Get(_ context.Context, owner, id string) (dataset.Dataset, error) {
	d, ok := f.rows[id]
	if !ok || d.OwnerID != owner {
		return dataset.Dataset{}, dataset.ErrNotFound
	}
	return d, nil
}

func (f *fakeDatasets) Delete(_ context.Context, owner, id string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if d, ok := f.rows[id]; !ok || d.OwnerID != owner {
		return dataset.ErrNotFound
	}
	delete(f.rows, id)
	return nil
}

type putCall struct{ bucket, key, contentType, body string }

type fakeFiles struct {
	puts      []putCall
	deletes   []string // bucket/key
	putErr    error
	deleteErr error
}

func (f *fakeFiles) PutObject(_ context.Context, bucket, key string, body io.ReadSeeker, size int64, contentType string) error {
	if f.putErr != nil {
		return f.putErr
	}
	b, _ := io.ReadAll(body)
	if int64(len(b)) != size {
		return errors.New("size tidak sama dengan isi")
	}
	f.puts = append(f.puts, putCall{bucket, key, contentType, string(b)})
	return nil
}

func (f *fakeFiles) DeleteObject(_ context.Context, bucket, key string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletes = append(f.deletes, bucket+"/"+key)
	return nil
}

// --- lingkungan ---

type dsEnv struct {
	store    *fakeDatasets
	files    *fakeFiles
	cookies  []*http.Cookie
	cookiesB []*http.Cookie // akun kedua (u2)
	router   http.Handler
}

func newDSEnv(max int64, ds ...dataset.Dataset) *dsEnv {
	s := newFakeSessions()
	e := &dsEnv{store: newFakeDatasets(ds...), files: &fakeFiles{}, cookies: validSession(s, testNow.Add(time.Hour)),
		cookiesB: sessionFor(s, "tok-b", userB)}
	e.router = NewRouter(Deps{
		Sessions: s, Now: func() time.Time { return testNow },
		Datasets: e.store, DatasetFiles: e.files, DatasetsBucket: "datasets", DatasetMaxBytes: max,
	})
	return e
}

func (e *dsEnv) send(req *http.Request) *httptest.ResponseRecorder {
	for _, c := range e.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *dsEnv) do(method, path string) *httptest.ResponseRecorder {
	return e.send(httptest.NewRequest(method, path, nil))
}

// upload mengirim multipart; fileName "" = tanpa bagian file.
func (e *dsEnv) upload(fields map[string]string, fileName, content string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if fileName != "" {
		fw, _ := mw.CreateFormFile("file", fileName)
		_, _ = fw.Write([]byte(content))
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/datasets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return e.send(req)
}

func okFields() map[string]string {
	return map[string]string{
		"rows": "120", "skipped": "3", "has_region": "true", "has_source": "false", "has_date": "true",
	}
}

const csvBody = "teks,daerah\nRumahnya nyaman,Sleman\n"

type datasetBody struct {
	ID         string                 `json:"id"`
	FileName   string                 `json:"file_name"`
	SizeBytes  int64                  `json:"size_bytes"`
	Rows       int                    `json:"rows"`
	Skipped    int                    `json:"skipped"`
	HasRegion  bool                   `json:"has_region"`
	HasSource  bool                   `json:"has_source"`
	HasDate    bool                   `json:"has_date"`
	UploadedBy *struct{ Name string } `json:"uploaded_by"`
	CreatedAt  time.Time              `json:"created_at"`
}

func stored(id string) dataset.Dataset {
	return dataset.Dataset{ID: id, FileName: id + ".csv", StorageKey: dataset.StorageKey(id), Rows: 10, CreatedAt: testNow}
}

// --- test ---

func TestDatasets_RequireLogin(t *testing.T) {
	e := newDSEnv(1 << 20)
	e.cookies = nil
	for _, rec := range []*httptest.ResponseRecorder{
		e.do(http.MethodGet, "/api/datasets"),
		e.upload(okFields(), "a.csv", csvBody),
		e.do(http.MethodDelete, "/api/datasets/x"),
	} {
		assertError(t, rec, http.StatusUnauthorized, "unauthenticated")
	}
}

func TestDatasets_Upload(t *testing.T) {
	e := newDSEnv(1 << 20)
	rec := e.upload(okFields(), "ulasan.csv", csvBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got datasetBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID == "" || got.FileName != "ulasan.csv" || got.SizeBytes != int64(len(csvBody)) || got.Rows != 120 ||
		got.Skipped != 3 || !got.HasRegion || got.HasSource || !got.HasDate ||
		got.UploadedBy == nil || got.UploadedBy.Name != "Ani" {
		t.Fatalf("body = %+v", got)
	}
	want := putCall{bucket: "datasets", key: got.ID + ".csv", contentType: "text/csv", body: csvBody}
	if len(e.files.puts) != 1 || e.files.puts[0] != want {
		t.Fatalf("puts = %+v, want %+v", e.files.puts, want)
	}
	if n := e.store.created; len(n) != 1 || n[0].UploadedBy != "u1" || n[0].StorageKey != got.ID+".csv" {
		t.Fatalf("created = %+v", n)
	}
}

func TestDatasets_UploadInvalid(t *testing.T) {
	without := func(k string) map[string]string { f := okFields(); delete(f, k); return f }
	with := func(k, v string) map[string]string { f := okFields(); f[k] = v; return f }
	cases := []struct {
		name   string
		fields map[string]string
		file   string
	}{
		{"tanpa file", okFields(), ""},
		{"bukan csv", okFields(), "data.txt"},
		{"rows negatif", with("rows", "-1"), "a.csv"},
		{"rows bukan angka", with("rows", "abc"), "a.csv"},
		{"boolean salah", with("has_region", "ya"), "a.csv"},
		{"skipped hilang", without("skipped"), "a.csv"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newDSEnv(1 << 20)
			assertError(t, e.upload(c.fields, c.file, csvBody), http.StatusBadRequest, "invalid_upload")
			if len(e.files.puts) != 0 || len(e.store.created) != 0 {
				t.Fatalf("tidak boleh menyimpan: puts=%v created=%v", e.files.puts, e.store.created)
			}
		})
	}
}

func TestDatasets_UploadCSVNameCaseInsensitive(t *testing.T) {
	e := newDSEnv(1 << 20)
	if rec := e.upload(okFields(), "ULASAN.CSV", csvBody); rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestDatasets_UploadTooLarge(t *testing.T) {
	e := newDSEnv(10)
	rec := e.upload(okFields(), "a.csv", strings.Repeat("x", 11))
	assertError(t, rec, http.StatusRequestEntityTooLarge, "too_large")
	if !strings.Contains(rec.Body.String(), "File lebih dari") {
		t.Fatalf("pesan = %s", rec.Body)
	}
	if len(e.files.puts) != 0 {
		t.Fatalf("puts = %v", e.files.puts)
	}
}

func TestDatasets_UploadBodyOverLimit(t *testing.T) {
	// Body jauh melebihi batas + ruang multipart: ditolak oleh MaxBytesReader, tetap 413.
	e := newDSEnv(10)
	rec := e.upload(okFields(), "a.csv", strings.Repeat("x", 2<<20))
	assertError(t, rec, http.StatusRequestEntityTooLarge, "too_large")
}

func TestDatasets_UploadStorageFails(t *testing.T) {
	e := newDSEnv(1 << 20)
	e.files.putErr = errors.New("seaweed mati")
	assertError(t, e.upload(okFields(), "a.csv", csvBody), http.StatusServiceUnavailable, "storage_unavailable")
	if len(e.store.created) != 0 {
		t.Fatalf("store tidak boleh dipanggil: %v", e.store.created)
	}
}

func TestDatasets_UploadDBFailsRemovesObject(t *testing.T) {
	e := newDSEnv(1 << 20)
	e.store.createErr = errors.New("db mati")
	assertError(t, e.upload(okFields(), "a.csv", csvBody), http.StatusInternalServerError, "db_unavailable")
	if len(e.files.puts) != 1 || len(e.files.deletes) != 1 || e.files.deletes[0] != "datasets/"+e.files.puts[0].key {
		t.Fatalf("puts=%v deletes=%v", e.files.puts, e.files.deletes)
	}
}

func TestDatasets_UploadClientGoneStillSaves(t *testing.T) {
	// Browser terputus setelah file tertulis: metadata tetap disimpan, file tidak dihapus.
	e := newDSEnv(1 << 20)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range okFields() {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", "a.csv")
	_, _ = fw.Write([]byte(csvBody))
	_ = mw.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/api/datasets", &buf).WithContext(ctx)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	e.send(req)
	if len(e.store.rows) != 1 || len(e.files.deletes) != 0 {
		t.Fatalf("rows=%d deletes=%v", len(e.store.rows), e.files.deletes)
	}
}

func TestDatasets_List(t *testing.T) {
	e := newDSEnv(1<<20, stored("baru"), stored("lama"))
	rec := e.do(http.MethodGet, "/api/datasets")
	var got []datasetBody
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if len(got) != 2 || got[0].ID != "baru" || got[1].ID != "lama" || got[0].UploadedBy != nil {
		t.Fatalf("list = %+v", got)
	}
}

func TestDatasets_ListEmpty(t *testing.T) {
	rec := newDSEnv(1<<20).do(http.MethodGet, "/api/datasets")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status %d: %q", rec.Code, rec.Body)
	}
}

func TestDatasets_Delete(t *testing.T) {
	e := newDSEnv(1<<20, stored("d1"))
	if rec := e.do(http.MethodDelete, "/api/datasets/d1"); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if len(e.files.deletes) != 1 || e.files.deletes[0] != "datasets/d1.csv" {
		t.Fatalf("deletes = %v", e.files.deletes)
	}
	if _, ok := e.store.rows["d1"]; ok {
		t.Fatal("baris masih ada")
	}
	assertError(t, e.do(http.MethodDelete, "/api/datasets/d1"), http.StatusNotFound, "not_found")
}

func TestDatasets_DeleteStorageFailsStillDeletesRow(t *testing.T) {
	e := newDSEnv(1<<20, stored("d1"))
	e.files.deleteErr = errors.New("seaweed mati")
	if rec := e.do(http.MethodDelete, "/api/datasets/d1"); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if _, ok := e.store.rows["d1"]; ok {
		t.Fatal("baris masih ada")
	}
}

// Baris gagal dihapus: file dataset dan model tidak boleh disentuh.
func TestDatasets_DeleteDBFailsKeepsFiles(t *testing.T) {
	tr := newFakeTrainings()
	tr.artifacts["d1"] = []string{"t1"}
	e, tf := newDSTrainEnv(tr)
	e.store.deleteErr = errors.New("db mati")
	assertError(t, e.do(http.MethodDelete, "/api/datasets/d1"), http.StatusInternalServerError, "db_unavailable")
	if len(e.files.deletes) != 0 || len(tf.prefixes) != 0 {
		t.Fatalf("deletes = %v, prefixes = %v", e.files.deletes, tf.prefixes)
	}
}

func newDSTrainEnv(tr *fakeTrainings) (*dsEnv, *fakeTrainFiles) {
	s := newFakeSessions()
	tf := &fakeTrainFiles{objects: map[string][]byte{}, puts: map[string]string{}}
	e := &dsEnv{store: newFakeDatasets(stored("d1")), files: &fakeFiles{}, cookies: validSession(s, testNow.Add(time.Hour))}
	e.router = NewRouter(Deps{
		Sessions: s, Now: func() time.Time { return testNow }, ModelsBucket: "models",
		Datasets: e.store, DatasetFiles: e.files, DatasetsBucket: "datasets", DatasetMaxBytes: 1 << 20,
		Jobs:      &recJobs{statuses: map[string]queue.Status{"job-1": {Status: "running"}}},
		Trainings: tr, TrainingFiles: tf,
	})
	return e, tf
}

func TestDeleteDataset_TrainingRunning(t *testing.T) {
	e, _ := newDSTrainEnv(newFakeTrainings(runningTraining("t1", "job-1")))
	assertError(t, e.do(http.MethodDelete, "/api/datasets/d1"), http.StatusConflict, "training_running")
	if _, ok := e.store.rows["d1"]; !ok || len(e.files.deletes) != 0 {
		t.Fatal("dataset tidak boleh terhapus")
	}
}

func TestDeleteDataset_RemovesTrainedArtifacts(t *testing.T) {
	tr := newFakeTrainings()
	tr.artifacts["d1"] = []string{"t1", "t2"}
	e, tf := newDSTrainEnv(tr)
	if rec := e.do(http.MethodDelete, "/api/datasets/d1"); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if !reflect.DeepEqual(tf.prefixes, []string{"models/trained/t1/", "models/trained/t2/"}) {
		t.Fatalf("prefixes = %v", tf.prefixes)
	}
	// File model gagal dihapus: hanya file yatim, dataset tetap terhapus dan file lain tetap dicoba.
	tr = newFakeTrainings()
	tr.artifacts["d1"] = []string{"t1", "t2"}
	e, tf = newDSTrainEnv(tr)
	tf.prefixErr = errors.New("s3 mati")
	if rec := e.do(http.MethodDelete, "/api/datasets/d1"); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if _, ok := e.store.rows["d1"]; ok || len(tf.prefixes) != 2 || len(e.files.deletes) != 1 {
		t.Fatalf("prefixes = %v, deletes = %v", tf.prefixes, e.files.deletes)
	}
}

func TestDatasetsOtherAccount(t *testing.T) {
	e := newDSEnv(1<<20, stored("d1"))
	e.cookies = e.cookiesB
	rec := e.do(http.MethodGet, "/api/datasets")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("list u2 = %d %s", rec.Code, rec.Body.String())
	}
	assertError(t, e.do(http.MethodDelete, "/api/datasets/d1"), http.StatusNotFound, "not_found")
	if len(e.files.deletes) != 0 {
		t.Fatalf("deletes = %v", e.files.deletes)
	}
	if _, ok := e.store.rows["d1"]; !ok {
		t.Fatal("dataset u1 terhapus oleh u2")
	}
}
