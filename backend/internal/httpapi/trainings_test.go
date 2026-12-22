package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotation"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/dataset"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/mlclient"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/prediction"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

// --- palsu ---

type fakeTrainings struct {
	runs       map[string]*training.Run
	order      []string
	created    []training.NewRun
	createErr  error
	completed  map[string]training.Result
	completeEr error
	data       []training.DataRow
	dataErr    error
	sample     []training.DataRow
	samples    [][]int
	sources    []training.Source
	runningDS  map[string]bool
	artifacts  map[string][]string
	onCreate   func()
	setJobErr  error
	deleteErr  error
}

// newFakeTrainings: OwnerID kosong = "u1". sources dan data palsu juga milik u1.
func newFakeTrainings(rs ...training.Run) *fakeTrainings {
	f := &fakeTrainings{runs: map[string]*training.Run{}, completed: map[string]training.Result{},
		runningDS: map[string]bool{}, artifacts: map[string][]string{}}
	for _, r := range rs {
		r := r
		if r.OwnerID == "" {
			r.OwnerID = "u1"
		}
		f.runs[r.ID] = &r
		f.order = append([]string{r.ID}, f.order...)
	}
	return f
}

func (f *fakeTrainings) Create(_ context.Context, n training.NewRun) (training.Run, error) {
	if f.createErr != nil {
		return training.Run{}, f.createErr
	}
	if _, ok, _ := f.Running(context.Background()); ok {
		return training.Run{}, training.ErrBusy
	}
	if f.onCreate != nil {
		f.onCreate()
	}
	f.created = append(f.created, n)
	id := "t" + string(rune('0'+len(f.created)))
	r := training.Run{ID: id, DatasetID: n.DatasetID, OwnerID: n.CreatedBy, FileName: "dataset.csv",
		AnnotationRunID: n.AnnotationRunID, AnnotationNumber: 1, Algorithm: n.Algorithm, Library: n.Library,
		Preprocess: n.Preprocess, Status: training.StatusRunning, CreatedAt: testNow}
	f.runs[id] = &r
	f.order = append([]string{id}, f.order...)
	return r, nil
}

