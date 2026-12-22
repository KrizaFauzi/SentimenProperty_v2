//go:build integration

package annotation

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
)

// Butuh Postgres jalan (make dev-infra) dan DATABASE_URL ke DB test terpisah (sentimen_test). Test ini tidak
// mengosongkan tabel: setiap test membuat dataset, model, dan user sendiri lalu menghapusnya. Hasil running
// milik data lain di DB yang sama membuat Create → ErrBusy, jadi jangan arahkan ke DB dev.

type fixture struct {
	s                *Store
	pool             *pgxpool.Pool
	datasetID, model string
	otherDataset     string
	userID           string
	otherUser        string // akun kedua tanpa data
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
	f := fixture{s: NewStore(pool), pool: pool, datasetID: uuid.NewString(), otherDataset: uuid.NewString()}
	for _, id := range []*string{&f.userID, &f.otherUser} {
		sub := "test-annotation-" + uuid.NewString()
		if err := pool.QueryRow(ctx, `INSERT INTO users (google_sub, email, name)
			VALUES ($1::text, $1::text || '@example.invalid', 'Ani') RETURNING id::text`, sub).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{f.datasetID, f.otherDataset} {
		if _, err := pool.Exec(ctx, `INSERT INTO datasets (id, file_name, storage_key, size_bytes, rows, has_region,
			has_source, has_date, uploaded_by) VALUES ($1::uuid, 'd.csv', $1::text || '.csv', 10, 3, true, true, true, $2)`,
			id, f.userID); err != nil {
			t.Fatal(err)
		}
	}
	repo := "test/" + uuid.NewString()
	var fileID string
	if err := pool.QueryRow(ctx, `INSERT INTO model_files (repo, revision, pipeline_tag, labels, weights_format,
		size_bytes, storage_key, status) VALUES ($1, 'rev', 'text-classification',
		'{"0":"POSITIVE","1":"NEUTRAL","2":"NEGATIVE"}', 'safetensors', 1, 'annotators/' || $1 || '/rev/', 'ready')
		RETURNING id::text`, repo).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO model_anotator (repo, added_by, file_id) VALUES ($1, $2, $3)
		RETURNING id::text`, repo, f.userID, fileID).Scan(&f.model); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM datasets WHERE id = ANY($1)`, []string{f.datasetID, f.otherDataset})
		_, _ = pool.Exec(ctx, `DELETE FROM model_anotator WHERE id = $1`, f.model)
		_, _ = pool.Exec(ctx, `DELETE FROM model_files WHERE id = $1`, fileID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{f.userID, f.otherUser})
	})
	return f
}

var labelMap = LabelMap{"POSITIVE": "pos", "NEUTRAL": "neu", "NEGATIVE": "ignore"}

