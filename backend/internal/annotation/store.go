package annotation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store menyimpan hasil anotasi di PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore membuat Store di atas connection pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// createLock adalah kunci advisory transaksi: satu Create pada satu waktu, agar cek "ada yang running" dan
// INSERT tidak berbalapan.
const createLock = 7331

const selectRun = `
	SELECT id::text, dataset_id::text, created_by::text, model_id::text, model_repo, model_revision, number,
		label_map, status, error, job_id, total, pos, neu, neg, skipped, created_at, finished_at
	FROM annotation_runs`

func scanRun(row pgx.Row) (Run, error) {
	var r Run
	err := row.Scan(&r.ID, &r.DatasetID, &r.OwnerID, &r.ModelID, &r.ModelRepo, &r.ModelRevision, &r.Number,
		&r.LabelMap, &r.Status, &r.Error, &r.JobID, &r.Total, &r.Pos, &r.Neu, &r.Neg, &r.Skipped,
		&r.CreatedAt, &r.FinishedAt)
	return r, err
}

// notFound: tidak ada baris, atau id bukan uuid (22P02).
func notFound(err error) bool {
	var pg *pgconn.PgError
	return errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pg) && pg.Code == "22P02")
}

// Create menyimpan hasil baru berstatus running dengan nomor berikutnya untuk dataset itu.
// ErrBusy bila ada hasil lain (dataset mana pun) yang masih running.
func (s *Store) Create(ctx context.Context, n NewRun) (Run, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, createLock); err != nil {
			return err
		}
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM annotation_runs WHERE status = 'running')`).
			Scan(&busy); err != nil {
			return err
		}
		if busy {
			return ErrBusy
		}
		return tx.QueryRow(ctx, `
			INSERT INTO annotation_runs (dataset_id, model_id, model_repo, model_revision, number, label_map, status,
				created_by)
			VALUES ($1, $2, $3, $4,
				(SELECT COALESCE(MAX(number), 0) + 1 FROM annotation_runs WHERE dataset_id = $1),
				$5, 'running', NULLIF($6, '')::uuid)
			RETURNING id::text`,
			n.DatasetID, n.ModelID, n.ModelRepo, n.ModelRevision, n.LabelMap, n.CreatedBy,
		).Scan(&id)
	})
	if errors.Is(err, ErrBusy) {
		return Run{}, ErrBusy
	}
	if err != nil {
		return Run{}, fmt.Errorf("create run: %w", err)
	}
	return s.Get(ctx, n.CreatedBy, id)
}

// List mengembalikan hasil satu dataset milik owner, terbaru dulu (kosong bila dataset milik akun lain).
func (s *Store) List(ctx context.Context, owner, datasetID string) ([]Run, error) {
	out := []Run{}
	rows, err := s.pool.Query(ctx, selectRun+` WHERE dataset_id = $1 AND created_by = $2 ORDER BY number DESC`,
		datasetID, owner)
	if notFound(err) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil && !notFound(err) {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return out, nil
}

// Get mencari satu hasil milik owner; ErrNotFound bila tidak ada atau milik akun lain.
func (s *Store) Get(ctx context.Context, owner, id string) (Run, error) {
	return s.get(ctx, selectRun+` WHERE id = $1 AND created_by = $2`, id, owner)
}

func (s *Store) get(ctx context.Context, sql string, args ...any) (Run, error) {
	r, err := scanRun(s.pool.QueryRow(ctx, sql, args...))
	if notFound(err) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, fmt.Errorf("get run: %w", err)
	}
	return r, nil
}

func (s *Store) exec(ctx context.Context, sql string, args ...any) error {
	tag, err := s.pool.Exec(ctx, sql, args...)
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetJob mencatat job anotasi.
func (s *Store) SetJob(ctx context.Context, id, jobID string) error {
	return s.exec(ctx, `UPDATE annotation_runs SET job_id = $2 WHERE id = $1`, id, jobID)
}

// MarkFailed menandai hasil gagal, hanya bila masih running (hasil yang sudah selesai tidak ditimpa).
func (s *Store) MarkFailed(ctx context.Context, id, msg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE annotation_runs SET status = 'failed', error = $2, finished_at = now()
		WHERE id = $1 AND status = 'running'`, id, msg)
	if err != nil && !notFound(err) {
		return fmt.Errorf("mark run failed: %w", err)
	}
	return nil
}