func (f *fakeTrainings) List(_ context.Context, owner string) ([]training.Run, error) {
	out := []training.Run{}
	for _, id := range f.order {
		if r, ok := f.runs[id]; ok && r.OwnerID == owner {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeTrainings) Get(_ context.Context, owner, id string) (training.Run, error) {
	r, ok := f.runs[id]
	if !ok || r.OwnerID != owner {
		return training.Run{}, training.ErrNotFound
	}
	return *r, nil
}

func (f *fakeTrainings) SetJob(_ context.Context, id, jobID string) error {
	if f.setJobErr != nil {
		return f.setJobErr
	}
	if f.runs[id].Status != training.StatusRunning {
		return training.ErrNotRunning
	}
	f.runs[id].JobID = jobID
	return nil
}

func (f *fakeTrainings) MarkFailed(_ context.Context, id, msg string) error {
	if r := f.runs[id]; r.Status == training.StatusRunning {
		r.Status, r.Error = training.StatusFailed, msg
	}
	return nil
}

func (f *fakeTrainings) Complete(_ context.Context, id string, res training.Result) error {
	if f.completeEr != nil {
		return f.completeEr
	}
	f.completed[id] = res
	r := f.runs[id]
	v, tr, te := 1, res.Train, res.Test
	r.Status, r.Version, r.TrainCount, r.TestCount, r.Confusion = training.StatusDone, &v, &tr, &te, res.Confusion
	fin := testNow
	r.FinishedAt = &fin
	return nil
}

func (f *fakeTrainings) Activate(ctx context.Context, owner, id string) (training.Run, error) {
	r, err := f.Get(ctx, owner, id)
	if err != nil {
		return training.Run{}, err
	}
	if r.Status != training.StatusDone {
		return training.Run{}, training.ErrNotDone
	}
	if !r.IsActive {
		f.runs[id].Activation = training.ActivationRunning
	}
	return *f.runs[id], nil
}

func (f *fakeTrainings) Delete(_ context.Context, id string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	r, ok := f.runs[id]
	if !ok {
		return training.ErrNotFound
	}
	if r.Status != training.StatusRunning {
		return training.ErrNotRunning
	}
	delete(f.runs, id)
	return nil
}

func (f *fakeTrainings) Running(context.Context) (training.Run, bool, error) {
	for _, r := range f.runs {
		if r.Status == training.StatusRunning {
			return *r, true, nil
		}
	}
	return training.Run{}, false, nil
}

func (f *fakeTrainings) RunningForDataset(_ context.Context, id string) (bool, error) {
	for _, r := range f.runs {
		if r.Status == training.StatusRunning && r.DatasetID == id {
			return true, nil
		}
	}
	return f.runningDS[id], nil
}

func (f *fakeTrainings) ArtifactsForDataset(_ context.Context, id string) ([]string, error) {
	return f.artifacts[id], nil
}

func (f *fakeTrainings) Sources(_ context.Context, owner string) ([]training.Source, error) {
	if owner != "u1" {
		return []training.Source{}, nil
	}
	return f.sources, nil
}

func (f *fakeTrainings) Data(context.Context, string) ([]training.DataRow, error) {
	return f.data, f.dataErr
}

func (f *fakeTrainings) Sample(_ context.Context, _ string, rowNos []int, _ int) ([]training.DataRow, error) {
	f.samples = append(f.samples, rowNos)
	return f.sample, nil
}

type fakeTrainFiles struct {
	objects    map[string][]byte
	puts       map[string]string
	prefixes   []string
	putErr     error
	readErr    error
	prefixErr  error
	prefixErrs map[string]error
}

func (f *fakeTrainFiles) ReadObject(_ context.Context, bucket, key string) ([]byte, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	b, ok := f.objects[bucket+"/"+key]
	if !ok {
		return nil, storage.ErrObjectNotFound
	}
	return b, nil
}

func (f *fakeTrainFiles) PutObject(_ context.Context, bucket, key string, body io.ReadSeeker, size int64, _ string) error {
	if f.putErr != nil {
		return f.putErr
	}
	b, _ := io.ReadAll(body)
	if int64(len(b)) != size {
		return errors.New("size tidak sama")
	}
	f.puts[bucket+"/"+key] = string(b)
	return nil
}

func (f *fakeTrainFiles) DeletePrefix(_ context.Context, bucket, prefix string) error {
	f.prefixes = append(f.prefixes, bucket+"/"+prefix)
	if err := f.prefixErrs[bucket+"/"+prefix]; err != nil {
		return err
	}
	return f.prefixErr
}

type fakePre struct {
	err    error
	calls  int
	gotLib string
	gotIn  []string
	out    [][]mlclient.Token
}

func (f *fakePre) Preprocess(_ context.Context, lib string, _ training.Preprocess, texts []string) ([][]mlclient.Token, error) {
	f.calls++
	f.gotLib, f.gotIn = lib, texts
	if f.err != nil {
		return nil, f.err
	}
	return f.out, nil
}

type trEnv struct {
	tr       *fakeTrainings
	ann      *fakeAnnotations
	files    *fakeTrainFiles
	jobs     *recJobs
	pre      *fakePre
	preds    *fakePredictions
	deps     Deps
	cookies  []*http.Cookie
	cookiesB []*http.Cookie // akun kedua (u2)
	router   http.Handler
}

func doneAnnotation() annotation.Run {
	return annotation.Run{ID: "a1", DatasetID: "d1", OwnerID: "u1", Number: 1, Status: annotation.StatusDone,
		Pos: 10, Neu: 12, Neg: 30}
}

func newTrEnv(rs ...training.Run) *trEnv {
	s := newFakeSessions()
	e := &trEnv{
		tr:       newFakeTrainings(rs...),
		ann:      newFakeAnnotations(doneAnnotation()),
		files:    &fakeTrainFiles{objects: map[string][]byte{}, puts: map[string]string{}},
		jobs:     &recJobs{statuses: map[string]queue.Status{}},
		pre:      &fakePre{},
		preds:    &fakePredictions{},
		cookies:  validSession(s, testNow.Add(time.Hour)),
		cookiesB: sessionFor(s, "tok-b", userB),
	}
	e.tr.data = []training.DataRow{{RowNo: 1, Teks: "bagus", Kind: "pos"}, {RowNo: 2, Teks: "jelek", Kind: "neg"}}
	e.deps = Deps{
		Sessions: s, Now: func() time.Time { return testNow }, Jobs: e.jobs, ModelsBucket: "models",
		Datasets:       newFakeDatasets(dataset.Dataset{ID: "d1", FileName: "dataset.csv", StorageKey: "d1.csv"}),
		DatasetsBucket: "datasets", DatasetFiles: &fakeFiles{},
		Annotations: e.ann, AnnotationFiles: &fakeAnnFiles{objects: map[string][]byte{}},
		Trainings: e.tr, TrainingFiles: e.files, Preprocessor: e.pre, Predictions: e.preds,
	}
	e.router = NewRouter(e.deps)
	return e
}

func (e *trEnv) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range e.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

type trainingBody struct {
	ID               string          `json:"id"`
	DatasetID        string          `json:"dataset_id"`
	FileName         string          `json:"file_name"`
	AnnotationRunID  string          `json:"annotation_run_id"`
	AnnotationNumber int             `json:"annotation_number"`
	Algorithm        string          `json:"algorithm"`
	Library          string          `json:"library"`
	Preprocess       map[string]bool `json:"preprocess"`
	Status           string          `json:"status"`
	Progress         int             `json:"progress"`
	Step             string          `json:"step"`
	Message          string          `json:"message"`
	Version          *int            `json:"version"`
	IsActive         bool            `json:"is_active"`
	Activation       string          `json:"activation"`
	ActProgress      int             `json:"activation_progress"`
	ActError         string          `json:"activation_error"`
	Train            *int            `json:"train"`
	Test             *int            `json:"test"`
	Confusion        [][]int         `json:"confusion"`
	Error            string          `json:"error"`
	CreatedAt        time.Time       `json:"created_at"`
	FinishedAt       *time.Time      `json:"finished_at"`
}

func decodeTrainings(t *testing.T, rec *httptest.ResponseRecorder) []trainingBody {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out []trainingBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func runningTraining(id, jobID string) training.Run {
	return training.Run{ID: id, DatasetID: "d1", FileName: "dataset.csv", AnnotationRunID: "a1", AnnotationNumber: 1,
		Algorithm: "svm", Library: "sastrawi", Status: training.StatusRunning, JobID: jobID, CreatedAt: testNow}
}

const goodTrain = `{"annotation_run_id":"a1","algorithm":"svm","library":"sastrawi",` +
	`"preprocess":{"caseFolding":true,"cleanSymbols":true,"stopwords":false,"lemmatize":true}}`

const goodResult = `{"train":80,"test":20,"confusion":[[5,0,0],[0,5,0],[0,0,10]]}`

// --- test ---

func TestTrainings_RequireLogin(t *testing.T) {
	e := newTrEnv()
	e.cookies = nil
	for _, r := range [][2]string{{"GET", "/api/trainings/options"}, {"GET", "/api/trainings/sources"},
		{"POST", "/api/trainings/preview"}, {"POST", "/api/trainings"}, {"GET", "/api/trainings"},
		{"POST", "/api/trainings/t1/cancel"}, {"POST", "/api/trainings/t1/activate"}} {
		assertError(t, e.do(r[0], r[1], `{}`), http.StatusUnauthorized, "unauthenticated")
	}
}

func TestTrainingOptions(t *testing.T) {
	rec := newTrEnv().do("GET", "/api/trainings/options", "")
	var got struct {
		Algorithms []struct{ ID, Label, Features, Model string }
		Libraries  []struct{ ID, Label string }
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	ids := []string{}
	for _, a := range got.Algorithms {
		ids = append(ids, a.ID)
	}
	if !reflect.DeepEqual(ids, []string{"svm", "nb", "logreg", "rf", "knn"}) || len(got.Libraries) != 1 ||
		got.Libraries[0].ID != "sastrawi" || got.Algorithms[0].Model != "SVM" {
		t.Fatalf("options = %s", rec.Body.String())
	}
}

func TestTrainingSources(t *testing.T) {
	e := newTrEnv()
	fin := testNow
	e.tr.sources = []training.Source{{DatasetID: "d1", FileName: "dataset.csv", HasRegion: true,
		Runs: []training.SourceRun{{ID: "a1", Number: 2, ModelRepo: "x/y", FinishedAt: &fin, Pos: 1, Neu: 2, Neg: 3}}}}
	rec := e.do("GET", "/api/trainings/sources", "")
	var got []struct {
		DatasetID string `json:"dataset_id"`
		FileName  string `json:"file_name"`
		HasRegion bool   `json:"has_region"`
		Runs      []struct {
			ID         string     `json:"id"`
			Number     int        `json:"number"`
			ModelRepo  string     `json:"model_repo"`
			FinishedAt *time.Time `json:"finished_at"`
			Pos        int        `json:"pos"`
			Neu        int        `json:"neu"`
			Neg        int        `json:"neg"`
		} `json:"runs"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got) != 1 || len(got[0].Runs) != 1 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	r := got[0].Runs[0]
	if got[0].DatasetID != "d1" || !got[0].HasRegion || r.ID != "a1" || r.Number != 2 || r.ModelRepo != "x/y" ||
		r.FinishedAt == nil || r.Pos != 1 || r.Neu != 2 || r.Neg != 3 {
		t.Fatalf("sources = %s", rec.Body.String())
	}
	e.tr.sources = nil
	if rec := e.do("GET", "/api/trainings/sources", ""); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("kosong = %q", rec.Body.String())
	}
}

func TestStartTraining_OK(t *testing.T) {
	e := newTrEnv()
	rec := e.do("POST", "/api/trainings", goodTrain)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got trainingBody
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Status != "running" || got.Algorithm != "svm" || got.AnnotationRunID != "a1" || got.Version != nil ||
		got.Confusion != nil || got.Preprocess["lemmatize"] != true || got.Preprocess["stopwords"] != false {
		t.Fatalf("training = %s", rec.Body.String())
	}
	n := e.tr.created[0]
	if n.DatasetID != "d1" || n.AnnotationRunID != "a1" || n.Library != "sastrawi" || n.CreatedBy == "" {
		t.Fatalf("new run = %+v", n)
	}
	want := `{"row_no":1,"teks":"bagus","kind":"pos"}` + "\n" + `{"row_no":2,"teks":"jelek","kind":"neg"}` + "\n"
	if e.files.puts["datasets/trainings/"+got.ID+"/data.jsonl"] != want {
		t.Fatalf("puts = %v", e.files.puts)
	}
	if len(e.jobs.enqueued) != 1 || e.jobs.enqueued[0].jobType != "train_model" {
		t.Fatalf("enqueued = %+v", e.jobs.enqueued)
	}
	wantPayload := map[string]any{
		"training_id": got.ID, "data_bucket": "datasets", "data_key": "trainings/" + got.ID + "/data.jsonl",
		"model_bucket": "models", "model_prefix": "trained/" + got.ID + "/", "algorithm": "svm", "library": "sastrawi",
		"preprocess": map[string]any{"caseFolding": true, "cleanSymbols": true, "stopwords": false, "lemmatize": true},
	}
	if !reflect.DeepEqual(e.jobs.enqueued[0].payload, wantPayload) {
		t.Fatalf("payload = %v", e.jobs.enqueued[0].payload)
	}
	if e.tr.runs[got.ID].JobID != "job-1" {
		t.Fatalf("job id = %q", e.tr.runs[got.ID].JobID)
	}
}

func TestStartTraining_Validation(t *testing.T) {
	notDone := doneAnnotation()
	notDone.ID, notDone.Status = "a2", annotation.StatusRunning
	few := doneAnnotation()
	few.ID, few.Neu = "a3", 9
	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"rusak", `{`, 400, "invalid_request"},
		{"tanpa hasil", strings.Replace(goodTrain, `"a1"`, `""`, 1), 400, "invalid_request"},
		{"tanpa preprocess", `{"annotation_run_id":"a1","algorithm":"svm","library":"sastrawi"}`, 400, "invalid_request"},
		{"preprocess kurang", `{"annotation_run_id":"a1","algorithm":"svm","library":"sastrawi","preprocess":{"caseFolding":true}}`, 400, "invalid_request"},
		{"algoritma", strings.Replace(goodTrain, `"svm"`, `"bert"`, 1), 400, "invalid_algorithm"},
		{"pustaka", strings.Replace(goodTrain, `"sastrawi"`, `"x"`, 1), 400, "invalid_library"},
		{"tak ada", strings.Replace(goodTrain, `"a1"`, `"zz"`, 1), 404, "not_found"},
		{"running", strings.Replace(goodTrain, `"a1"`, `"a2"`, 1), 409, "not_done"},
		{"label kurang", strings.Replace(goodTrain, `"a1"`, `"a3"`, 1), 422, "too_few_texts"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newTrEnv()
			e.ann.runs["a2"], e.ann.runs["a3"] = &notDone, &few
			rec := e.do("POST", "/api/trainings", c.body)
			assertError(t, rec, c.status, c.code)
			if c.code == "too_few_texts" && !strings.Contains(rec.Body.String(), "Tiap label butuh minimal 10 teks.") {
				t.Fatalf("pesan = %s", rec.Body.String())
			}
			if len(e.tr.created) != 0 || len(e.jobs.enqueued) != 0 {
				t.Fatal("tidak boleh membuat apa pun")
			}
		})
	}
}

func TestStartTraining_Busy(t *testing.T) {
	e := newTrEnv(runningTraining("t9", "job-9"))
	e.jobs.statuses["job-9"] = queue.Status{Status: "running"}
	assertError(t, e.do("POST", "/api/trainings", goodTrain), http.StatusConflict, "busy")
	if len(e.tr.created) != 0 {
		t.Fatal("tidak boleh membuat")
	}
	// Yang berjalan ternyata sudah selesai: sync lalu coba lagi.
	e = newTrEnv(runningTraining("t9", "job-9"))
	e.jobs.statuses["job-9"] = queue.Status{Status: "failed", Message: "x"}
	if rec := e.do("POST", "/api/trainings", goodTrain); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestStartTraining_QueueDown(t *testing.T) {
	e := newTrEnv()
	e.jobs.err = errors.New("redis down")
	assertError(t, e.do("POST", "/api/trainings", goodTrain), http.StatusServiceUnavailable, "queue_unavailable")
	if len(e.tr.runs) != 0 {
		t.Fatal("baris harus dihapus")
	}
	if !reflect.DeepEqual(e.files.prefixes, []string{"datasets/trainings/t1/"}) {
		t.Fatalf("prefixes = %v", e.files.prefixes)
	}
}

func TestStartTraining_SetJobFailsCancelsJob(t *testing.T) {
	e := newTrEnv()
	e.tr.setJobErr = errors.New("db down")
	assertError(t, e.do("POST", "/api/trainings", goodTrain), http.StatusServiceUnavailable, "queue_unavailable")
	if !reflect.DeepEqual(e.jobs.cancelled, []string{"job-1"}) {
		t.Fatalf("cancelled = %v", e.jobs.cancelled)
	}
	if len(e.tr.runs) != 0 {
		t.Fatal("baris harus dihapus")
	}
}

// Training sudah ditandai gagal klien lain sebelum job dicatat: job dibatalkan, baris tidak dihapus.
func TestStartTraining_SetJobNotRunningKeepsRow(t *testing.T) {
	e := newTrEnv()
	e.tr.setJobErr = training.ErrNotRunning
	assertError(t, e.do("POST", "/api/trainings", goodTrain), http.StatusServiceUnavailable, "queue_unavailable")
	if !reflect.DeepEqual(e.jobs.cancelled, []string{"job-1"}) {
		t.Fatalf("cancelled = %v", e.jobs.cancelled)
	}
	if _, ok := e.tr.runs["t1"]; !ok {
		t.Fatal("baris tidak boleh dihapus")
	}
}

func TestStartTraining_StorageDown(t *testing.T) {
	e := newTrEnv()
	e.files.putErr = errors.New("s3 mati")
	assertError(t, e.do("POST", "/api/trainings", goodTrain), http.StatusServiceUnavailable, "storage_unavailable")
	if len(e.tr.runs) != 0 || len(e.jobs.enqueued) != 0 {
		t.Fatal("baris harus dihapus dan tidak diantrekan")
	}
}

func TestListTrainings_SyncDone(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "done"}
	e.files.objects["models/trained/t1/result.json"] = []byte(goodResult)
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if len(got) != 1 || got[0].Status != "done" || got[0].Version == nil || *got[0].Train != 80 || *got[0].Test != 20 ||
		len(got[0].Confusion) != 3 || got[0].Progress != 0 || got[0].Step != "" || got[0].Message != "" {
		t.Fatalf("got = %+v", got)
	}
	if !reflect.DeepEqual(e.files.prefixes, []string{"datasets/trainings/t1/"}) {
		t.Fatalf("prefixes = %v", e.files.prefixes)
	}
}

func TestListTrainings_SyncFailed(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "failed", Message: "Teks kosong setelah preprocessing."}
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Status != "failed" || got[0].Error != "Training gagal: Teks kosong setelah preprocessing." {
		t.Fatalf("got = %+v", got[0])
	}
	if !reflect.DeepEqual(e.files.prefixes, []string{"datasets/trainings/t1/", "models/trained/t1/"}) {
		t.Fatalf("prefixes = %v", e.files.prefixes)
	}
}

// Pesan worker yang bukan TrainError (atau kosong) tidak boleh sampai ke pengguna.
func TestListTrainings_SyncFailedGenericMessage(t *testing.T) {
	for _, msg := range []string{"max attempts exceeded", ""} {
		e := newTrEnv(runningTraining("t1", "job-1"))
		e.jobs.statuses["job-1"] = queue.Status{Status: "failed", Message: msg}
		got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
		if got[0].Status != "failed" || got[0].Error != "Training gagal. Coba lagi." {
			t.Fatalf("msg %q: got = %+v", msg, got[0])
		}
	}
}

func TestListTrainings_StatusMissing(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Status != "failed" || got[0].Error != "Status training hilang. Coba lagi." {
		t.Fatalf("got = %+v", got[0])
	}
}

func TestListTrainings_NoJobStale(t *testing.T) {
	r := runningTraining("t1", "")
	r.CreatedAt = testNow.Add(-2 * time.Minute)
	e := newTrEnv(r)
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Status != "failed" || got[0].Error != "Antrean training tidak tersedia. Coba lagi." {
		t.Fatalf("got = %+v", got[0])
	}
}

func TestListTrainings_ResultMissingAndCorrupt(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "done"}
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Error != "Hasil training tidak ditemukan. Coba lagi." {
		t.Fatalf("got = %+v", got[0])
	}
}

func TestListTrainings_ResultCorrupt(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "done"}
	e.files.objects["models/trained/t1/result.json"] = []byte(`{"train":1,"test":5,"confusion":[[1]]}`)
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Status != "failed" || got[0].Error != "Hasil training rusak. Coba lagi." {
		t.Fatalf("got = %+v", got[0])
	}
}

func TestListTrainings_ImportTransient(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "done"}
	e.files.readErr = errors.New("s3 mati")
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Status != "running" || got[0].Message != "mengimpor hasil" {
		t.Fatalf("got = %+v", got[0])
	}
}

func TestListTrainings_Progress(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "running", Progress: 17, Message: "preprocess:120/2302"}
	got := decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Status != "running" || got[0].Progress != 17 || got[0].Step != "preprocess" ||
		got[0].Message != "preprocess:120/2302" {
		t.Fatalf("got = %+v", got[0])
	}
	e.jobs.statuses["job-1"] = queue.Status{Status: "queued"}
	got = decodeTrainings(t, e.do("GET", "/api/trainings", ""))
	if got[0].Step != "" || got[0].Message != "" {
		t.Fatalf("got = %+v", got[0])
	}
}

func TestCancel_OK(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	if rec := e.do("POST", "/api/trainings/t1/cancel", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !reflect.DeepEqual(e.jobs.cancelled, []string{"job-1"}) {
		t.Fatalf("cancelled = %v", e.jobs.cancelled)
	}
	if !reflect.DeepEqual(e.files.prefixes, []string{"datasets/trainings/t1/", "models/trained/t1/"}) {
		t.Fatalf("prefixes = %v", e.files.prefixes)
	}
	if len(e.tr.runs) != 0 {
		t.Fatal("baris masih ada")
	}
	assertError(t, e.do("POST", "/api/trainings/t1/cancel", ""), http.StatusNotFound, "not_found")
}

func TestCancel_QueueDownKeepsRow(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.err = errors.New("redis down")
	assertError(t, e.do("POST", "/api/trainings/t1/cancel", ""), http.StatusServiceUnavailable, "queue_unavailable")
	if len(e.tr.runs) != 1 {
		t.Fatal("baris harus tetap")
	}
}

func TestCancel_RaceWithImport(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.tr.deleteErr = training.ErrNotRunning
	assertError(t, e.do("POST", "/api/trainings/t1/cancel", ""), http.StatusConflict, "not_running")
	if len(e.files.prefixes) != 0 {
		t.Fatalf("objek tidak boleh disentuh: %v", e.files.prefixes)
	}
}

func TestCancel_NotRunning(t *testing.T) {
	r := runningTraining("t1", "job-1")
	r.Status = training.StatusDone
	e := newTrEnv(r)
	assertError(t, e.do("POST", "/api/trainings/t1/cancel", ""), http.StatusConflict, "not_running")
	if len(e.jobs.cancelled) != 0 || len(e.tr.runs) != 1 {
		t.Fatal("tidak boleh membatalkan")
	}
}

const goodPreview = `{"annotation_run_id":"a1","library":"sastrawi",` +
	`"preprocess":{"caseFolding":true,"cleanSymbols":true,"stopwords":false,"lemmatize":true}}`

func TestPreview_OK(t *testing.T) {
	e := newTrEnv()
	e.tr.sample = []training.DataRow{{RowNo: 7, Teks: "Rumah Bagus", Kind: "pos"}, {RowNo: 3, Teks: "jelek", Kind: "neg"}}
	res := "rumah"
	e.pre.out = [][]mlclient.Token{{{Original: "Rumah", Result: &res}, {Original: "Bagus"}}, {{Original: "jelek"}}}
	rec := e.do("POST", "/api/trainings/preview", goodPreview)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Items []struct {
			RowNo  int    `json:"row_no"`
			Teks   string `json:"teks"`
			Tokens []struct {
				Original string  `json:"original"`
				Result   *string `json:"result"`
			} `json:"tokens"`
		} `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.Items) != 2 || got.Items[0].RowNo != 7 || got.Items[0].Teks != "Rumah Bagus" ||
		got.Items[0].Tokens[0].Result == nil || *got.Items[0].Tokens[0].Result != "rumah" ||
		got.Items[0].Tokens[1].Result != nil || got.Items[1].RowNo != 3 {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if !reflect.DeepEqual(e.pre.gotIn, []string{"Rumah Bagus", "jelek"}) || e.pre.gotLib != "sastrawi" ||
		len(e.tr.samples[0]) != 0 {
		t.Fatalf("pre = %+v samples=%v", e.pre, e.tr.samples)
	}
	e.do("POST", "/api/trainings/preview", strings.Replace(goodPreview, `"library"`, `"row_nos":[3,7],"library"`, 1))
	if !reflect.DeepEqual(e.tr.samples[1], []int{3, 7}) {
		t.Fatalf("samples = %v", e.tr.samples)
	}
}

func TestPreview_Errors(t *testing.T) {
	running := doneAnnotation()
	running.ID, running.Status = "a2", annotation.StatusRunning
	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"rusak", `{`, 400, "invalid_request"},
		{"tanpa hasil", strings.Replace(goodPreview, `"a1"`, `""`, 1), 400, "invalid_request"},
		{"pustaka", strings.Replace(goodPreview, `"sastrawi"`, `"x"`, 1), 400, "invalid_request"},
		{"row_nos 3", strings.Replace(goodPreview, `"library"`, `"row_nos":[1,2,3],"library"`, 1), 400, "invalid_request"},
		{"row_nos nol", strings.Replace(goodPreview, `"library"`, `"row_nos":[0],"library"`, 1), 400, "invalid_request"},
		{"tak ada", strings.Replace(goodPreview, `"a1"`, `"zz"`, 1), 404, "not_found"},
		{"running", strings.Replace(goodPreview, `"a1"`, `"a2"`, 1), 409, "not_done"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newTrEnv()
			e.ann.runs["a2"] = &running
			assertError(t, e.do("POST", "/api/trainings/preview", c.body), c.status, c.code)
			if e.pre.calls != 0 {
				t.Fatal("ml tidak boleh dipanggil")
			}
		})
	}
}

func TestPreview_MLInvalid(t *testing.T) {
	e := newTrEnv()
	e.tr.sample = []training.DataRow{{RowNo: 1, Teks: "a", Kind: "pos"}}
	e.pre.err = mlclient.ErrInvalid
	assertError(t, e.do("POST", "/api/trainings/preview", goodPreview), http.StatusBadRequest, "invalid_request")
}

func TestPreview_MLDown(t *testing.T) {
	e := newTrEnv()
	e.tr.sample = []training.DataRow{{RowNo: 1, Teks: "a", Kind: "pos"}}
	e.pre.err = errors.New("timeout")
	rec := e.do("POST", "/api/trainings/preview", goodPreview)
	assertError(t, rec, http.StatusServiceUnavailable, "ml_unavailable")
	if !strings.Contains(rec.Body.String(), "Pratinjau tidak tersedia.") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

// Hasil anotasi milik u1 tidak bisa dipakai u2 untuk pratinjau atau training.
func TestTrainingOtherAccountAnnotation(t *testing.T) {
	e := newTrEnv()
	e.cookies = e.cookiesB
	assertError(t, e.do("POST", "/api/trainings/preview", goodPreview), http.StatusNotFound, "not_found")
	assertError(t, e.do("POST", "/api/trainings", goodTrain), http.StatusNotFound, "not_found")
	if e.pre.calls != 0 || len(e.jobs.enqueued) != 0 {
		t.Fatalf("pre calls = %d, enqueued = %+v", e.pre.calls, e.jobs.enqueued)
	}
}

func TestTrainingsOtherAccount(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-1"))
	e.jobs.statuses["job-1"] = queue.Status{Status: "running", Progress: 5}
	e.tr.sources = []training.Source{{DatasetID: "d1", FileName: "dataset.csv",
		Runs: []training.SourceRun{{ID: "a1", Number: 1}}}}
	e.cookies = e.cookiesB
	for _, path := range []string{"/api/trainings", "/api/trainings/sources"} {
		rec := e.do("GET", path, "")
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Fatalf("GET %s u2 = %d %s", path, rec.Code, rec.Body.String())
		}
	}
	assertError(t, e.do("POST", "/api/trainings/t1/cancel", ""), http.StatusNotFound, "not_found")
	if len(e.files.prefixes) != 0 || len(e.jobs.cancelled) != 0 {
		t.Fatalf("prefixes = %v, cancelled = %v", e.files.prefixes, e.jobs.cancelled)
	}
	if _, ok := e.tr.runs["t1"]; !ok {
		t.Fatal("training u1 dibatalkan oleh u2")
	}
}

func doneTraining(id string, version int) training.Run {
	r := runningTraining(id, "job-"+id)
	r.Status, r.Version = training.StatusDone, &version
	return r
}

func TestActivateTraining(t *testing.T) {
	active := doneTraining("t1", 1)
	active.IsActive = true
	e := newTrEnv(active, doneTraining("t2", 2))
	e.jobs.statuses["p-job"] = queue.Status{Status: "running", Progress: 40}
	e.preds.runs = []prediction.Run{
		{ID: "p0", TrainingID: "t1", DatasetID: "d1", Status: "done", Active: true},
		{ID: "p1", TrainingID: "t2", DatasetID: "d1", Status: "done"},
		{ID: "p2", TrainingID: "t2", DatasetID: "d2", Status: "running", JobID: "p-job"},
		{ID: "p3", TrainingID: "t2", DatasetID: "d3", Status: "running"},
	}
	// Belum aktif: mulai menebak dulu (202), model lama tetap aktif.
	rec := e.do("POST", "/api/trainings/t2/activate", "")
	var got trainingBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusAccepted ||
		got.IsActive || got.Activation != "running" {
		t.Fatalf("status %d: %+v, %v", rec.Code, got, err)
	}
	for _, r := range decodeTrainings(t, e.do("GET", "/api/trainings", "")) {
		if r.IsActive != (r.ID == "t1") {
			t.Fatalf("%s is_active = %v", r.ID, r.IsActive)
		}
		if want := map[string]int{"t1": 0, "t2": (100 + 40 + 0) / 3}[r.ID]; r.ActProgress != want {
			t.Fatalf("%s progres = %d, mau %d", r.ID, r.ActProgress, want)
		}
	}
	if rec := e.do("POST", "/api/trainings/t1/activate", ""); rec.Code != http.StatusOK {
		t.Fatalf("sudah aktif: status %d", rec.Code)
	}
}

func TestActivateTraining_Errors(t *testing.T) {
	failed := runningTraining("t2", "job-2")
	failed.Status = training.StatusFailed
	e := newTrEnv(doneTraining("t1", 1), failed)
	assertError(t, e.do("POST", "/api/trainings/t2/activate", ""), http.StatusConflict, "not_done")
	assertError(t, e.do("POST", "/api/trainings/tidak-ada/activate", ""), http.StatusNotFound, "not_found")
	e.cookies = e.cookiesB
	assertError(t, e.do("POST", "/api/trainings/t1/activate", ""), http.StatusNotFound, "not_found")
	if e.tr.runs["t1"].Activation != "" {
		t.Fatal("model u1 diaktifkan oleh u2")
	}
}
