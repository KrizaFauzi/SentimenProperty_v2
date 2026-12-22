package training

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store menyimpan percobaan training di PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore membuat Store di atas connection pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// lock adalah kunci advisory transaksi: Create, Complete (pemberian versi), dan Activate berjalan satu per satu.
const lock = 7332

const selectRun = `
	SELECT t.id::text, t.dataset_id::text, t.created_by::text, d.file_name, t.annotation_run_id::text, a.number,
		t.algorithm, t.library, t.preprocess, t.status, t.error, t.job_id, t.version, t.train_count, t.test_count,
		t.is_active, t.activation, t.activation_error, t.confusion, t.artifact_key, t.created_at, t.finished_at
	FROM training_runs t
	JOIN datasets d ON d.id = t.dataset_id
	JOIN annotation_runs a ON a.id = t.annotation_run_id`

func scanRun(row pgx.Row) (Run, error) {
	var r Run
	var pre, conf []byte
	err := row.Scan(&r.ID, &r.DatasetID, &r.OwnerID, &r.FileName, &r.AnnotationRunID, &r.AnnotationNumber, &r.Algorithm,
		&r.Library, &pre, &r.Status, &r.Error, &r.JobID, &r.Version, &r.TrainCount, &r.TestCount, &r.IsActive,
		&r.Activation, &r.ActivationError, &conf, &r.ArtifactKey, &r.CreatedAt, &r.FinishedAt)
	if err != nil {
		return Run{}, err
	}
	if err := json.Unmarshal(pre, &r.Preprocess); err != nil {
		return Run{}, fmt.Errorf("preprocess: %w", err)
	}
	if conf != nil {
		if err := json.Unmarshal(conf, &r.Confusion); err != nil {
			return Run{}, fmt.Errorf("confusion: %w", err)
		}
	}
	return r, nil
}

// notFound: tidak ada baris, atau id bukan uuid (22P02).
func notFound(err error) bool {
	var pg *pgconn.PgError
	return errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pg) && pg.Code == "22P02")
}

// Create menyimpan training baru berstatus running. ErrBusy bila ada training lain yang masih running.
func (s *Store) Create(ctx context.Context, n NewRun) (Run, error) {
	pre, err := json.Marshal(n.Preprocess)
	if err != nil {
		return Run{}, err
	}
	var id string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lock); err != nil {
			return err
		}
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM training_runs WHERE status = 'running')`).
			Scan(&busy); err != nil {
			return err
		}
		if busy {
			return ErrBusy
		}
		return tx.QueryRow(ctx, `
			INSERT INTO training_runs (dataset_id, annotation_run_id, algorithm, library, preprocess, status,
				created_by)
			VALUES ($1, $2, $3, $4, $5, 'running', NULLIF($6, '')::uuid)
			RETURNING id::text`,
			n.DatasetID, n.AnnotationRunID, n.Algorithm, n.Library, pre, n.CreatedBy,
		).Scan(&id)
	})
	if errors.Is(err, ErrBusy) {
		return Run{}, ErrBusy
	}
	if err != nil {
		return Run{}, fmt.Errorf("create training: %w", err)
	}
	return s.get(ctx, id)
}

// List mengembalikan training milik owner, terbaru dulu.
func (s *Store) List(ctx context.Context, owner string) ([]Run, error) {
	out := []Run{}
	rows, err := s.pool.Query(ctx, selectRun+` WHERE t.created_by = $1 ORDER BY t.created_at DESC, t.id DESC`, owner)
	if err != nil {
		return nil, fmt.Errorf("list trainings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("scan training: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list trainings: %w", err)
	}
	return out, nil
}

// Get mencari satu training milik owner; ErrNotFound bila tidak ada atau milik akun lain.
func (s *Store) Get(ctx context.Context, owner, id string) (Run, error) {
	return s.scanOne(ctx, selectRun+` WHERE t.id = $1 AND t.created_by = $2`, id, owner)
}

// get membaca satu training tanpa memeriksa pemilik (pemanggil internal).
func (s *Store) get(ctx context.Context, id string) (Run, error) {
	return s.scanOne(ctx, selectRun+` WHERE t.id = $1`, id)
}

func (s *Store) scanOne(ctx context.Context, sql string, args ...any) (Run, error) {
	r, err := scanRun(s.pool.QueryRow(ctx, sql, args...))
	if notFound(err) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, fmt.Errorf("get training: %w", err)
	}
	return r, nil
}

// SetJob mencatat job train_model, hanya bila training masih running. ErrNotRunning bila sudah gagal/selesai
// (mis. diselesaikan klien lain saat unggah data lama); ErrNotFound bila tidak ada.
func (s *Store) SetJob(ctx context.Context, id, jobID string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE training_runs SET job_id = $2 WHERE id = $1 AND status = 'running'`, id, jobID)
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("set job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.get(ctx, id); err != nil {
			return err
		}
		return ErrNotRunning
	}
	return nil
}