// Complete mengimpor baris hasil worker dan menandai hasil selesai. Idempoten: hasil yang sudah tidak running
// dilewati. ErrLabelMismatch (tanpa perubahan apa pun) bila ada label yang tidak ada di salinan pemetaan.
func (s *Store) Complete(ctx context.Context, id string, rows []ResultRow) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status string
		var labels LabelMap
		err := tx.QueryRow(ctx, `SELECT status, label_map FROM annotation_runs WHERE id = $1 FOR UPDATE`, id).
			Scan(&status, &labels)
		if err != nil {
			return err
		}
		if status != StatusRunning {
			return nil
		}
		var pos, neu, neg, skipped int
		data := make([][]any, 0, len(rows))
		for _, r := range rows {
			kind, ok := labels.Kind(r.Label)
			if !ok {
				return ErrLabelMismatch
			}
			switch {
			case kind == nil:
				skipped++
			case *kind == "pos":
				pos++
			case *kind == "neu":
				neu++
			default:
				neg++
			}
			var tanggal *time.Time
			if t, err := time.Parse(time.DateOnly, r.Tanggal); err == nil {
				tanggal = &t
			}
			data = append(data, []any{id, r.RowNo, noNul(r.Teks), noNul(r.Daerah), noNul(r.Sumber), tanggal, r.Label,
				float32(r.Score), kind})
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"annotation_texts"},
			[]string{"run_id", "row_no", "teks", "daerah", "sumber", "tanggal", "raw_label", "score", "kind"},
			pgx.CopyFromRows(data))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE annotation_runs SET status = 'done', error = '', total = $2, pos = $3, neu = $4, neg = $5,
				skipped = $6, finished_at = now()
			WHERE id = $1`, id, len(rows), pos, neu, neg, skipped)
		return err
	})
	switch {
	case errors.Is(err, ErrLabelMismatch):
		return ErrLabelMismatch
	case notFound(err):
		return ErrNotFound
	case badData(err):
		return fmt.Errorf("complete run: %w: %v", ErrBadData, err)
	case err != nil:
		return fmt.Errorf("complete run: %w", err)
	}
	return nil
}

// Texts mengembalikan satu halaman teks hasil. Query dicocokkan apa adanya (tanpa wildcard), tanpa
// membedakan huruf besar/kecil. Tidak memeriksa pemilik: pemanggil membaca hasilnya dulu lewat Get(owner, id).
func (s *Store) Texts(ctx context.Context, id string, f TextFilter) (TextPage, error) {
	if _, err := s.get(ctx, selectRun+` WHERE id = $1`, id); err != nil {
		return TextPage{}, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	offset := max(f.Offset, 0)
	query := strings.TrimSpace(f.Query)

	const match = `run_id = $1 AND ($2 = '' OR strpos(lower(teks), lower($2)) > 0)`
	var page TextPage
	err := s.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE kind = 'pos'), count(*) FILTER (WHERE kind = 'neu'),
			count(*) FILTER (WHERE kind = 'neg'), count(*) FILTER (WHERE kind IS NULL)
		FROM annotation_texts WHERE `+match, id, query).
		Scan(&page.Counts.All, &page.Counts.Pos, &page.Counts.Neu, &page.Counts.Neg, &page.Counts.Ignored)
	if err != nil {
		return TextPage{}, fmt.Errorf("count texts: %w", err)
	}
	switch f.Kind {
	case "":
		page.Total = page.Counts.All
	case "pos":
		page.Total = page.Counts.Pos
	case "neu":
		page.Total = page.Counts.Neu
	case "neg":
		page.Total = page.Counts.Neg
	case "ignored":
		page.Total = page.Counts.Ignored
	}

	kindCond := ` AND ($3 = '' OR ($3 = 'ignored' AND kind IS NULL) OR kind = $3)`
	rows, err := s.pool.Query(ctx, `
		SELECT row_no, teks, daerah, sumber, tanggal, raw_label, score, kind FROM annotation_texts
		WHERE `+match+kindCond+` ORDER BY row_no LIMIT $4 OFFSET $5`, id, query, f.Kind, limit, offset)
	if err != nil {
		return TextPage{}, fmt.Errorf("list texts: %w", err)
	}
	defer rows.Close()
	page.Items = []Text{}
	for rows.Next() {
		var t Text
		if err := rows.Scan(&t.RowNo, &t.Teks, &t.Daerah, &t.Sumber, &t.Tanggal, &t.RawLabel, &t.Score, &t.Kind); err != nil {
			return TextPage{}, fmt.Errorf("scan text: %w", err)
		}
		page.Items = append(page.Items, t)
	}
	return page, rows.Err()
}

func (s *Store) exists(ctx context.Context, cond, id string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM annotation_runs WHERE status = 'running' AND `+cond+`)`, id).
		Scan(&ok)
	if notFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("running run: %w", err)
	}
	return ok, nil
}

// RunningForDataset: ada hasil running untuk dataset ini (dataset tidak boleh dihapus).
func (s *Store) RunningForDataset(ctx context.Context, datasetID string) (bool, error) {
	return s.exists(ctx, `dataset_id = $1`, datasetID)
}

// RunningForModel: ada hasil running yang memakai model ini (model tidak boleh dihapus).
func (s *Store) RunningForModel(ctx context.Context, modelID string) (bool, error) {
	return s.exists(ctx, `model_id = $1`, modelID)
}

// Running mengembalikan hasil yang sedang berjalan di seluruh sistem (paling banyak satu, lihat Create).
func (s *Store) Running(ctx context.Context) (Run, bool, error) {
	r, err := scanRun(s.pool.QueryRow(ctx, selectRun+` WHERE status = 'running' ORDER BY created_at LIMIT 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, fmt.Errorf("running run: %w", err)
	}
	return r, true, nil
}

// badData: Postgres menolak isinya (kelas 22 data exception, 23 integrity violation).
func badData(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23"))
}

// noNul membuang karakter NUL yang tidak bisa disimpan di kolom text Postgres.
func noNul(v string) string { return strings.ReplaceAll(v, "\x00", "") }
