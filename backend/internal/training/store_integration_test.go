//go:build integration

package training

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
)

// Butuh Postgres jalan dan DATABASE_URL ke DB test terpisah (sentimen_test), dijalankan dengan -p 1: setup
// mengosongkan training_runs (satu training running seluruh sistem) dan test ini menghapus datasetnya sendiri.

type fixture struct {
	s                *Store
	pool             *pgxpool.Pool
	datasetID, runID string
	userID           string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE training_runs CASCADE`); err != nil {
		t.Fatal(err)
	}
	f := fixture{s: NewStore(pool), pool: pool, datasetID: uuid.NewString()}
	sub := "test-training-" + uuid.NewString()
	if err := pool.QueryRow(ctx, `INSERT INTO users (google_sub, email, name)
		VALUES ($1::text, $1::text || '@example.invalid', 'Ani') RETURNING id::text`, sub).Scan(&f.userID); err != nil {
		t.Fatal(err)
	}
	f.dataset(t, f.datasetID, "d.csv")
	f.runID = f.annotation(t, f.datasetID, 1, "done")
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM datasets WHERE id = $1`, f.datasetID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, f.userID)
	})
	return f
}

func (f fixture) dataset(t *testing.T, id, name string) { f.datasetOf(t, id, name, f.userID) }