// MarkFailed menandai training gagal, hanya bila masih running (yang sudah selesai tidak ditimpa).
func (s *Store) MarkFailed(ctx context.Context, id, msg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE training_runs SET status = 'failed', error = $2, finished_at = now()
		WHERE id = $1 AND status = 'running'`, id, msg)
	if err != nil && !notFound(err) {
		return fmt.Errorf("mark training failed: %w", err)
	}
	return nil
}

// Complete menandai training selesai dan memberinya versi berikutnya milik pemiliknya (v1, v2, … per akun) dari
// users.last_model_version, jadi nomor versi yang sudah terhapus tidak dipakai ulang.
// Idempoten: yang sudah tidak running dilewati (versi tidak berubah).
func (s *Store) Complete(ctx context.Context, id string, res Result) error {
	conf, err := json.Marshal(res.Confusion)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lock); err != nil {
			return err
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM training_runs WHERE id = $1 FOR UPDATE`, id).
			Scan(&status); err != nil {
			return err
		}
		if status != StatusRunning {
			return nil
		}
		_, err := tx.Exec(ctx, `
			WITH u AS (
				UPDATE users SET last_model_version = last_model_version + 1
				WHERE id = (SELECT created_by FROM training_runs WHERE id = $1)
				RETURNING last_model_version
			)
			UPDATE training_runs SET status = 'done', error = '', train_count = $2, test_count = $3, confusion = $4,
				version = u.last_model_version, artifact_key = 'trained/' || training_runs.id::text || '/',
				finished_at = now()
			FROM u WHERE training_runs.id = $1`, id, res.Train, res.Test, conf)
		return err
	})
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("complete training: %w", err)
	}
	return nil
}

// Activate mulai mengaktifkan versi milik owner ini. Model aktif yang lama tetap dipakai sampai semua dataset
// akun selesai ditebak model ini (prediction.Runner), lalu SettleActivations menggantinya. Aktivasi lain yang
// sedang berjalan di akun itu dibatalkan. Untuk model yang sudah aktif: hanya membatalkan aktivasi lain. Tebakan
// yang gagal dihapus supaya dicoba lagi. ErrNotDone bila belum selesai atau gagal; ErrNotFound bila tidak ada atau
// milik akun lain.
func (s *Store) Activate(ctx context.Context, owner, id string) (Run, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lock); err != nil {
			return err
		}
		var status string
		if err := tx.QueryRow(ctx, `
			SELECT status FROM training_runs WHERE id = $1 AND created_by = $2 FOR UPDATE`, id, owner).
			Scan(&status); err != nil {
			return err
		}
		if status != StatusDone {
			return ErrNotDone
		}
		if _, err := tx.Exec(ctx, `
			UPDATE training_runs SET activation = '', activation_error = ''
			WHERE created_by = $1 AND activation <> '' AND id <> $2`, owner, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM prediction_runs WHERE training_id = $1 AND status = 'failed'`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE training_runs SET activation = CASE WHEN is_active THEN '' ELSE 'running' END, activation_error = ''
			WHERE id = $1`, id)
		return err
	})
	switch {
	case errors.Is(err, ErrNotDone):
		return Run{}, ErrNotDone
	case notFound(err):
		return Run{}, ErrNotFound
	case err != nil:
		return Run{}, fmt.Errorf("activate training: %w", err)
	}
	return s.Get(ctx, owner, id)
}

// SettleActivations menyelesaikan aktivasi yang tebakannya sudah lengkap: ada yang gagal → aktivasi gagal dan model
// lama tetap aktif; semua dataset akun selesai ditebak → model itu menggantikan model aktif, sekaligus dalam satu
// transaksi supaya dashboard tidak pernah kosong di antaranya.
func (s *Store) SettleActivations(ctx context.Context) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lock); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE training_runs t SET activation = 'failed', activation_error = f.msg
			FROM (
				SELECT DISTINCT ON (p.training_id) p.training_id, d.file_name || ': ' || p.error AS msg
				FROM prediction_runs p JOIN datasets d ON d.id = p.dataset_id
				WHERE p.status = 'failed' ORDER BY p.training_id, p.created_at
			) f
			WHERE f.training_id = t.id AND t.activation = 'running'`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT t.id::text, t.created_by::text FROM training_runs t
			WHERE t.activation = 'running' AND NOT EXISTS (
				SELECT 1 FROM datasets d WHERE d.uploaded_by = t.created_by AND NOT EXISTS (
					SELECT 1 FROM prediction_runs p
					WHERE p.training_id = t.id AND p.dataset_id = d.id AND p.status = 'done'))`)
		if err != nil {
			return err
		}
		type ready struct{ ID, Owner string }
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ready])
		if err != nil {
			return err
		}
		for _, r := range list {
			if _, err := tx.Exec(ctx, `UPDATE training_runs SET is_active = false WHERE created_by = $1 AND is_active`,
				r.Owner); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE training_runs SET is_active = true, activation = '' WHERE id = $1`,
				r.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("settle activations: %w", err)
	}
	return nil
}

// Delete menghapus training yang masih running (Batalkan). ErrNotRunning bila sudah selesai/gagal.
func (s *Store) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM training_runs WHERE id = $1 AND status = 'running'`, id)
	if err != nil && !notFound(err) {
		return fmt.Errorf("delete training: %w", err)
	}
	if err == nil && tag.RowsAffected() > 0 {
		return nil
	}
	if _, err := s.get(ctx, id); err != nil {
		return err
	}
	return ErrNotRunning
}

