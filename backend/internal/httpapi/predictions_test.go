package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/annotation"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/prediction"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

// fakePredictions: semua isinya milik u1.
type fakePredictions struct {
	runs     []prediction.Run
	stale    map[string][]prediction.Stale
	pipeline prediction.Pipeline
	err      error
}

func (f *fakePredictions) List(_ context.Context, owner string) ([]prediction.Run, error) {
	if f.err != nil || owner != "u1" {
		return nil, f.err
	}
	return f.runs, nil
}

func (f *fakePredictions) ForDataset(_ context.Context, id string) ([]prediction.Stale, error) {
	return f.stale[id], f.err
}

func (f *fakePredictions) Pipeline(_ context.Context, owner string) (prediction.Pipeline, error) {
	if f.err != nil || owner != "u1" {
		return prediction.Pipeline{}, f.err
	}
	return f.pipeline, nil
}

func TestPipeline(t *testing.T) {
	e := newTrEnv()
	v, next := 3, 4
	e.preds.pipeline = prediction.Pipeline{Datasets: 2, Annotations: 1, Models: 2, ActiveVersion: &v,
		Confusion: [][]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, Pending: 1, Failed: 1, ActivatingVersion: &next}
	rec := e.do("GET", "/api/pipeline", "")
	want := `{"datasets":2,"annotations":1,"models":2,"active":{"version":3,"confusion":[[1,0,0],[0,1,0],[0,0,1]]},` +
		`"pending":1,"failed":1,"activating_version":4}`
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	// Akun lain: kosong, tanpa model aktif.
	e.cookies = e.cookiesB
	want = `{"datasets":0,"annotations":0,"models":0,"active":null,"pending":0,"failed":0,"activating_version":null}`
	if rec := e.do("GET", "/api/pipeline", ""); strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("u2: %s", rec.Body)
	}
	e.preds.err = errors.New("postgres mati")
	assertError(t, e.do("GET", "/api/pipeline", ""), http.StatusInternalServerError, "db_unavailable")
	e.cookies = nil
	assertError(t, e.do("GET", "/api/pipeline", ""), http.StatusUnauthorized, "unauthenticated")
}

func TestDatasets_ListPredictionOfActiveModel(t *testing.T) {
	e := newTrEnv()
	e.preds.runs = []prediction.Run{
		{ID: "p1", DatasetID: "d1", TrainingID: "t1", Status: "done", Active: true, Total: 10, Pos: 5, Neu: 1, Neg: 3, Skipped: 1},
		{ID: "p2", DatasetID: "d1", TrainingID: "t2", Status: "running"}, // sedang diaktifkan: belum ditampilkan
	}
	var got []struct {
		Prediction *datasetPredictionJSON `json:"prediction"`
	}
	list := func() {
		t.Helper()
		rec := e.do("GET", "/api/datasets", "")
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || len(got) != 1 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
	}
	list()
	want := datasetPredictionJSON{Status: "done", Total: 10, Counts: runCountsJSON{Pos: 5, Neu: 1, Neg: 3}, Skipped: 1}
	if got[0].Prediction == nil || *got[0].Prediction != want {
		t.Fatalf("prediction = %+v", got[0].Prediction)
	}
	e.preds.runs, got = nil, nil
	list()
	if got[0].Prediction != nil {
		t.Fatalf("tanpa model aktif = %+v", got[0].Prediction)
	}
}

func TestDeleteDataset_CancelsRunningPredictions(t *testing.T) {
	e := newTrEnv()
	files := &fakeFiles{}
	e.deps.DatasetFiles = files
	e.router = NewRouter(e.deps)
	e.preds.stale = map[string][]prediction.Stale{"d1": {{ID: "p1", JobID: "j1"}}}
	if rec := e.do("DELETE", "/api/datasets/d1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if !reflect.DeepEqual(e.jobs.cancelled, []string{"j1"}) {
		t.Fatalf("cancelled = %v", e.jobs.cancelled)
	}
	if want := []string{"datasets/predictions/p1.jsonl", "datasets/d1.csv"}; !reflect.DeepEqual(files.deletes, want) {
		t.Fatalf("deletes = %v", files.deletes)
	}
}

// Satu putaran SyncLoop mengimpor hasil worker tanpa ada permintaan halaman.
func TestSyncLoop_ImportsWithoutRequests(t *testing.T) {
	e := newTrEnv(runningTraining("t1", "job-t"))
	run := annotation.Run{ID: "a2", DatasetID: "d1", OwnerID: "u1", Status: annotation.StatusRunning, JobID: "job-a",
		CreatedAt: testNow}
	e.ann.runs["a2"] = &run
	e.jobs.statuses["job-t"] = queue.Status{Status: "done"}
	e.jobs.statuses["job-a"] = queue.Status{Status: "done"}
	e.files.objects["models/"+training.ResultKey("t1")] = []byte(`{"train":8,"test":3,"confusion":[[1,0,0],[0,1,0],[0,0,1]]}`)
	e.deps.AnnotationFiles = &fakeAnnFiles{objects: map[string][]byte{
		"datasets/annotations/a2.jsonl": []byte(`{"row_no":1,"teks":"a","label":"POSITIVE","score":0.9}`)}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // satu putaran lalu berhenti
	SyncLoop(ctx, e.deps, 1)
	if e.ann.runs["a2"].Status != annotation.StatusDone || e.tr.runs["t1"].Status != training.StatusDone {
		t.Fatalf("anotasi = %s, training = %s", e.ann.runs["a2"].Status, e.tr.runs["t1"].Status)
	}
}

// Sync latar menyelesaikan training tepat sebelum permintaan halaman menganggapnya gagal: model tidak boleh dihapus.
func TestSyncTraining_LostRaceKeepsModel(t *testing.T) {
	e := newTrEnv(doneTraining("t1", 1))
	h := newTrainingHandlers(e.deps)
	old := runningTraining("t1", "hilang")
	old.OwnerID = "u1"
	h.sync(context.Background(), &old)
	if old.Status != training.StatusDone || len(e.files.prefixes) != 0 {
		t.Fatalf("status = %s, dihapus = %v", old.Status, e.files.prefixes)
	}
}
