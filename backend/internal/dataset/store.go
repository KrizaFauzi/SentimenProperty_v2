package dataset

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store menyimpan metadata dataset di PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore membuat Store di atas connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const selectDataset = `
	SELECT d.id::text, d.file_name, d.storage_key, d.size_bytes, d.rows, d.skipped,
		d.has_region, d.has_source, d.has_date, d.uploaded_by::text, COALESCE(u.name, ''), d.created_at
	FROM datasets d LEFT JOIN users u ON u.id = d.uploaded_by`

func scanDataset(row pgx.Row) (Dataset, error) {
	var d Dataset
	err := row.Scan(&d.ID, &d.FileName, &d.StorageKey, &d.SizeBytes, &d.Rows, &d.Skipped,
		&d.HasRegion, &d.HasSource, &d.HasDate, &d.OwnerID, &d.UploadedByName, &d.CreatedAt)
	return d, err
}

// notFound: tidak ada baris, atau id bukan uuid (22P02).
func notFound(err error) bool {
	var pg *pgconn.PgError
	return errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pg) && pg.Code == "22P02")
}

// Create menyimpan dataset baru dan mengembalikannya (dengan nama pengunggah) dalam satu pernyataan, jadi tidak
// ada keadaan "baris sudah tersimpan tapi dilaporkan gagal" (handler menghapus file bila Create gagal).
func (s *Store) Create(ctx context.Context, n NewDataset) (Dataset, error) {
	d, err := scanDataset(s.pool.QueryRow(ctx, `
		WITH d AS (
			INSERT INTO datasets (id, file_name, storage_key, size_bytes, rows, skipped,
				has_region, has_source, has_date, uploaded_by)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::uuid)
			RETURNING *
		)
		SELECT d.id::text, d.file_name, d.storage_key, d.size_bytes, d.rows, d.skipped,
			d.has_region, d.has_source, d.has_date, d.uploaded_by::text, COALESCE(u.name, ''), d.created_at
		FROM d LEFT JOIN users u ON u.id = d.uploaded_by`,
		n.ID, n.FileName, n.StorageKey, n.SizeBytes, n.Rows, n.Skipped,
		n.HasRegion, n.HasSource, n.HasDate, n.UploadedBy,
	))
	if err != nil {
		return Dataset{}, fmt.Errorf("create dataset: %w", err)
	}
	return d, nil
}

// List mengembalikan dataset milik owner, terbaru dulu.
func (s *Store) List(ctx context.Context, owner string) ([]Dataset, error) {
	rows, err := s.pool.Query(ctx, selectDataset+` WHERE d.uploaded_by = $1 ORDER BY d.created_at DESC, d.id`, owner)
	if err != nil {
		return nil, fmt.Errorf("list datasets: %w", err)
	}
	defer rows.Close()
	out := []Dataset{}
	for rows.Next() {
		d, err := scanDataset(rows)
		if err != nil {
			return nil, fmt.Errorf("scan dataset: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Get membaca satu dataset milik owner; ErrNotFound bila tidak ada atau milik akun lain.
func (s *Store) Get(ctx context.Context, owner, id string) (Dataset, error) {
	d, err := scanDataset(s.pool.QueryRow(ctx, selectDataset+` WHERE d.id = $1 AND d.uploaded_by = $2`, id, owner))
	if notFound(err) {
		return Dataset{}, ErrNotFound
	}
	if err != nil {
		return Dataset{}, fmt.Errorf("get dataset: %w", err)
	}
	return d, nil
}

// Delete menghapus baris dataset milik owner; ErrNotFound bila tidak ada atau milik akun lain.
func (s *Store) Delete(ctx context.Context, owner, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM datasets WHERE id = $1 AND uploaded_by = $2`, id, owner)
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete dataset: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