func (f fixture) create(t *testing.T, datasetID string) Run {
	t.Helper()
	r, err := f.s.Create(context.Background(), NewRun{
		DatasetID: datasetID, ModelID: f.model, ModelRepo: "o/m", ModelRevision: "rev", LabelMap: labelMap,
		CreatedBy: f.userID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f fixture) done(t *testing.T, datasetID string, rows []ResultRow) Run {
	t.Helper()
	r := f.create(t, datasetID)
	if err := f.s.Complete(context.Background(), r.ID, rows); err != nil {
		t.Fatal(err)
	}
	got, err := f.s.Get(context.Background(), f.userID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

var sample = []ResultRow{
	{RowNo: 1, Teks: "Rumah bagus", Daerah: "Kota Surabaya", Sumber: "Google Maps", Tanggal: "2025-01-02", Label: "POSITIVE", Score: 0.9},
	{RowNo: 2, Teks: "Sering banjir", Daerah: "Kota Surabaya", Sumber: "Google Maps", Tanggal: "2025-01-03", Label: "NEUTRAL", Score: 0.6},
	{RowNo: 4, Teks: "biasa", Label: "NEGATIVE", Score: 0.5},
}

func TestCreate_NumbersPerDatasetAndBusy(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	first := f.create(t, f.datasetID)
	if first.Number != 1 || first.Status != StatusRunning || first.ModelID == nil || *first.ModelID != f.model {
		t.Fatalf("first = %+v", first)
	}
	if _, err := f.s.Create(ctx, NewRun{DatasetID: f.otherDataset, ModelID: f.model, ModelRepo: "o/m",
		ModelRevision: "rev", LabelMap: labelMap}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second while running: err = %v, want ErrBusy", err)
	}
	if err := f.s.MarkFailed(ctx, first.ID, "Model tidak bisa dimuat."); err != nil {
		t.Fatal(err)
	}
	second := f.create(t, f.datasetID)
	if second.Number != 2 {
		t.Fatalf("second number = %d", second.Number)
	}
	other := func() Run {
		_ = f.s.MarkFailed(ctx, second.ID, "x")
		return f.create(t, f.otherDataset)
	}()
	if other.Number != 1 {
		t.Fatalf("other dataset number = %d, want 1", other.Number)
	}
	list, err := f.s.List(ctx, f.userID, f.datasetID)
	if err != nil || len(list) != 2 || list[0].Number != 2 || list[1].Status != StatusFailed || list[1].Error != "Model tidak bisa dimuat." {
		t.Fatalf("list = %+v, %v", list, err)
	}
	_ = f.s.MarkFailed(ctx, other.ID, "x")
}

func TestComplete_StoresTextsAndCounts(t *testing.T) {
	f := newFixture(t)
	r := f.done(t, f.datasetID, sample)
	if r.Status != StatusDone || r.Total != 3 || r.Pos != 1 || r.Neu != 1 || r.Neg != 0 || r.Skipped != 1 || r.FinishedAt == nil {
		t.Fatalf("run = %+v", r)
	}
	page, err := f.s.Texts(context.Background(), r.ID, TextFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("page = %+v", page)
	}
	first := page.Items[0]
	if first.RowNo != 1 || first.Teks != "Rumah bagus" || first.Daerah != "Kota Surabaya" || first.RawLabel != "POSITIVE" ||
		first.Kind == nil || *first.Kind != "pos" || first.Tanggal == nil || first.Tanggal.Format("2006-01-02") != "2025-01-02" {
		t.Fatalf("first = %+v", first)
	}
	if last := page.Items[2]; last.Kind != nil || last.Tanggal != nil {
		t.Fatalf("ignored row = %+v", last)
	}
}

func TestComplete_Idempotent(t *testing.T) {
	f := newFixture(t)
	r := f.create(t, f.datasetID)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f.s.Complete(context.Background(), r.ID, sample)
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("errs = %v", errs)
	}
	page, err := f.s.Texts(context.Background(), r.ID, TextFilter{})
	if err != nil || page.Counts.All != 3 {
		t.Fatalf("page = %+v, %v", page.Counts, err)
	}
}

func TestComplete_InvalidDateBecomesNull(t *testing.T) {
	f := newFixture(t)
	r := f.done(t, f.datasetID, []ResultRow{{RowNo: 1, Teks: "a", Tanggal: "2026-02-30", Label: "POSITIVE", Score: 1}})
	page, err := f.s.Texts(context.Background(), r.ID, TextFilter{})
	if err != nil || len(page.Items) != 1 || page.Items[0].Tanggal != nil {
		t.Fatalf("page = %+v, %v", page, err)
	}
}

// Postgres menolak NUL di kolom text; CSV yang lolos pemeriksa browser boleh memuatnya.
func TestComplete_NulIsStripped(t *testing.T) {
	f := newFixture(t)
	r := f.done(t, f.datasetID, []ResultRow{{RowNo: 1, Teks: "ru\x00mah", Daerah: "Kota\x00 Malang", Sumber: "\x00GM",
		Label: "POSITIVE", Score: 1}})
	page, err := f.s.Texts(context.Background(), r.ID, TextFilter{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	if it := page.Items[0]; it.Teks != "rumah" || it.Daerah != "Kota Malang" || it.Sumber != "GM" {
		t.Fatalf("item = %+v", it)
	}
}

// Isi yang ditolak Postgres (di sini row_no ganda) = ErrBadData, tidak ada teks setengah masuk.
func TestComplete_BadDataIsPermanent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.create(t, f.datasetID)
	rows := []ResultRow{{RowNo: 1, Teks: "a", Label: "POSITIVE", Score: 1}, {RowNo: 1, Teks: "b", Label: "POSITIVE", Score: 1}}
	if err := f.s.Complete(ctx, r.ID, rows); !errors.Is(err, ErrBadData) {
		t.Fatalf("err = %v, want ErrBadData", err)
	}
	var n int
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM annotation_texts WHERE run_id = $1`, r.ID).Scan(&n)
	if got, _ := f.s.Get(ctx, f.userID, r.ID); got.Status != StatusRunning || n != 0 {
		t.Fatalf("status = %s, texts = %d", got.Status, n)
	}
	_ = f.s.MarkFailed(ctx, r.ID, "x")
}

func TestRunning(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, ok, err := f.s.Running(ctx); err != nil || ok {
		t.Fatalf("idle: ok = %v, err = %v", ok, err)
	}
	r := f.create(t, f.otherDataset)
	got, ok, err := f.s.Running(ctx)
	if err != nil || !ok || got.ID != r.ID || got.DatasetID != f.otherDataset {
		t.Fatalf("running = %+v, %v, %v", got, ok, err)
	}
	_ = f.s.MarkFailed(ctx, r.ID, "x")
	if _, ok, _ := f.s.Running(ctx); ok {
		t.Fatal("masih running setelah gagal")
	}
}

func TestComplete_UnknownLabel(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.create(t, f.datasetID)
	rows := append([]ResultRow{}, sample...)
	rows = append(rows, ResultRow{RowNo: 9, Teks: "x", Label: "LABEL_7", Score: 0.4})
	if err := f.s.Complete(ctx, r.ID, rows); !errors.Is(err, ErrLabelMismatch) {
		t.Fatalf("err = %v, want ErrLabelMismatch", err)
	}
	got, _ := f.s.Get(ctx, f.userID, r.ID)
	var n int
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM annotation_texts WHERE run_id = $1`, r.ID).Scan(&n)
	if got.Status != StatusRunning || n != 0 {
		t.Fatalf("status = %s, texts = %d", got.Status, n)
	}
	_ = f.s.MarkFailed(ctx, r.ID, "x")
}

func TestTexts_FilterCountsPaging(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.done(t, f.datasetID, sample)
	page, err := f.s.Texts(ctx, r.ID, TextFilter{Query: "BANJIR"})
	if err != nil || page.Counts != (TextCounts{All: 1, Neu: 1}) || page.Total != 1 {
		t.Fatalf("query page = %+v, %v", page, err)
	}
	page, err = f.s.Texts(ctx, r.ID, TextFilter{Kind: "ignored"})
	if err != nil || page.Total != 1 || page.Items[0].RowNo != 4 || page.Counts.All != 3 {
		t.Fatalf("ignored page = %+v, %v", page, err)
	}
	page, err = f.s.Texts(ctx, r.ID, TextFilter{Offset: 1, Limit: 1})
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].RowNo != 2 {
		t.Fatalf("paged = %+v, %v", page, err)
	}
	if _, err := f.s.Texts(ctx, uuid.NewString(), TextFilter{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing run: err = %v", err)
	}
}

func TestTexts_QueryIsLiteral(t *testing.T) {
	f := newFixture(t)
	r := f.done(t, f.datasetID, []ResultRow{
		{RowNo: 1, Teks: "promo 50% DP", Label: "POSITIVE", Score: 1},
		{RowNo: 2, Teks: "5 DP murah", Label: "POSITIVE", Score: 1},
		{RowNo: 3, Teks: "rumah_baru", Label: "POSITIVE", Score: 1},
	})
	for q, want := range map[string]int{"%": 1, "_": 3, "0%": 1} {
		page, err := f.s.Texts(context.Background(), r.ID, TextFilter{Query: q})
		if err != nil || page.Total != 1 || page.Items[0].RowNo != want {
			t.Fatalf("q=%q page = %+v, %v; want only row %d", q, page, err, want)
		}
	}
}

func TestRunningForDatasetAndModel(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.create(t, f.datasetID)
	if ok, err := f.s.RunningForDataset(ctx, f.datasetID); err != nil || !ok {
		t.Fatalf("dataset running = %v, %v", ok, err)
	}
	if ok, err := f.s.RunningForModel(ctx, f.model); err != nil || !ok {
		t.Fatalf("model running = %v, %v", ok, err)
	}
	if ok, _ := f.s.RunningForDataset(ctx, f.otherDataset); ok {
		t.Fatal("other dataset must not be running")
	}
	_ = f.s.MarkFailed(ctx, r.ID, "x")
	if ok, _ := f.s.RunningForDataset(ctx, f.datasetID); ok {
		t.Fatal("failed run must not count as running")
	}
}

func TestDeleteDatasetCascades(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.done(t, f.datasetID, sample)
	if _, err := f.pool.Exec(ctx, `DELETE FROM datasets WHERE id = $1`, f.datasetID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.userID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get after delete: err = %v", err)
	}
	var n int
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM annotation_texts WHERE run_id = $1`, r.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("texts left = %d", n)
	}
}

func TestDeleteModelKeepsRuns(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.done(t, f.datasetID, sample)
	if _, err := f.pool.Exec(ctx, `DELETE FROM model_anotator WHERE id = $1`, f.model); err != nil {
		t.Fatal(err)
	}
	got, err := f.s.Get(ctx, f.userID, r.ID)
	if err != nil || got.ModelID != nil || got.ModelRepo != "o/m" {
		t.Fatalf("run after model delete = %+v, %v", got, err)
	}
}

func TestRunsPerOwner(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	r := f.done(t, f.datasetID, sample)
	if r.OwnerID != f.userID {
		t.Fatalf("owner = %q, want %q", r.OwnerID, f.userID)
	}
	if list, err := f.s.List(ctx, f.otherUser, f.datasetID); err != nil || len(list) != 0 {
		t.Fatalf("List(B) = %+v, %v", list, err)
	}
	if _, err := f.s.Get(ctx, f.otherUser, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(B) = %v, want ErrNotFound", err)
	}
}
