package annotator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store menyimpan daftar model per akun (model_anotator) dan file bersamanya (model_files) di PostgreSQL.
// Method yang menerima owner hanya melihat model milik akun itu; milik akun lain = ErrNotFound.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore membuat Store di atas connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const selectModel = `
	SELECT m.id::text, m.added_by::text, f.id::text, f.repo, f.revision, f.pipeline_tag, f.model_type, f.license,
		f.weights_format, f.labels, f.size_bytes, f.file_count, f.storage_key, f.status, f.error, f.job_id,
		COALESCE(u.name, ''), m.created_at, f.downloaded_at, m.label_map
	FROM model_anotator m
	JOIN model_files f ON f.id = m.file_id
	LEFT JOIN users u ON u.id = m.added_by`

func scanModel(row pgx.Row) (Model, error) {
	var m Model
	var labels map[string]string
	err := row.Scan(&m.ID, &m.OwnerID, &m.FileID, &m.Repo, &m.Revision, &m.PipelineTag, &m.ModelType, &m.License,
		&m.WeightsFormat, &labels, &m.SizeBytes, &m.FileCount, &m.StorageKey, &m.Status, &m.Error, &m.JobID,
		&m.AddedByName, &m.CreatedAt, &m.DownloadedAt, &m.LabelMap)
	m.Labels = sortLabels(labels)
	return m, err
}

// notFound: tidak ada baris, atau id bukan uuid (22P02).
func notFound(err error) bool {
	var pg *pgconn.PgError
	return errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pg) && pg.Code == "22P02")
}

// lockRepo adalah kunci advisory transaksi per repo (tanpa membedakan huruf besar/kecil): tambah dan hapus untuk
// repo yang sama berjalan satu per satu, jadi dua akun tidak mengunduh file yang sama dua kali dan file tidak
// terhapus selagi akun lain baru saja mulai memakainya.
func lockRepo(ctx context.Context, tx pgx.Tx, repo string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('hf:' || lower($1)))`, repo)
	return err
}

// claim mencatat repo di daftar owner (dengan kunci repo sudah dipegang). ErrDuplicate bila owner sudah punya
// repo itu. Ada file siap pakai (terbaru) atau, bila tidak ada, yang sedang diunduh → baris akun baru merujuknya,
// id-nya dikembalikan; selain itu id kosong.
func claim(ctx context.Context, tx pgx.Tx, owner, repo string) (string, error) {
	var has bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM model_anotator WHERE added_by = $1 AND lower(repo) = lower($2))`,
		owner, repo).Scan(&has); err != nil {
		return "", err
	}
	if has {
		return "", ErrDuplicate
	}
	var fileID, fileRepo string
	err := tx.QueryRow(ctx, `
		SELECT id::text, repo FROM model_files
		WHERE lower(repo) = lower($1) AND status IN ('ready', 'downloading')
		ORDER BY status = 'ready' DESC, downloaded_at DESC NULLS LAST, created_at DESC
		LIMIT 1`, repo).Scan(&fileID, &fileRepo)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return insertRow(ctx, tx, owner, fileID, fileRepo)
}

func insertRow(ctx context.Context, tx pgx.Tx, owner, fileID, repo string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO model_anotator (repo, added_by, file_id) VALUES ($1, $2, $3) RETURNING id::text`,
		repo, owner, fileID).Scan(&id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return "", ErrDuplicate
	}
	return id, err
}

// AddExisting mencatat repo di daftar owner dengan file yang sudah ada di sistem (siap pakai, atau sedang diunduh
// akun lain), tanpa memeriksa Hugging Face. false bila belum ada file yang bisa dipakai. ErrDuplicate bila owner
// sudah punya repo itu.
func (s *Store) AddExisting(ctx context.Context, owner, repo string) (Model, bool, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockRepo(ctx, tx, repo); err != nil {
			return err
		}
		var err error
		id, err = claim(ctx, tx, owner, repo)
		return err
	})
	if errors.Is(err, ErrDuplicate) {
		return Model{}, false, ErrDuplicate
	}
	if err != nil {
		return Model{}, false, fmt.Errorf("add existing model: %w", err)
	}
	if id == "" {
		return Model{}, false, nil
	}
	m, err := s.Get(ctx, owner, id)
	return m, err == nil, err
}

// AddNew mencatat repo hasil pemeriksaan Hugging Face di daftar owner. Bila sementara itu file yang bisa dipakai
// sudah ada (akun lain baru menambahkannya), baris merujuk file itu dan download false. Selain itu file
// (lower(repo), revisi) yang gagal dipakai lagi, atau dibuat baru, berstatus downloading tanpa job; download true =
// pemanggil harus mengantrekan unduhan lalu SetFileJob. ErrDuplicate bila owner sudah punya repo itu.
func (s *Store) AddNew(ctx context.Context, owner string, n NewModel) (Model, bool, error) {
	var id string
	download := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockRepo(ctx, tx, n.Repo); err != nil {
			return err
		}
		var err error
		if id, err = claim(ctx, tx, owner, n.Repo); err != nil || id != "" {
			return err
		}
		download = true
		var fileID, fileRepo string
		err = tx.QueryRow(ctx, `
			UPDATE model_files SET status = 'downloading', error = '', job_id = '', updated_at = now()
			WHERE lower(repo) = lower($1) AND revision = $2
			RETURNING id::text, repo`, n.Repo, n.Revision).Scan(&fileID, &fileRepo)
		if errors.Is(err, pgx.ErrNoRows) {
			fileRepo = n.Repo
			err = tx.QueryRow(ctx, `
				INSERT INTO model_files (repo, revision, pipeline_tag, model_type, license, labels, weights_format,
					size_bytes, storage_key, status)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'downloading')
				RETURNING id::text`,
				n.Repo, n.Revision, n.PipelineTag, n.ModelType, n.License, n.Labels, n.WeightsFormat, n.SizeBytes,
				StorageKey(n.Repo, n.Revision)).Scan(&fileID)
		}
		if err != nil {
			return err
		}
		id, err = insertRow(ctx, tx, owner, fileID, fileRepo)
		return err
	})
	if errors.Is(err, ErrDuplicate) {
		return Model{}, false, ErrDuplicate
	}
	if err != nil {
		return Model{}, false, fmt.Errorf("add new model: %w", err)
	}
	m, err := s.Get(ctx, owner, id)
	return m, download, err
}

