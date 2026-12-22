package prediction

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/queue"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/storage"
)

type fakeRuns struct {
	stale       []Stale
	setJobErr   error
	running     []Run
	jobs        map[string]string
	failed      map[string]string
	completed   map[string]int
	completeErr error
	calls       []string
}

func (f *fakeRuns) Prune(context.Context) ([]Stale, error) {
	f.calls = append(f.calls, "prune")
	return f.stale, nil
}
func (f *fakeRuns) Ensure(context.Context) error { f.calls = append(f.calls, "ensure"); return nil }
func (f *fakeRuns) Running(context.Context) ([]Run, error) {
	f.calls = append(f.calls, "running")
	return f.running, nil
}
func (f *fakeRuns) SetJob(_ context.Context, id, job string) error {
	if f.setJobErr != nil {
		return f.setJobErr
	}
	f.jobs[id] = job
	return nil
}
func (f *fakeRuns) MarkFailed(_ context.Context, id, msg string) error {
	f.failed[id] = msg
	return nil
}
func (f *fakeRuns) Complete(_ context.Context, id string, rows []Row) error {
	if f.completeErr != nil {
		return f.completeErr
	}
	f.completed[id] = len(rows)
	return nil
}
func (f *fakeRuns) SettleActivations(context.Context) error {
	f.calls = append(f.calls, "settle")
	return nil
}

type fakeJobs struct {
	status     map[string]queue.Status
	enqueued   []Payload
	enqueueErr error
	cancelled  []string
}

func (f *fakeJobs) Enqueue(_ context.Context, typ string, p any) (string, error) {
	if f.enqueueErr != nil {
		return "", f.enqueueErr
	}
	if typ != "predict_dataset" {
		return "", errors.New("jenis job salah")
	}
	f.enqueued = append(f.enqueued, p.(Payload))
	return "job-baru", nil
}
func (f *fakeJobs) Get(_ context.Context, id string) (queue.Status, bool, error) {
	st, ok := f.status[id]
	return st, ok, nil
}
func (f *fakeJobs) Cancel(_ context.Context, id string) error {
	f.cancelled = append(f.cancelled, id)
	return nil
}

type fakeFiles map[string]string

func (f fakeFiles) ReadObject(_ context.Context, _, key string) ([]byte, error) {
	if v, ok := f[key]; ok {
		return []byte(v), nil
	}
	return nil, storage.ErrObjectNotFound
}
func (f fakeFiles) DeleteObject(_ context.Context, _, key string) error { delete(f, key); return nil }

func setup(running ...Run) (*fakeRuns, *fakeJobs, fakeFiles, *Runner) {
	runs := &fakeRuns{running: running, jobs: map[string]string{}, failed: map[string]string{}, completed: map[string]int{}}
	jobs := &fakeJobs{status: map[string]queue.Status{}}
	files := fakeFiles{}
	return runs, jobs, files, &Runner{Runs: runs, Activations: runs, Jobs: jobs, Files: files,
		DatasetsBucket: "ds", ModelsBucket: "mo"}
}

