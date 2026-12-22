//go:build integration

package dataset

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
)

// Butuh Postgres jalan (make dev-infra) dan DATABASE_URL. Mengosongkan tabel datasets (dan hasil anotasi) di DB yang dituju: pakai DB test terpisah (sentimen_test), jangan DB dev;
// tabel users tidak dikosongkan (hanya user uji "test-dataset" yang dibuat lalu dihapus).
func newTestStore(t *testing.T) (*Store, *pgxpool.Pool, string) {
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
	if _, err := pool.Exec(ctx, "TRUNCATE datasets CASCADE"); err != nil {
		t.Fatal(err)
	}
	u, err := auth.NewStore(pool).UpsertUser(ctx, auth.Profile{
		Sub: "test-dataset", Email: "test-dataset@example.invalid", Name: "Ani", EmailVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, "TRUNCATE datasets CASCADE")
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", u.ID)
	})
	return NewStore(pool), pool, u.ID
}

func newDataset(userID, name string) NewDataset {
	id := uuid.NewString()
	return NewDataset{
		ID: id, FileName: name, StorageKey: StorageKey(id), SizeBytes: 2048,
		Rows: 120, Skipped: 3, HasRegion: true, HasSource: false, HasDate: true, UploadedBy: userID,
	}
}

func TestStore_CreateGetList(t *testing.T) {
	s, _, userID := newTestStore(t)
	ctx := context.Background()
	first, err := s.Create(ctx, newDataset(userID, "lama.csv"))
	if err != nil {
		t.Fatal(err)
	}
	n := newDataset(userID, "baru.csv")
	second, err := s.Create(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != n.ID || second.FileName != "baru.csv" || second.StorageKey != n.ID+".csv" ||
		second.SizeBytes != 2048 || second.Rows != 120 || second.Skipped != 3 ||
		!second.HasRegion || second.HasSource || !second.HasDate || second.UploadedByName != "Ani" ||
		second.CreatedAt.IsZero() {
		t.Fatalf("Create = %+v", second)
	}
	got, err := s.Get(ctx, userID, first.ID)
	if err != nil || got.FileName != "lama.csv" || got.OwnerID != userID {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	list, err := s.List(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("List urutan salah: %+v", list)
	}
}

func TestStore_NotFound(t *testing.T) {
	s, _, userID := newTestStore(t)
	ctx := context.Background()
	for _, id := range []string{uuid.NewString(), "bukan-uuid"} {
		if _, err := s.Get(ctx, userID, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get(%q) = %v, want ErrNotFound", id, err)
		}
		if err := s.Delete(ctx, userID, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Delete(%q) = %v, want ErrNotFound", id, err)
		}
	}
}

func TestStore_Delete(t *testing.T) {
	s, _, userID := newTestStore(t)
	ctx := context.Background()
	d, err := s.Create(ctx, newDataset(userID, "hapus.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, userID, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, userID, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get setelah hapus = %v, want ErrNotFound", err)
	}
}

// Dataset ikut terhapus bersama akun pemiliknya.
func TestStore_OwnerDeletedCascades(t *testing.T) {
	s, pool, userID := newTestStore(t)
	ctx := context.Background()
	if _, err := s.Create(ctx, newDataset(userID, "yatim.csv")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM datasets`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("datasets = %d, %v", n, err)
	}
}

func TestDatasetsPerOwner(t *testing.T) {
	s, pool, a := newTestStore(t)
	ctx := context.Background()
	ub, err := auth.NewStore(pool).UpsertUser(ctx, auth.Profile{
		Sub: "test-dataset-b", Email: "test-dataset-b@example.invalid", Name: "Budi", EmailVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", ub.ID) })
	d, err := s.Create(ctx, newDataset(a, "milik-a.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(ctx, ub.ID); err != nil || len(list) != 0 {
		t.Fatalf("List(B) = %+v, %v", list, err)
	}
	if _, err := s.Get(ctx, ub.ID, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(B) = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, ub.ID, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete(B) = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, a, d.ID); err != nil {
		t.Fatalf("Get(A) setelah B mencoba hapus = %v", err)
	}
}
