package prediction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/parseraspek"
)

// Store menyimpan tebakan model di PostgreSQL.
type Store struct {
	pool    *pgxpool.Pool
	aliases AliasResolver
}

// NewStore membuat Store di atas connection pool. aliases nil = daerah_alias tidak diisi saat impor.
func NewStore(pool *pgxpool.Pool, aliases AliasResolver) *Store {
	return &Store{pool: pool, aliases: aliases}
}

const selectRun = `
	SELECT p.id::text, p.training_id::text, p.dataset_id::text, d.storage_key, p.status, p.error, p.job_id, p.total,
		p.pos, p.neu, p.neg, p.skipped, t.is_active
	FROM prediction_runs p
	JOIN datasets d ON d.id = p.dataset_id
	JOIN training_runs t ON t.id = p.training_id`

func (s *Store) list(ctx context.Context, what, sql string, args ...any) ([]Run, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Run, error) {
		var r Run
		err := row.Scan(&r.ID, &r.TrainingID, &r.DatasetID, &r.DatasetKey, &r.Status, &r.Error, &r.JobID, &r.Total,
			&r.Pos, &r.Neu, &r.Neg, &r.Skipped, &r.Active)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// notFound: tidak ada baris, atau id bukan uuid (22P02).
func notFound(err error) bool {
	var pg *pgconn.PgError
	return errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pg) && pg.Code == "22P02")
}

// badData: Postgres menolak isinya (kelas 22 data exception, 23 integrity violation).
func badData(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23"))
}

func (s *Store) stale(ctx context.Context, what, sql string, args ...any) ([]Stale, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Stale])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// Prune menghapus tebakan model yang tidak aktif dan tidak sedang diaktifkan. Mengembalikan yang job-nya masih
// tercatat berjalan.
func (s *Store) Prune(ctx context.Context) ([]Stale, error) {
	return s.stale(ctx, "prune predictions", `
		WITH gone AS (
			DELETE FROM prediction_runs p USING training_runs t
			WHERE t.id = p.training_id AND NOT t.is_active AND t.activation <> 'running'
			RETURNING p.id, p.status, p.job_id
		)
		SELECT id::text, job_id FROM gone WHERE status = 'running' AND job_id <> ''`)
}

// Ensure membuat baris running untuk setiap pasangan (model aktif / sedang diaktifkan, dataset akunnya) yang
// belum punya. Dataset yang baru diunggah dan model yang baru diaktifkan sama-sama tertangkap di sini.
func (s *Store) Ensure(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO prediction_runs (training_id, dataset_id)
		SELECT t.id, d.id FROM training_runs t JOIN datasets d ON d.uploaded_by = t.created_by
		WHERE t.is_active OR t.activation = 'running'
		ORDER BY d.created_at, d.id
		ON CONFLICT (training_id, dataset_id) DO NOTHING`); err != nil {
		return fmt.Errorf("ensure predictions: %w", err)
	}
	return nil
}

// Running mengembalikan semua tebakan yang berjalan di seluruh sistem, terlama dulu.
func (s *Store) Running(ctx context.Context) ([]Run, error) {
	return s.list(ctx, "running predictions", selectRun+` WHERE p.status = 'running' ORDER BY p.created_at, d.created_at, p.id`)
}

// List mengembalikan tebakan semua dataset milik owner (model aktif dan yang sedang diaktifkan).
func (s *Store) List(ctx context.Context, owner string) ([]Run, error) {
	return s.list(ctx, "list predictions", selectRun+` WHERE t.created_by = $1 ORDER BY p.created_at, d.created_at, p.id`, owner)
}

// SetJob mencatat job predict_dataset; jobID kosong = antrekan ulang pada putaran berikutnya. ErrNotFound bila
// barisnya sudah dihapus atau tidak running lagi.
func (s *Store) SetJob(ctx context.Context, id, jobID string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE prediction_runs SET job_id = $2 WHERE id = $1 AND status = 'running'`, id, jobID)
	if err != nil {
		return fmt.Errorf("set prediction job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkFailed menandai tebakan gagal, hanya bila masih running.
func (s *Store) MarkFailed(ctx context.Context, id, msg string) error {
	if _, err := s.pool.Exec(ctx, `
		UPDATE prediction_runs SET status = 'failed', error = $2, finished_at = now()
		WHERE id = $1 AND status = 'running'`, id, msg); err != nil {
		return fmt.Errorf("mark prediction failed: %w", err)
	}
	return nil
}

// ForDataset mengembalikan tebakan berjalan yang ikut terhapus bila dataset ini dihapus: tebakan atas dataset
// ini, dan tebakan oleh model yang dilatih darinya. Tidak memeriksa pemilik: pemanggil membaca datasetnya dulu.
func (s *Store) ForDataset(ctx context.Context, datasetID string) ([]Stale, error) {
	return s.stale(ctx, "predictions for dataset", `
		SELECT p.id::text, p.job_id FROM prediction_runs p JOIN training_runs t ON t.id = p.training_id
		WHERE p.status = 'running' AND p.job_id <> '' AND (p.dataset_id = $1 OR t.dataset_id = $1)`, datasetID)
}

// Complete mengimpor baris hasil worker (teks, aspek, nama daerah) dan menandai tebakan selesai. Idempoten: yang
// sudah tidak running dilewati.
func (s *Store) Complete(ctx context.Context, id string, rows []Row) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM prediction_runs WHERE id = $1 FOR UPDATE`, id).
			Scan(&status); err != nil {
			return err
		}
		if status != StatusRunning {
			return nil
		}
		var pos, neu, neg, skipped int
		data := make([][]any, 0, len(rows))
		texts := make([]aspectText, 0, len(rows))
		for _, r := range rows {
			texts = append(texts, aspectText{r.RowNo, r.Teks})
			switch {
			case r.Kind == nil:
				skipped++
			case *r.Kind == "pos":
				pos++
			case *r.Kind == "neu":
				neu++
			default:
				neg++
			}
			var tanggal *time.Time
			if t, err := time.Parse(time.DateOnly, r.Tanggal); err == nil {
				tanggal = &t
			}
			data = append(data, []any{id, r.RowNo, noNul(r.Teks), noNul(r.Daerah), noNul(r.Sumber), tanggal, r.Kind})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"prediction_texts"},
			[]string{"run_id", "row_no", "teks", "daerah", "sumber", "tanggal", "kind"},
			pgx.CopyFromRows(data)); err != nil {
			return err
		}
		if err := writeAspects(ctx, tx, id, texts); err != nil {
			return err
		}
		if s.aliases != nil {
			if names, ids := aliasRows(rows, s.aliases); len(names) > 0 {
				if _, err := tx.Exec(ctx, `
					INSERT INTO daerah_alias (nama_mentah, daerah_id) SELECT * FROM unnest($1::text[], $2::text[])
					ON CONFLICT DO NOTHING`, names, ids); err != nil {
					return err
				}
			}
		}
		_, err := tx.Exec(ctx, `
			UPDATE prediction_runs SET status = 'done', error = '', total = $2, pos = $3, neu = $4, neg = $5,
				skipped = $6, finished_at = now()
			WHERE id = $1`, id, len(rows), pos, neu, neg, skipped)
		return err
	})
	switch {
	case notFound(err):
		return ErrNotFound
	case badData(err):
		return fmt.Errorf("complete prediction: %w: %v", ErrBadData, err)
	case err != nil:
		return fmt.Errorf("complete prediction: %w", err)
	}
	return nil
}

// writeAspects menulis aspek satu hasil dan mencatat versi aturannya di prediction_runs.
func writeAspects(ctx context.Context, tx pgx.Tx, runID string, texts []aspectText) error {
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"teks_aspek"}, []string{"run_id", "row_no", "aspek"},
		pgx.CopyFromRows(aspectRows(runID, texts))); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE prediction_runs SET aspek_version = $2 WHERE id = $1`, runID, parseraspek.Version)
	return err
}

