//go:build integration

package prediction

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/parseraspek"
)

// Butuh Postgres jalan dan DATABASE_URL ke DB test terpisah (sentimen_test), dijalankan dengan -p 1: Prune dan
// Ensure bekerja di seluruh tabel.

type fixture struct {
	s         *Store
	pool      *pgxpool.Pool
	user      string
	otherUser string
	datasets  [2]string // milik user, terlama dulu
	other     string    // dataset milik otherUser
	model     string    // training done milik user, belum aktif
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
	f := fixture{pool: pool, s: NewStore(pool, fakeResolver{"Kab. Malang": "3507"})}
	for _, id := range []*string{&f.user, &f.otherUser} {
		f.scan(t, id, `INSERT INTO users (google_sub, email, name)
			VALUES ('test-prediction-' || gen_random_uuid(), gen_random_uuid() || '@example.invalid', 'Ani') RETURNING id::text`)
	}
	f.datasets = [2]string{f.dataset(t, f.user), f.dataset(t, f.user)}
	f.other = f.dataset(t, f.otherUser)
	f.model = f.training(t, f.datasets[0], 1)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, []string{f.user, f.otherUser})
	})
	return f
}

func (f fixture) scan(t *testing.T, dst any, sql string, args ...any) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f fixture) dataset(t *testing.T, owner string) string {
	t.Helper()
	id := uuid.NewString()
	f.exec(t, `INSERT INTO datasets (id, file_name, storage_key, size_bytes, rows, has_region, has_source, has_date,
		uploaded_by, created_at) VALUES ($1::uuid, 'd.csv', $1::text || '.csv', 10, 3, true, true, true, $2, clock_timestamp())`, id, owner)
	return id
}

// training membuat hasil anotasi + training done milik pemilik dataset.
func (f fixture) training(t *testing.T, datasetID string, version int) string {
	t.Helper()
	var run, id string
	f.scan(t, &run, `INSERT INTO annotation_runs (dataset_id, model_repo, model_revision, number, label_map, status, created_by)
		VALUES ($1, 'o/m', 'rev', $2, '{}', 'done', (SELECT uploaded_by FROM datasets WHERE id = $1)) RETURNING id::text`,
		datasetID, version)
	f.scan(t, &id, `INSERT INTO training_runs (dataset_id, annotation_run_id, algorithm, library, preprocess, status, version,
			confusion, created_by)
		VALUES ($1, $2, 'svm', 'sastrawi', '{}', 'done', $3, '[[1,0,0],[0,1,0],[0,0,1]]',
			(SELECT uploaded_by FROM datasets WHERE id = $1)) RETURNING id::text`, datasetID, run, version)
	return id
}

func (f fixture) activate(t *testing.T, id string) {
	t.Helper()
	f.exec(t, `UPDATE training_runs SET is_active = false, activation = '' WHERE created_by = (SELECT created_by FROM training_runs WHERE id = $1)`, id)
	f.exec(t, `UPDATE training_runs SET is_active = true WHERE id = $1`, id)
}