func (f fixture) datasetOf(t *testing.T, id, name, owner string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO datasets (id, file_name, storage_key, size_bytes, rows,
		has_region, has_source, has_date, uploaded_by) VALUES ($1::uuid, $2, $1::text || '.csv', 10, 3, true, true, true, $3)`,
		id, name, owner); err != nil {
		t.Fatal(err)
	}
}

// annotation membuat hasil anotasi milik pemilik datasetnya.
func (f fixture) annotation(t *testing.T, datasetID string, number int, status string) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(context.Background(), `
		INSERT INTO annotation_runs (dataset_id, model_repo, model_revision, number, label_map, status, pos, neu, neg,
			finished_at, created_by)
		VALUES ($1, 'o/m', 'rev', $2, '{}', $3, 5, 4, 3, now(), (SELECT uploaded_by FROM datasets WHERE id = $1))
		RETURNING id::text`,
		datasetID, number, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// otherAccount membuat akun kedua dengan satu dataset dan satu hasil anotasi done.
func (f fixture) otherAccount(t *testing.T) (userID, datasetID, runID string) {
	t.Helper()
	ctx := context.Background()
	sub := "test-training-b-" + uuid.NewString()
	if err := f.pool.QueryRow(ctx, `INSERT INTO users (google_sub, email, name)
		VALUES ($1::text, $1::text || '@example.invalid', 'Budi') RETURNING id::text`, sub).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID) })
	datasetID = uuid.NewString()
	f.datasetOf(t, datasetID, "b.csv", userID)
	return userID, datasetID, f.annotation(t, datasetID, 1, "done")
}

func (f fixture) text(t *testing.T, runID string, rowNo int, teks string, kind *string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO annotation_texts (run_id, row_no, teks, raw_label,
		score, kind) VALUES ($1, $2, $3, 'X', 0.9, $4)`, runID, rowNo, teks, kind); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) create(t *testing.T) Run {
	t.Helper()
	r, err := f.s.Create(context.Background(), NewRun{
		DatasetID: f.datasetID, AnnotationRunID: f.runID, Algorithm: "svm", Library: "sastrawi",
		Preprocess: Preprocess{CaseFolding: true, Stopwords: true}, CreatedBy: f.userID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var res = Result{Train: 8, Test: 4, Confusion: [][]int{{1, 0, 0}, {0, 2, 0}, {0, 0, 1}}}

func TestStore_CreateGetList(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.create(t)
	if r.Status != StatusRunning || r.FileName != "d.csv" || r.AnnotationNumber != 1 || r.Algorithm != "svm" ||
		r.Library != "sastrawi" || !r.Preprocess.CaseFolding || r.Preprocess.Lemmatize || r.Version != nil ||
		r.Confusion != nil || r.ArtifactKey != "" {
		t.Fatalf("run = %+v", r)
	}
	if err := f.s.SetJob(ctx, r.ID, "job-1"); err != nil {
		t.Fatal(err)
	}
	got, err := f.s.Get(ctx, f.userID, r.ID)
	if err != nil || got.JobID != "job-1" {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if _, err := f.s.Get(ctx, f.userID, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown err = %v", err)
	}
	if _, err := f.s.Get(ctx, f.userID, "bukan-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-uuid err = %v", err)
	}
	if err := f.s.SetJob(ctx, uuid.NewString(), "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetJob unknown err = %v", err)
	}
	if err := f.s.MarkFailed(ctx, r.ID, "gagal"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetJob(ctx, r.ID, "job-2"); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("SetJob failed run err = %v", err)
	}
	if got, _ := f.s.Get(ctx, f.userID, r.ID); got.JobID != "job-1" {
		t.Fatalf("job id berubah: %q", got.JobID)
	}
	r2 := f.create(t)
	list, err := f.s.List(ctx, f.userID)
	if err != nil || len(list) != 2 || list[0].ID != r2.ID || list[1].Status != StatusFailed || list[1].Error != "gagal" ||
		list[1].FinishedAt == nil {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if run, ok, err := f.s.Running(ctx); err != nil || !ok || run.ID != r2.ID {
		t.Fatalf("running = %+v %v %v", run, ok, err)
	}
	if ok, err := f.s.RunningForDataset(ctx, f.datasetID); err != nil || !ok {
		t.Fatalf("RunningForDataset = %v %v", ok, err)
	}
	if ok, _ := f.s.RunningForDataset(ctx, uuid.NewString()); ok {
		t.Fatal("dataset lain tidak running")
	}
}

func TestStore_CreateBusy(t *testing.T) {
	f := newFixture(t)
	f.create(t)
	_, err := f.s.Create(context.Background(), NewRun{DatasetID: f.datasetID, AnnotationRunID: f.runID,
		Algorithm: "nb", Library: "sastrawi"})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	var n int
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM training_runs`).Scan(&n)
	if n != 1 {
		t.Fatalf("rows = %d", n)
	}
}

func TestStore_CompleteAssignsVersion(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.create(t)
	if err := f.s.Complete(ctx, a.ID, res); err != nil {
		t.Fatal(err)
	}
	got, _ := f.s.Get(ctx, f.userID, a.ID)
	if got.Status != StatusDone || got.Version == nil || *got.Version != 1 || *got.TrainCount != 8 ||
		*got.TestCount != 4 || !reflect.DeepEqual(got.Confusion, res.Confusion) ||
		got.ArtifactKey != "trained/"+a.ID+"/" || got.FinishedAt == nil {
		t.Fatalf("a = %+v", got)
	}
	b := f.create(t)
	if err := f.s.Complete(ctx, b.ID, res); err != nil {
		t.Fatal(err)
	}
	// Complete ulang tidak mengubah apa pun.
	if err := f.s.Complete(ctx, a.ID, Result{Train: 1, Test: 0, Confusion: make([][]int, 3)}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Complete(ctx, b.ID, res); err != nil {
		t.Fatal(err)
	}
	a2, _ := f.s.Get(ctx, f.userID, a.ID)
	b2, _ := f.s.Get(ctx, f.userID, b.ID)
	if *a2.Version != 1 || *b2.Version != 2 || *a2.TrainCount != 8 {
		t.Fatalf("versions: a=%v b=%v train=%v", *a2.Version, *b2.Version, *a2.TrainCount)
	}
	if err := f.s.Complete(ctx, uuid.NewString(), res); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown err = %v", err)
	}
	// Gagal lalu Complete tidak menghidupkan lagi.
	c := f.create(t)
	_ = f.s.MarkFailed(ctx, c.ID, "x")
	_ = f.s.Complete(ctx, c.ID, res)
	if c2, _ := f.s.Get(ctx, f.userID, c.ID); c2.Status != StatusFailed || c2.Version != nil {
		t.Fatalf("c = %+v", c2)
	}
	ids, err := f.s.ArtifactsForDataset(ctx, f.datasetID)
	if err != nil || len(ids) != 2 {
		t.Fatalf("artifacts = %v %v", ids, err)
	}
}

func TestStore_DeleteOnlyRunning(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.create(t)
	if err := f.s.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.userID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("masih ada: %v", err)
	}
	if err := f.s.Delete(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete ulang err = %v", err)
	}
	b := f.create(t)
	_ = f.s.Complete(ctx, b.ID, res)
	if err := f.s.Delete(ctx, b.ID); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("done err = %v", err)
	}
	c := f.create(t)
	_ = f.s.MarkFailed(ctx, c.ID, "x")
	if err := f.s.Delete(ctx, c.ID); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("failed err = %v", err)
	}
	if _, ok, _ := f.s.Running(ctx); ok {
		t.Fatal("tidak boleh ada running")
	}
}

func TestStore_Sources(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.annotation(t, f.datasetID, 2, "running")
	f.annotation(t, f.datasetID, 3, "failed")
	latest := f.annotation(t, f.datasetID, 4, "done")
	// Dataset lebih baru dengan satu hasil done, dan dataset tanpa hasil done.
	newer := uuid.NewString()
	f.dataset(t, newer, "newer.csv")
	f.annotation(t, newer, 1, "done")
	only := uuid.NewString()
	f.dataset(t, only, "only-running.csv")
	f.annotation(t, only, 1, "running")
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM datasets WHERE id = ANY($1)`, []string{newer, only})
	})
	if _, err := f.pool.Exec(ctx, `UPDATE datasets SET created_at = now() + interval '1 hour' WHERE id = $1`,
		newer); err != nil {
		t.Fatal(err)
	}
	all, err := f.s.Sources(ctx, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	var got []Source
	for _, s := range all {
		if s.DatasetID == f.datasetID || s.DatasetID == newer || s.DatasetID == only {
			got = append(got, s)
		}
	}
	if len(got) != 2 || got[0].DatasetID != newer || got[1].DatasetID != f.datasetID {
		t.Fatalf("sources = %+v", got)
	}
	s := got[1]
	if s.FileName != "d.csv" || !s.HasRegion || len(s.Runs) != 2 || s.Runs[0].Number != 4 || s.Runs[0].ID != latest ||
		s.Runs[1].Number != 1 || s.Runs[1].ID != f.runID ||
		s.Runs[0].Pos != 5 || s.Runs[0].Neu != 4 || s.Runs[0].Neg != 3 || s.Runs[0].ModelRepo != "o/m" ||
		s.Runs[0].FinishedAt == nil {
		t.Fatalf("source = %+v", s)
	}
}

func ptr(s string) *string { return &s }

func TestStore_DataSkipsIgnored(t *testing.T) {
	f := newFixture(t)
	f.text(t, f.runID, 3, "c", ptr("neg"))
	f.text(t, f.runID, 1, "a", ptr("pos"))
	f.text(t, f.runID, 2, "b", nil)
	f.text(t, f.runID, 4, "d", ptr("neu"))
	got, err := f.s.Data(context.Background(), f.runID)
	want := []DataRow{{1, "a", "pos"}, {3, "c", "neg"}, {4, "d", "neu"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("data = %+v, %v", got, err)
	}
	if rows, err := f.s.Data(context.Background(), "bukan-uuid"); err != nil || len(rows) != 0 {
		t.Fatalf("non-uuid = %+v %v", rows, err)
	}
}

func TestStore_SampleByRowNos(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for i := 1; i <= 6; i++ {
		kind := ptr("pos")
		if i == 2 {
			kind = nil
		}
		f.text(t, f.runID, i, "t", kind)
	}
	got, err := f.s.Sample(ctx, f.runID, []int{5, 2, 1}, 2)
	if err != nil || len(got) != 2 || got[0].RowNo != 1 || got[1].RowNo != 5 {
		t.Fatalf("by row_nos = %+v, %v", got, err)
	}
	got, err = f.s.Sample(ctx, f.runID, nil, 2)
	if err != nil || len(got) != 2 || got[0].RowNo == got[1].RowNo {
		t.Fatalf("random = %+v, %v", got, err)
	}
	for _, r := range got {
		if r.RowNo == 2 {
			t.Fatal("baris diabaikan tidak boleh muncul")
		}
	}
	got, _ = f.s.Sample(ctx, f.runID, nil, 100)
	if len(got) != 5 {
		t.Fatalf("limit > jumlah: %d", len(got))
	}
}

func TestStore_CascadeOnDatasetDelete(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.create(t)
	if err := f.s.Complete(ctx, a.ID, res); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM datasets WHERE id = $1`, f.datasetID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.userID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func (f fixture) createOn(t *testing.T, datasetID, runID, owner string) Run {
	t.Helper()
	r, err := f.s.Create(context.Background(), NewRun{
		DatasetID: datasetID, AnnotationRunID: runID, Algorithm: "svm", Library: "sastrawi",
		Preprocess: Preprocess{CaseFolding: true}, CreatedBy: owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVersionPerOwner(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	bUser, bDataset, bRun := f.otherAccount(t)
	var ids []string
	for _, o := range []struct{ ds, run, owner string }{
		{f.datasetID, f.runID, f.userID}, {f.datasetID, f.runID, f.userID}, {bDataset, bRun, bUser},
	} {
		r := f.createOn(t, o.ds, o.run, o.owner)
		if err := f.s.Complete(ctx, r.ID, res); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	want := []struct {
		owner   string
		version int
	}{{f.userID, 1}, {f.userID, 2}, {bUser, 1}}
	for i, w := range want {
		got, err := f.s.Get(ctx, w.owner, ids[i])
		if err != nil || got.Version == nil || *got.Version != w.version || got.OwnerID != w.owner {
			t.Fatalf("run %d = %+v, %v; want v%d", i, got, err, w.version)
		}
	}
}

func TestTrainingsPerOwner(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	bUser, _, _ := f.otherAccount(t)
	a := f.create(t)
	if list, err := f.s.List(ctx, bUser); err != nil || len(list) != 0 {
		t.Fatalf("List(B) = %+v, %v", list, err)
	}
	if _, err := f.s.Get(ctx, bUser, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(B) = %v, want ErrNotFound", err)
	}
	srcs, err := f.s.Sources(ctx, bUser)
	if err != nil || len(srcs) != 1 || srcs[0].FileName != "b.csv" {
		t.Fatalf("Sources(B) = %+v, %v", srcs, err)
	}
	for _, s := range srcs {
		if s.DatasetID == f.datasetID {
			t.Fatal("Sources(B) memuat dataset A")
		}
	}
}

func (f fixture) done(t *testing.T) Run {
	t.Helper()
	r := f.create(t)
	if err := f.s.Complete(context.Background(), r.ID, res); err != nil {
		t.Fatal(err)
	}
	r, err := f.s.Get(context.Background(), f.userID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// predict mencatat tebakan satu model atas satu dataset (mengganti yang lama bila ada).
func (f fixture) predict(t *testing.T, trainingID, datasetID, status string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO prediction_runs (training_id, dataset_id, status, error) VALUES ($1, $2, $3, 'galat')
		ON CONFLICT (training_id, dataset_id) DO UPDATE SET status = $3`, trainingID, datasetID, status); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) settle(t *testing.T) {
	t.Helper()
	if err := f.s.SettleActivations(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStore_ActivationWaitsForAllDatasetsAndFails(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	second := uuid.NewString()
	f.dataset(t, second, "kedua.csv")
	one, two := f.done(t), f.done(t)
	activate := func(id string) {
		t.Helper()
		if _, err := f.s.Activate(ctx, f.userID, id); err != nil {
			t.Fatal(err)
		}
	}
	state := func(id string) (bool, string, string) {
		t.Helper()
		r, err := f.s.Get(ctx, f.userID, id)
		if err != nil {
			t.Fatal(err)
		}
		return r.IsActive, r.Activation, r.ActivationError
	}
	activate(one.ID)
	f.predict(t, one.ID, f.datasetID, "done")
	f.predict(t, one.ID, second, "running")
	f.settle(t)
	if active, act, _ := state(one.ID); active || act != ActivationRunning {
		t.Fatalf("dataset kedua belum selesai: %v %q", active, act)
	}
	f.predict(t, one.ID, second, "done")
	f.settle(t)
	if active, _, _ := state(one.ID); !active {
		t.Fatal("semua selesai tetapi belum aktif")
	}
	// Gagal di satu dataset: model lama tetap aktif, alasannya menyebut file-nya.
	activate(two.ID)
	f.predict(t, two.ID, f.datasetID, "done")
	f.predict(t, two.ID, second, "failed")
	f.settle(t)
	if active, act, msg := state(two.ID); active || act != ActivationFailed || msg != "kedua.csv: galat" {
		t.Fatalf("gagal = %v %q %q", active, act, msg)
	}
	if active, _, _ := state(one.ID); !active {
		t.Fatal("model lama harus tetap aktif")
	}
	// Coba lagi: tebakan yang gagal dibuang supaya dibuat ulang, yang selesai dipakai lagi.
	activate(two.ID)
	var n int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM prediction_runs WHERE training_id = $1`, two.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tebakan tersisa = %d, %v", n, err)
	}
	// Mengaktifkan yang sudah aktif membatalkan aktivasi lain.
	activate(one.ID)
	if _, act, _ := state(two.ID); act != "" {
		t.Fatalf("aktivasi lain = %q", act)
	}
}

func TestStore_ActivateOnePerAccount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	userB, datasetB, runB := f.otherAccount(t)
	b, err := f.s.Create(ctx, NewRun{DatasetID: datasetB, AnnotationRunID: runB, Algorithm: "nb",
		Library: "sastrawi", CreatedBy: userB})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Activate(ctx, userB, b.ID); !errors.Is(err, ErrNotDone) {
		t.Fatalf("running err = %v", err)
	}
	if err := f.s.Complete(ctx, b.ID, res); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Activate(ctx, userB, b.ID); err != nil {
		t.Fatal(err)
	}
	f.predict(t, b.ID, datasetB, "done")
	f.settle(t)
	one, two := f.done(t), f.done(t)
	if one.IsActive || two.IsActive || one.Activation != "" {
		t.Fatal("model baru tidak boleh otomatis aktif")
	}
	for _, id := range []string{one.ID, two.ID} {
		if r, err := f.s.Activate(ctx, f.userID, id); err != nil || r.ID != id || r.Activation != ActivationRunning {
			t.Fatalf("activate = %+v, %v", r, err)
		}
		f.settle(t) // belum ditebak: belum berganti
		if r, _ := f.s.Get(ctx, f.userID, id); r.IsActive {
			t.Fatal("aktif sebelum dataset selesai ditebak")
		}
		f.predict(t, id, f.datasetID, "done")
		f.settle(t)
		if r, _ := f.s.Get(ctx, f.userID, id); !r.IsActive || r.Activation != "" {
			t.Fatalf("setelah settle = %+v", r)
		}
	}
	// Mengaktifkan model yang sudah aktif tidak memulai apa pun.
	if r, err := f.s.Activate(ctx, f.userID, two.ID); err != nil || !r.IsActive || r.Activation != "" {
		t.Fatalf("aktif lagi = %+v, %v", r, err)
	}
	if r, _ := f.s.Get(ctx, f.userID, one.ID); r.IsActive {
		t.Fatal("versi lama masih aktif")
	}
	for _, id := range []string{b.ID, uuid.NewString(), "bukan-uuid"} {
		if _, err := f.s.Activate(ctx, f.userID, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("activate %s err = %v", id, err)
		}
	}
	if r, _ := f.s.Get(ctx, userB, b.ID); !r.IsActive {
		t.Fatal("model akun lain ikut berubah")
	}
	if r, _ := f.s.Get(ctx, f.userID, two.ID); !r.IsActive {
		t.Fatal("aktivasi yang gagal mengubah model aktif")
	}
}

func TestStore_VersionNotReused(t *testing.T) {
	f := newFixture(t)
	f.done(t)
	top := f.done(t)
	if *top.Version != 2 {
		t.Fatalf("version = %d", *top.Version)
	}
	if _, err := f.pool.Exec(context.Background(), `DELETE FROM training_runs WHERE id = $1`, top.ID); err != nil {
		t.Fatal(err)
	}
	if next := f.done(t); *next.Version != 3 {
		t.Fatalf("version = %d, mau 3", *next.Version)
	}
}