// Running mengembalikan training yang sedang running, bila ada.
func (s *Store) Running(ctx context.Context) (Run, bool, error) {
	r, err := scanRun(s.pool.QueryRow(ctx, selectRun+` WHERE t.status = 'running' LIMIT 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, fmt.Errorf("running training: %w", err)
	}
	return r, true, nil
}

// RunningForDataset: apakah dataset itu sedang dipakai training yang running.
func (s *Store) RunningForDataset(ctx context.Context, datasetID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM training_runs WHERE dataset_id = $1 AND status = 'running')`, datasetID).Scan(&ok)
	if notFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("running for dataset: %w", err)
	}
	return ok, nil
}

// ArtifactsForDataset mengembalikan id training done milik dataset (untuk menghapus trained/<id>/).
func (s *Store) ArtifactsForDataset(ctx context.Context, datasetID string) ([]string, error) {
	out := []string{}
	rows, err := s.pool.Query(ctx,
		`SELECT id::text FROM training_runs WHERE dataset_id = $1 AND status = 'done' ORDER BY created_at`, datasetID)
	if notFound(err) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("artifacts for dataset: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil && !notFound(err) {
		return nil, fmt.Errorf("artifacts for dataset: %w", err)
	}
	return out, nil
}

// Sources mengembalikan dataset milik owner yang punya hasil anotasi done, terbaru dulu; hasilnya juga terbaru dulu.
func (s *Store) Sources(ctx context.Context, owner string) ([]Source, error) {
	out := []Source{}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id::text, d.file_name, d.has_region, a.id::text, a.number, a.model_repo, a.finished_at,
			a.pos, a.neu, a.neg
		FROM annotation_runs a JOIN datasets d ON d.id = a.dataset_id
		WHERE a.status = 'done' AND d.uploaded_by = $1
		ORDER BY d.created_at DESC, d.id DESC, a.number DESC`, owner)
	if err != nil {
		return nil, fmt.Errorf("sources: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var src Source
		var r SourceRun
		if err := rows.Scan(&src.DatasetID, &src.FileName, &src.HasRegion, &r.ID, &r.Number, &r.ModelRepo,
			&r.FinishedAt, &r.Pos, &r.Neu, &r.Neg); err != nil {
			return nil, fmt.Errorf("scan source: %w", err)
		}
		if n := len(out); n > 0 && out[n-1].DatasetID == src.DatasetID {
			out[n-1].Runs = append(out[n-1].Runs, r)
			continue
		}
		src.Runs = []SourceRun{r}
		out = append(out, src)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sources: %w", err)
	}
	return out, nil
}

func scanData(rows pgx.Rows, err error) ([]DataRow, error) {
	out := []DataRow{}
	if notFound(err) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("data rows: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r DataRow
		if err := rows.Scan(&r.RowNo, &r.Teks, &r.Kind); err != nil {
			return nil, fmt.Errorf("scan data row: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil && !notFound(err) {
		return nil, fmt.Errorf("data rows: %w", err)
	}
	return out, nil
}

// Data mengembalikan semua teks berlabel (bukan "Abaikan") satu hasil anotasi, urut row_no.
func (s *Store) Data(ctx context.Context, annotationRunID string) ([]DataRow, error) {
	return scanData(s.pool.Query(ctx, `
		SELECT row_no, teks, kind FROM annotation_texts
		WHERE run_id = $1 AND kind IS NOT NULL ORDER BY row_no`, annotationRunID))
}

// Sample mengembalikan baris contoh pratinjau: rowNos tidak kosong = baris itu (urut row_no); kosong = n baris
// acak. Hanya teks berlabel.
func (s *Store) Sample(ctx context.Context, annotationRunID string, rowNos []int, n int) ([]DataRow, error) {
	if len(rowNos) > 0 {
		nos := make([]int32, len(rowNos))
		for i, v := range rowNos {
			nos[i] = int32(v)
		}
		return scanData(s.pool.Query(ctx, `
			SELECT row_no, teks, kind FROM annotation_texts
			WHERE run_id = $1 AND kind IS NOT NULL AND row_no = ANY($2) ORDER BY row_no`, annotationRunID, nos))
	}
	return scanData(s.pool.Query(ctx, `
		SELECT row_no, teks, kind FROM annotation_texts
		WHERE run_id = $1 AND kind IS NOT NULL ORDER BY random() LIMIT $2`, annotationRunID, n))
}