func (f fixture) ensure(t *testing.T) []Run {
	t.Helper()
	if err := f.s.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	list, err := f.s.List(context.Background(), f.user)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func kind(k string) *string { return &k }

func TestEnsureCoversActiveAndActivatingModels(t *testing.T) {
	f := newFixture(t)
	if list := f.ensure(t); len(list) != 0 {
		t.Fatalf("tanpa model aktif = %+v", list)
	}
	f.activate(t, f.model)
	list := f.ensure(t)
	if len(list) != 2 || list[0].DatasetID != f.datasets[0] || list[1].DatasetID != f.datasets[1] ||
		list[0].Status != StatusRunning || !list[0].Active || list[0].DatasetKey != f.datasets[0]+".csv" {
		t.Fatalf("model aktif = %+v", list)
	}
	next := f.training(t, f.datasets[0], 2)
	f.exec(t, `UPDATE training_runs SET activation = 'running' WHERE id = $1`, next)
	if list := f.ensure(t); len(list) != 4 {
		t.Fatalf("aktif + sedang diaktifkan = %d, mau 4", len(list))
	}
	// Dataset yang baru diunggah ikut ditebak kedua model; panggilan ulang tidak menggandakan.
	f.dataset(t, f.user)
	f.ensure(t)
	if list := f.ensure(t); len(list) != 6 {
		t.Fatalf("setelah unggah = %d, mau 6", len(list))
	}
	if list, err := f.s.List(context.Background(), f.otherUser); err != nil || len(list) != 0 {
		t.Fatalf("akun lain = %+v, %v", list, err)
	}
}

func TestPruneKeepsOnlyUsedModels(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.activate(t, f.model)
	old := f.ensure(t)
	if err := f.s.SetJob(ctx, old[0].ID, "job-lama"); err != nil {
		t.Fatal(err)
	}
	next := f.training(t, f.datasets[0], 2)
	f.activate(t, next)
	f.ensure(t)
	stale, err := f.s.Prune(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range stale {
		found = found || s == Stale{ID: old[0].ID, JobID: "job-lama"}
	}
	if !found {
		t.Fatalf("stale = %+v", stale)
	}
	for _, r := range f.ensure(t) {
		if r.TrainingID != next {
			t.Fatalf("tebakan model lama tersisa: %+v", r)
		}
	}
	if err := f.s.SetJob(ctx, old[0].ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetJob baris terhapus = %v", err)
	}
}

func TestCompleteStoresTextsAspectsAndAliases(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	names := []string{"Kab. Malang", "Jakarta Uji Prediksi"}
	del := func() { _, _ = f.pool.Exec(ctx, `DELETE FROM daerah_alias WHERE nama_mentah = ANY($1)`, names) }
	del()
	t.Cleanup(del)
	f.activate(t, f.model)
	id := f.ensure(t)[0].ID
	rows := []Row{
		{RowNo: 1, Teks: "Lokasi strategis, harga\x00 murah", Daerah: "Kab. Malang", Tanggal: "2026-01-02", Kind: kind("pos")},
		{RowNo: 2, Teks: "biasa", Daerah: "Jakarta Uji Prediksi", Tanggal: "salah", Kind: kind("neu")},
		{RowNo: 4, Teks: "zzz", Kind: nil},
	}
	for range 2 { // idempoten
		if err := f.s.Complete(ctx, id, rows); err != nil {
			t.Fatal(err)
		}
	}
	r := f.ensure(t)[0]
	if r.Status != StatusDone || r.Total != 3 || r.Pos != 1 || r.Neu != 1 || r.Neg != 0 || r.Skipped != 1 {
		t.Fatalf("run = %+v", r)
	}
	var aspects, version string
	f.scan(t, &aspects, `SELECT string_agg(row_no || ':' || aspek, ',' ORDER BY row_no, aspek) FROM teks_aspek WHERE run_id = $1`, id)
	f.scan(t, &version, `SELECT aspek_version FROM prediction_runs WHERE id = $1`, id)
	if aspects != "1:Akses,1:Harga" || version != parseraspek.Version {
		t.Fatalf("aspek = %q versi %q", aspects, version)
	}
	// View: hanya teks berlabel, dengan daerah hasil alias.
	var got string
	f.scan(t, &got, `SELECT string_agg(row_no || ':' || kind || ':' || COALESCE(daerah_id, '-') || ':' || COALESCE(tanggal::text, '-'), ','
		ORDER BY row_no) FROM v_teks_aktif WHERE user_id = $1`, f.user)
	if got != "1:pos:3507:2026-01-02,2:neu:-:-" {
		t.Fatalf("v_teks_aktif = %q", got)
	}
	// Versi aturan aspek lama dibaca ulang, versi sama tidak.
	f.exec(t, `DELETE FROM teks_aspek WHERE run_id = $1`, id)
	if err := f.s.RebuildAspects(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if f.scan(t, &n, `SELECT count(*) FROM teks_aspek WHERE run_id = $1`, id); n != 0 {
		t.Fatalf("versi sama dibaca ulang: %d", n)
	}
	f.exec(t, `INSERT INTO teks_aspek VALUES ($1, 2, 'Lama')`, id)
	f.exec(t, `UPDATE prediction_runs SET aspek_version = '' WHERE id = $1`, id)
	if err := f.s.RebuildAspects(ctx); err != nil {
		t.Fatal(err)
	}
	if f.scan(t, &n, `SELECT count(*) FROM teks_aspek WHERE run_id = $1 AND aspek IN ('Akses', 'Harga')`, id); n != 2 {
		t.Fatalf("setelah baca ulang: %d", n)
	}
	if f.scan(t, &n, `SELECT count(*) FROM teks_aspek WHERE run_id = $1`, id); n != 2 {
		t.Fatalf("aspek lama tersisa: %d", n)
	}
}

func TestCompleteErrors(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if err := f.s.Complete(ctx, uuid.NewString(), nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("tidak ada = %v", err)
	}
	f.activate(t, f.model)
	id := f.ensure(t)[0].ID
	dup := []Row{{RowNo: 1, Teks: "a", Kind: kind("pos")}, {RowNo: 1, Teks: "b", Kind: kind("neg")}}
	if err := f.s.Complete(ctx, id, dup); !errors.Is(err, ErrBadData) {
		t.Fatalf("baris ganda = %v", err)
	}
	if r := f.ensure(t)[0]; r.Status != StatusRunning || r.Total != 0 {
		t.Fatalf("setelah gagal = %+v", r)
	}
}

func TestForDatasetIncludesModelsTrainedFromIt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.activate(t, f.model) // dilatih dari datasets[0]
	for i, r := range f.ensure(t) {
		if err := f.s.SetJob(ctx, r.ID, []string{"j0", "j1"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []int{2, 1} {
		got, err := f.s.ForDataset(ctx, f.datasets[i])
		if err != nil || len(got) != want {
			t.Fatalf("dataset %d = %+v, %v", i, got, err)
		}
	}
	f.exec(t, `DELETE FROM datasets WHERE id = $1`, f.datasets[0])
	if list, _ := f.s.List(ctx, f.user); len(list) != 0 {
		t.Fatalf("model terhapus, tebakan tersisa = %+v", list)
	}
}

func TestPipeline(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	get := func(owner string) Pipeline {
		t.Helper()
		p, err := f.s.Pipeline(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := get(f.otherUser); p.Datasets != 1 || p.Annotations != 0 || p.Models != 0 || p.ActiveVersion != nil || p.Pending != 0 {
		t.Fatalf("akun lain = %+v", p)
	}
	if p := get(f.user); p.Datasets != 2 || p.Annotations != 1 || p.Models != 1 || p.ActiveVersion != nil ||
		p.Pending != 0 || p.ActivatingVersion != nil {
		t.Fatalf("belum aktif = %+v", p)
	}
	f.exec(t, `UPDATE training_runs SET activation = 'running' WHERE id = $1`, f.model)
	if p := get(f.user); p.ActivatingVersion == nil || *p.ActivatingVersion != 1 {
		t.Fatalf("sedang diaktifkan = %+v", p)
	}
	f.activate(t, f.model)
	// Sebelum baris tebakan dibuat pun dataset sudah dihitung menunggu.
	if p := get(f.user); p.ActiveVersion == nil || *p.ActiveVersion != 1 || len(p.Confusion) != 3 || p.Pending != 2 {
		t.Fatalf("aktif = %+v", p)
	}
	list := f.ensure(t)
	if err := f.s.Complete(ctx, list[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.s.MarkFailed(ctx, list[1].ID, "rusak"); err != nil {
		t.Fatal(err)
	}
	if p := get(f.user); p.Pending != 0 || p.Failed != 1 {
		t.Fatalf("selesai + gagal = %+v", p)
	}
}
