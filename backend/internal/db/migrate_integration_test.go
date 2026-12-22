//go:build integration

package db

import (
	"context"
	"io/fs"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Test migrasi 00010 (pemilik per akun). Butuh DATABASE_URL ke DB test terpisah sentimen_test: test ini
// menurunkan skema ke versi 9, mengosongkan tabel domain (dan users), lalu menaikkannya lagi.
func migrationEnv(t *testing.T) (*pgxpool.Pool, *goose.Provider) {
	t.Helper()
	ctx := context.Background()
	pool, err := Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var name string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "sentimen_test" {
		t.Skipf("butuh DB sentimen_test, bukan %q", name)
	}
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = sqlDB.Close() })
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := p.Up(ctx); err != nil {
			t.Errorf("migrate up: %v", err)
		}
		_, _ = pool.Exec(ctx, `TRUNCATE datasets, model_anotator, model_files CASCADE`)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email LIKE 'mig-%@example.invalid'`)
	})
	return pool, p
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func scalar(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var v string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func insertUser(t *testing.T, pool *pgxpool.Pool, key, createdAt string) string {
	t.Helper()
	return scalar(t, pool, `
		INSERT INTO users (google_sub, email, name, email_verified_at, created_at)
		VALUES ($1, $2, $1, now(), $3::timestamptz) RETURNING id::text`,
		"mig-"+key, "mig-"+key+"@example.invalid", createdAt)
}

const insertDataset = `
	INSERT INTO datasets (id, file_name, storage_key, size_bytes, rows, has_region, has_source, has_date)
	VALUES (gen_random_uuid(), 'a.csv', 'a.csv', 1, 1, false, false, false) RETURNING id::text`

const insertModel = `
	INSERT INTO model_anotator (repo, revision, pipeline_tag, labels, weights_format, size_bytes, file_count,
		storage_key, status, job_id, downloaded_at)
	VALUES ('o/m', 'r1', 'text-classification', '{"0": "positive"}', 'safetensors', 10, 3,
		'annotators/o/m/r1/', 'ready', 'job1', now()) RETURNING id::text`

func TestMigration10Backfill(t *testing.T) {
	pool, p := migrationEnv(t)
	ctx := context.Background()
	exec(t, pool, `TRUNCATE datasets, model_anotator CASCADE`)
	oldID := insertUser(t, pool, "old", "1990-01-01")
	newID := insertUser(t, pool, "new", "2026-12-21")
	datasetID := scalar(t, pool, insertDataset)
	modelID := scalar(t, pool, insertModel)
	runID := scalar(t, pool, `
		INSERT INTO annotation_runs (dataset_id, model_id, model_repo, model_revision, number, label_map, status,
			created_by)
		VALUES ($1, $2, 'o/m', 'r1', 1, '{}', 'done', $3) RETURNING id::text`, datasetID, modelID, newID)
	exec(t, pool, `
		INSERT INTO training_runs (dataset_id, annotation_run_id, algorithm, library, preprocess, status, version)
		VALUES ($1, $2, 'svm', 'sastrawi', '{}', 'done', 1)`, datasetID, runID)

	if _, err := p.UpTo(ctx, 10); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ sql, want string }{
		{`SELECT uploaded_by::text FROM datasets`, oldID},
		{`SELECT created_by::text FROM annotation_runs`, oldID},
		{`SELECT created_by::text FROM training_runs`, oldID},
		{`SELECT added_by::text FROM model_anotator`, oldID},
		{`SELECT f.storage_key || '|' || f.status || '|' || f.job_id || '|' || f.file_count
			FROM model_anotator m JOIN model_files f ON f.id = m.file_id`, "annotators/o/m/r1/|ready|job1|3"},
		{`SELECT m.repo || '|' || f.repo || '|' || f.revision FROM model_anotator m JOIN model_files f ON f.id = m.file_id`,
			"o/m|o/m|r1"},
		{`SELECT model_id::text FROM annotation_runs`, modelID},
	} {
		if got := scalar(t, pool, c.sql); got != c.want {
			t.Errorf("%s = %q, mau %q", c.sql, got, c.want)
		}
	}
	// Pemilik wajib diisi.
	if _, err := pool.Exec(ctx, insertDataset); err == nil {
		t.Error("dataset tanpa pemilik diterima")
	}
}

func TestMigration10DropsOrphans(t *testing.T) {
	pool, p := migrationEnv(t)
	ctx := context.Background()
	exec(t, pool, `TRUNCATE users, datasets, model_anotator CASCADE`)
	scalar(t, pool, insertDataset)
	scalar(t, pool, insertModel)

	if _, err := p.UpTo(ctx, 10); err != nil {
		t.Fatal(err)
	}

	for _, sql := range []string{
		`SELECT count(*)::text FROM datasets`,
		`SELECT count(*)::text FROM model_anotator`,
		`SELECT count(*)::text FROM model_files`,
	} {
		if got := scalar(t, pool, sql); got != "0" {
			t.Errorf("%s = %s, mau 0", sql, got)
		}
	}
}