// List mengembalikan model milik owner, terbaru dulu.
func (s *Store) List(ctx context.Context, owner string) ([]Model, error) {
	rows, err := s.pool.Query(ctx, selectModel+` WHERE m.added_by = $1 ORDER BY m.created_at DESC, m.id`, owner)
	if err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	defer rows.Close()
	out := []Model{}
	for rows.Next() {
		m, err := scanModel(rows)
		if err != nil {
			return nil, fmt.Errorf("scan model: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Get mencari satu model milik owner; ErrNotFound bila tidak ada atau milik akun lain.
func (s *Store) Get(ctx context.Context, owner, id string) (Model, error) {
	m, err := scanModel(s.pool.QueryRow(ctx, selectModel+` WHERE m.id = $1 AND m.added_by = $2`, id, owner))
	if notFound(err) {
		return Model{}, ErrNotFound
	}
	if err != nil {
		return Model{}, fmt.Errorf("get model: %w", err)
	}
	return m, nil
}

// Remove menghapus model dari daftar owner. File bersamanya ikut dihapus (deleteFiles lalu baris model_files)
// hanya bila tidak ada akun lain yang memakainya; deleteFiles dipanggil selagi kunci repo dipegang, dan galatnya
// membatalkan semuanya. ErrNotFound bila bukan milik owner; ErrDownloading selama file diunduh.
func (s *Store) Remove(ctx context.Context, owner, id string, deleteFiles func(ctx context.Context, storageKey string) error) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var repo string
		if err := tx.QueryRow(ctx, `SELECT repo FROM model_anotator WHERE id = $1 AND added_by = $2`, id, owner).
			Scan(&repo); err != nil {
			return err
		}
		if err := lockRepo(ctx, tx, repo); err != nil {
			return err
		}
		var fileID, key, status string
		var others int
		if err := tx.QueryRow(ctx, `
			SELECT f.id::text, f.storage_key, f.status,
				(SELECT count(*) FROM model_anotator o WHERE o.file_id = f.id AND o.id <> m.id)
			FROM model_anotator m JOIN model_files f ON f.id = m.file_id
			WHERE m.id = $1 AND m.added_by = $2`, id, owner).Scan(&fileID, &key, &status, &others); err != nil {
			return err
		}
		if status == StatusDownloading {
			return ErrDownloading
		}
		if others == 0 {
			if err := deleteFiles(ctx, key); err != nil {
				return fmt.Errorf("delete model files: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM model_anotator WHERE id = $1`, id); err != nil {
			return err
		}
		if others == 0 {
			_, err := tx.Exec(ctx, `DELETE FROM model_files WHERE id = $1`, fileID)
			return err
		}
		return nil
	})
	switch {
	case errors.Is(err, ErrDownloading):
		return ErrDownloading
	case notFound(err):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("remove model: %w", err)
	}
	return nil
}

// ClaimRetry mengembalikan file yang gagal ke downloading tanpa job (semua akun pemakainya ikut berubah). false
// bila file tidak berstatus failed (mis. sudah diulang akun lain): pemanggil tidak boleh mengantrekan unduhan.
func (s *Store) ClaimRetry(ctx context.Context, fileID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE model_files SET status = 'downloading', error = '', job_id = '', updated_at = now()
		WHERE id = $1 AND status = 'failed'`, fileID)
	if notFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim retry: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) updateFile(ctx context.Context, fileID, set string, args ...any) error {
	tag, err := s.pool.Exec(ctx, `UPDATE model_files SET `+set+`, updated_at = now() WHERE id = $1`,
		append([]any{fileID}, args...)...)
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update model file: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetFileJob mencatat job unduhan (baru) file dan mengembalikan statusnya ke downloading.
func (s *Store) SetFileJob(ctx context.Context, fileID, jobID string) error {
	return s.updateFile(ctx, fileID, `status = 'downloading', error = '', job_id = $2`, jobID)
}

// MarkFileReady menandai file siap pakai dengan ukuran sebenarnya dari manifest.
func (s *Store) MarkFileReady(ctx context.Context, fileID string, size int64, files int, at time.Time) error {
	return s.updateFile(ctx, fileID, `status = 'ready', error = '', size_bytes = $2, file_count = $3, downloaded_at = $4`,
		size, files, at)
}

// MarkFileFailed menandai unduhan file gagal beserta alasannya.
func (s *Store) MarkFileFailed(ctx context.Context, fileID, msg string) error {
	return s.updateFile(ctx, fileID, `status = 'failed', error = $2`, msg)
}

// SetLabelMap menyimpan pemetaan label terakhir yang dipakai di Anotasi untuk model ini (per akun).
func (s *Store) SetLabelMap(ctx context.Context, id string, m map[string]string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE model_anotator SET label_map = $2 WHERE id = $1`, id, m)
	if notFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("set label map: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
