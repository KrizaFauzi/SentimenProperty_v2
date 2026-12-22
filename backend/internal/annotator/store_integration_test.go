//go:build integration

package annotator

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
)

// Butuh Postgres jalan (make dev-infra) dan DATABASE_URL. Mengosongkan tabel model_files dan model_anotator (dan
// hasil anotasi) di DB yang dituju: pakai DB test terpisah (sentimen_test), jangan DB dev; tabel users tidak
// dikosongkan (hanya user uji "test-annotator-a/b" yang dibuat lalu dihapus).
func newTestStore(t *testing.T) (s *Store, pool *pgxpool.Pool, a, b string) {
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
	if _, err := pool.Exec(ctx, "TRUNCATE model_files, model_anotator CASCADE"); err != nil {
		t.Fatal(err)
	}
	users := auth.NewStore(pool)
	ua, err := users.UpsertUser(ctx, auth.Profile{
		Sub: "test-annotator-a", Email: "test-annotator-a@example.invalid", Name: "Ani", EmailVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ub, err := users.UpsertUser(ctx, auth.Profile{
		Sub: "test-annotator-b", Email: "test-annotator-b@example.invalid", Name: "Budi", EmailVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, "TRUNCATE model_files, model_anotator CASCADE")
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = ANY($1)", []string{ua.ID, ub.ID})
	})
	return NewStore(pool), pool, ua.ID, ub.ID
}

func newModel(repo string) NewModel {
	return NewModel{
		Repo: repo, Revision: "abc", PipelineTag: "text-classification", ModelType: "roberta",
		License: "mit", WeightsFormat: "safetensors", Labels: map[string]string{"1": "neg", "0": "pos"},
		SizeBytes: 1000,
	}
}

// addReady menambah model baru milik owner dan menandai filenya siap.
func addReady(t *testing.T, s *Store, owner, repo string) Model {
	t.Helper()
	ctx := context.Background()
	m, download, err := s.AddNew(ctx, owner, newModel(repo))
	if err != nil || !download {
		t.Fatalf("AddNew = %+v, %v, %v", m, download, err)
	}
	if err := s.SetFileJob(ctx, m.FileID, "job1"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFileReady(ctx, m.FileID, 10, 3, time.Now()); err != nil {
		t.Fatal(err)
	}
	return m
}

func count(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStore_AddNewAndList(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	created, download, err := s.AddNew(ctx, a, newModel("w11wo/a"))
	if err != nil || !download {
		t.Fatalf("AddNew = %v, %v", download, err)
	}
	list, err := s.List(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
	m := list[0]
	if m.ID != created.ID || m.OwnerID != a || m.FileID == "" || m.Status != StatusDownloading || m.JobID != "" ||
		m.AddedByName != "Ani" {
		t.Fatalf("model = %+v", m)
	}
	want := []Label{{ID: 0, Name: "pos"}, {ID: 1, Name: "neg"}}
	if !reflect.DeepEqual(m.Labels, want) {
		t.Fatalf("labels = %+v, want %+v", m.Labels, want)
	}
	if m.Repo != "w11wo/a" || m.Revision != "abc" || m.SizeBytes != 1000 || m.StorageKey != "annotators/w11wo/a/abc/" {
		t.Fatalf("model = %+v", m)
	}
	if list, _ := s.List(ctx, b); len(list) != 0 {
		t.Fatalf("list B = %+v", list)
	}
}

func TestStore_FileStatus(t *testing.T) {
	s, _, a, _ := newTestStore(t)
	ctx := context.Background()
	m, _, err := s.AddNew(ctx, a, newModel("w11wo/a"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	if err := s.MarkFileReady(ctx, m.FileID, 10, 3, at); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, a, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusReady || got.SizeBytes != 10 || got.FileCount != 3 || got.DownloadedAt == nil || !got.DownloadedAt.Equal(at) {
		t.Fatalf("ready = %+v", got)
	}
	if err := s.MarkFileFailed(ctx, m.FileID, "x"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Get(ctx, a, m.ID); got.Status != StatusFailed || got.Error != "x" {
		t.Fatalf("failed = %+v", got)
	}
	if err := s.SetFileJob(ctx, m.FileID, "j2"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Get(ctx, a, m.ID); got.Status != StatusDownloading || got.Error != "" || got.JobID != "j2" {
		t.Fatalf("set job = %+v", got)
	}
	if err := s.SetLabelMap(ctx, m.ID, map[string]string{"pos": "pos"}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Get(ctx, a, m.ID); got.LabelMap["pos"] != "pos" {
		t.Fatalf("label map = %+v", got.LabelMap)
	}
}

func TestStore_GetNotFound(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	if _, err := s.Get(ctx, a, "bukan-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(bukan-uuid) = %v", err)
	}
	if _, err := s.Get(ctx, a, "4b7c2f9e-1d55-4c8e-9a51-2a5e8c1f0d11"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(acak) = %v", err)
	}
	m := addReady(t, s, a, "w11wo/a")
	if _, err := s.Get(ctx, b, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(B, milik A) = %v", err)
	}
}

func TestAddExistingSharesReadyFile(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	ma := addReady(t, s, a, "w11wo/a")
	mb, ok, err := s.AddExisting(ctx, b, "w11wo/a")
	if err != nil || !ok {
		t.Fatalf("AddExisting = %v, %v", ok, err)
	}
	if mb.Status != StatusReady || mb.FileID != ma.FileID || mb.StorageKey != ma.StorageKey || mb.ID == ma.ID ||
		mb.OwnerID != b || mb.AddedByName != "Budi" {
		t.Fatalf("model B = %+v (A = %+v)", mb, ma)
	}
	if list, _ := s.List(ctx, b); len(list) != 1 || list[0].ID != mb.ID {
		t.Fatalf("list B = %+v", list)
	}
	if _, err := s.Get(ctx, b, ma.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(B, milik A) = %v", err)
	}
}

func TestAddExistingIgnoresCase(t *testing.T) {
	s, _, a, b := newTestStore(t)
	addReady(t, s, a, "Org/Model")
	if _, ok, err := s.AddExisting(context.Background(), b, "org/model"); err != nil || !ok {
		t.Fatalf("AddExisting = %v, %v", ok, err)
	}
}

func TestAddExistingJoinsDownloading(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	ma, _, err := s.AddNew(ctx, a, newModel("w11wo/a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetFileJob(ctx, ma.FileID, "job1"); err != nil {
		t.Fatal(err)
	}
	mb, ok, err := s.AddExisting(ctx, b, "w11wo/a")
	if err != nil || !ok || mb.Status != StatusDownloading || mb.JobID != "job1" || mb.FileID != ma.FileID {
		t.Fatalf("AddExisting = %+v, %v, %v", mb, ok, err)
	}
}

func TestAddExistingNothingUsable(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	if _, ok, err := s.AddExisting(ctx, b, "w11wo/a"); err != nil || ok {
		t.Fatalf("tanpa file = %v, %v", ok, err)
	}
	ma, _, err := s.AddNew(ctx, a, newModel("w11wo/a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFileFailed(ctx, ma.FileID, "x"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.AddExisting(ctx, b, "w11wo/a"); err != nil || ok {
		t.Fatalf("file gagal = %v, %v", ok, err)
	}
	if list, _ := s.List(ctx, b); len(list) != 0 {
		t.Fatalf("list B = %+v", list)
	}
}

func TestAddNewReusesFailedRevision(t *testing.T) {
	s, pool, a, b := newTestStore(t)
	ctx := context.Background()
	ma, _, err := s.AddNew(ctx, a, newModel("w11wo/a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetFileJob(ctx, ma.FileID, "job1"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFileFailed(ctx, ma.FileID, "x"); err != nil {
		t.Fatal(err)
	}
	mb, download, err := s.AddNew(ctx, b, newModel("W11WO/a"))
	if err != nil || !download || mb.FileID != ma.FileID {
		t.Fatalf("AddNew B = %+v, %v, %v", mb, download, err)
	}
	got, _ := s.Get(ctx, a, ma.ID)
	if got.Status != StatusDownloading || got.Error != "" || got.JobID != "" {
		t.Fatalf("A = %+v", got)
	}
	if n := count(t, pool, `SELECT count(*) FROM model_files`); n != 1 {
		t.Fatalf("model_files = %d", n)
	}
}

func TestAddNewJoinsExisting(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ma := addReady(t, s, a, "w11wo/a")
	mb, download, err := s.AddNew(context.Background(), b, newModel("w11wo/a"))
	if err != nil || download || mb.FileID != ma.FileID || mb.Status != StatusReady {
		t.Fatalf("AddNew B = %+v, %v, %v", mb, download, err)
	}
}

func TestDuplicatePerOwner(t *testing.T) {
	s, _, a, _ := newTestStore(t)
	ctx := context.Background()
	if _, _, err := s.AddNew(ctx, a, newModel("Org/M")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddNew(ctx, a, newModel("org/m")); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("AddNew = %v, mau ErrDuplicate", err)
	}
	if _, _, err := s.AddExisting(ctx, a, "org/m"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("AddExisting = %v, mau ErrDuplicate", err)
	}
}

func TestRemoveSharedFile(t *testing.T) {
	s, pool, a, b := newTestStore(t)
	ctx := context.Background()
	ma := addReady(t, s, a, "w11wo/a")
	mb, _, err := s.AddExisting(ctx, b, "w11wo/a")
	if err != nil {
		t.Fatal(err)
	}
	var deleted []string
	del := func(_ context.Context, key string) error {
		deleted = append(deleted, key)
		return nil
	}
	if err := s.Remove(ctx, a, ma.ID, del); err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 0 {
		t.Fatalf("file dihapus selagi dirujuk B: %v", deleted)
	}
	if got, err := s.Get(ctx, b, mb.ID); err != nil || got.Status != StatusReady {
		t.Fatalf("B = %+v, %v", got, err)
	}
	if err := s.Remove(ctx, b, mb.ID, del); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(deleted, []string{"annotators/w11wo/a/abc/"}) {
		t.Fatalf("deleted = %v", deleted)
	}
	if n := count(t, pool, `SELECT count(*) FROM model_files`); n != 0 {
		t.Fatalf("model_files = %d", n)
	}
	if err := s.Remove(ctx, b, mb.ID, del); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Remove kedua = %v", err)
	}
}

func TestRemoveGuards(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	called := 0
	del := func(context.Context, string) error {
		called++
		return nil
	}
	downloading, _, err := s.AddNew(ctx, a, newModel("w11wo/dl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, a, downloading.ID, del); !errors.Is(err, ErrDownloading) || called != 0 {
		t.Fatalf("Remove downloading = %v, called %d", err, called)
	}
	ready := addReady(t, s, a, "w11wo/a")
	boom := errors.New("s3 mati")
	if err := s.Remove(ctx, a, ready.ID, func(context.Context, string) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("Remove galat file = %v", err)
	}
	if _, err := s.Get(ctx, a, ready.ID); err != nil {
		t.Fatalf("baris A hilang setelah galat file: %v", err)
	}
	if err := s.Remove(ctx, b, ready.ID, del); !errors.Is(err, ErrNotFound) || called != 0 {
		t.Fatalf("Remove(B, milik A) = %v, called %d", err, called)
	}
	if err := s.Remove(ctx, a, "bukan-uuid", del); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Remove(bukan-uuid) = %v", err)
	}
}

func TestClaimRetrySharedFile(t *testing.T) {
	s, _, a, b := newTestStore(t)
	ctx := context.Background()
	ma := addReady(t, s, a, "w11wo/a")
	mb, _, err := s.AddExisting(ctx, b, "w11wo/a")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFileFailed(ctx, ma.FileID, "x"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ClaimRetry(ctx, mb.FileID); err != nil || !ok {
		t.Fatalf("ClaimRetry = %v, %v", ok, err)
	}
	if ok, err := s.ClaimRetry(ctx, mb.FileID); err != nil || ok {
		t.Fatalf("ClaimRetry kedua = %v, %v", ok, err)
	}
	for _, m := range []struct{ owner, id string }{{a, ma.ID}, {b, mb.ID}} {
		if got, _ := s.Get(ctx, m.owner, m.id); got.Status != StatusDownloading || got.Error != "" {
			t.Fatalf("model = %+v", got)
		}
	}
}

func TestAddNewConcurrent(t *testing.T) {
	s, pool, a, b := newTestStore(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make([]bool, 2)
	errs := make([]error, 2)
	for i, owner := range []string{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i], errs[i] = s.AddNew(ctx, owner, newModel("w11wo/a"))
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("errs = %v", errs)
	}
	if results[0] == results[1] {
		t.Fatalf("download = %v, mau tepat satu true", results)
	}
	if n := count(t, pool, `SELECT count(*) FROM model_files`); n != 1 {
		t.Fatalf("model_files = %d", n)
	}
}