// RebuildAspects membaca ulang aspek semua tebakan selesai yang dibaca dengan versi aturan lain. Satu transaksi
// per hasil: bila terputus, sisanya dilanjutkan saat backend start berikutnya.
func (s *Store) RebuildAspects(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text FROM prediction_runs WHERE status = 'done' AND aspek_version <> $1 ORDER BY created_at`,
		parseraspek.Version)
	if err != nil {
		return fmt.Errorf("rebuild aspects: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("rebuild aspects: %w", err)
	}
	for _, id := range ids {
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT row_no, teks FROM prediction_texts WHERE run_id = $1`, id)
			if err != nil {
				return err
			}
			texts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[aspectText])
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM teks_aspek WHERE run_id = $1`, id); err != nil {
				return err
			}
			return writeAspects(ctx, tx, id, texts)
		}); err != nil {
			return fmt.Errorf("rebuild aspects %s: %w", id, err)
		}
	}
	return nil
}

// Pipeline adalah posisi akun di alur unggah → anotasi → training → model aktif, untuk arahan dashboard.
type Pipeline struct {
	Datasets, Annotations, Models int
	// ActiveVersion nil = belum ada model aktif; Confusion milik model itu.
	ActiveVersion *int
	Confusion     [][]int
	// Tebakan model aktif: dataset yang belum selesai dan yang gagal.
	Pending, Failed int
	// ActivatingVersion nil = tidak ada model yang sedang diaktifkan.
	ActivatingVersion *int
}

// Pipeline menghitung posisi akun owner.
func (s *Store) Pipeline(ctx context.Context, owner string) (Pipeline, error) {
	var p Pipeline
	var conf []byte
	err := s.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM datasets WHERE uploaded_by = $1),
			(SELECT count(*) FROM annotation_runs WHERE created_by = $1 AND status = 'done'),
			(SELECT count(*) FROM training_runs WHERE created_by = $1 AND status = 'done'),
			a.version, a.confusion,
			(SELECT count(*) FROM datasets d WHERE d.uploaded_by = $1 AND a.id IS NOT NULL AND NOT EXISTS (
				SELECT 1 FROM prediction_runs p
				WHERE p.training_id = a.id AND p.dataset_id = d.id AND p.status <> 'running')),
			(SELECT count(*) FROM prediction_runs p WHERE p.training_id = a.id AND p.status = 'failed'),
			(SELECT version FROM training_runs WHERE created_by = $1 AND activation = 'running')
		FROM (SELECT 1) one LEFT JOIN training_runs a ON a.created_by = $1 AND a.is_active`, owner).
		Scan(&p.Datasets, &p.Annotations, &p.Models, &p.ActiveVersion, &conf, &p.Pending, &p.Failed, &p.ActivatingVersion)
	if err != nil {
		return Pipeline{}, fmt.Errorf("pipeline: %w", err)
	}
	if conf != nil {
		if err := json.Unmarshal(conf, &p.Confusion); err != nil {
			return Pipeline{}, fmt.Errorf("pipeline confusion: %w", err)
		}
	}
	return p, nil
}