func tick(t *testing.T, r *Runner) {
	t.Helper()
	if err := r.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTick_OrderAndCancelsStaleJobs(t *testing.T) {
	runs, jobs, files, r := setup()
	runs.stale = []Stale{{ID: "p1", JobID: "j1"}}
	files["predictions/p1.jsonl"] = "x"
	tick(t, r)
	if len(files) != 0 {
		t.Fatalf("file tersisa = %v", files)
	}
	if want := []string{"prune", "ensure", "running", "settle"}; !reflect.DeepEqual(runs.calls, want) {
		t.Fatalf("calls = %v", runs.calls)
	}
	if !reflect.DeepEqual(jobs.cancelled, []string{"j1"}) {
		t.Fatalf("cancelled = %v", jobs.cancelled)
	}
}

func TestTick_EnqueuesRunWithoutJob(t *testing.T) {
	runs, jobs, _, r := setup(Run{ID: "p1", TrainingID: "t1", DatasetKey: "d1.csv"})
	tick(t, r)
	want := Payload{PredictionID: "p1", DatasetBucket: "ds", DatasetKey: "d1.csv", ModelBucket: "mo",
		ModelKey: "trained/t1/model.joblib", ResultBucket: "ds", ResultKey: "predictions/p1.jsonl"}
	if len(jobs.enqueued) != 1 || jobs.enqueued[0] != want || runs.jobs["p1"] != "job-baru" {
		t.Fatalf("enqueued = %+v, jobs = %v", jobs.enqueued, runs.jobs)
	}
}

func TestTick_RunDeletedWhileEnqueuingIsCancelled(t *testing.T) {
	runs, jobs, _, r := setup(Run{ID: "p1", TrainingID: "t1"})
	runs.setJobErr = ErrNotFound
	tick(t, r)
	if !reflect.DeepEqual(jobs.cancelled, []string{"job-baru"}) {
		t.Fatalf("cancelled = %v", jobs.cancelled)
	}
}

func TestTick_QueueDownKeepsRunForNextTick(t *testing.T) {
	runs, jobs, _, r := setup(Run{ID: "p1", TrainingID: "t1"})
	jobs.enqueueErr = errors.New("redis mati")
	tick(t, r)
	if len(runs.jobs) != 0 || len(runs.failed) != 0 {
		t.Fatalf("jobs = %v, failed = %v", runs.jobs, runs.failed)
	}
}

func TestTick_LostJobIsEnqueuedAgain(t *testing.T) {
	runs, _, _, r := setup(Run{ID: "p1", JobID: "hilang"})
	tick(t, r)
	if job, ok := runs.jobs["p1"]; !ok || job != "" {
		t.Fatalf("jobs = %v", runs.jobs)
	}
}

func TestTick_ImportsDoneAndReportsFailures(t *testing.T) {
	runs, jobs, files, r := setup(Run{ID: "ok", JobID: "a"}, Run{ID: "gagal", JobID: "b"},
		Run{ID: "tanpafile", JobID: "a"}, Run{ID: "rusak", JobID: "a"}, Run{ID: "jalan", JobID: "c"})
	jobs.status["a"] = queue.Status{Status: "done"}
	jobs.status["b"] = queue.Status{Status: "failed", Message: "Latih ulang model ini."}
	jobs.status["c"] = queue.Status{Status: "running", Progress: 40}
	files["predictions/ok.jsonl"] = `{"row_no":1,"teks":"a","kind":"pos"}`
	files["predictions/rusak.jsonl"] = `{"row_no":1,"teks":"a","kind":"aneh"}`
	tick(t, r)
	if runs.completed["ok"] != 1 || len(runs.completed) != 1 {
		t.Fatalf("completed = %v", runs.completed)
	}
	want := map[string]string{"gagal": "Latih ulang model ini.", "tanpafile": "Hasil tebakan tidak ditemukan.",
		"rusak": "Hasil tebakan rusak."}
	if !reflect.DeepEqual(runs.failed, want) {
		t.Fatalf("failed = %v", runs.failed)
	}
	if len(files) != 0 {
		t.Fatalf("file tersisa = %v", files)
	}
}

func TestTick_TemporaryImportErrorKeepsFile(t *testing.T) {
	runs, jobs, files, r := setup(Run{ID: "ok", JobID: "a"})
	jobs.status["a"] = queue.Status{Status: "done"}
	files["predictions/ok.jsonl"] = `{"row_no":1,"teks":"a","kind":"pos"}`
	runs.completeErr = errors.New("postgres mati")
	tick(t, r)
	if len(runs.failed) != 0 || len(files) != 1 {
		t.Fatalf("failed = %v, files = %v", runs.failed, files)
	}
	runs.completeErr = ErrBadData
	tick(t, r)
	if runs.failed["ok"] == "" || len(files) != 0 {
		t.Fatalf("failed = %v, files = %v", runs.failed, files)
	}
}
