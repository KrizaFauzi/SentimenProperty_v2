-- +goose Up
-- Pemisahan data per akun. Kolom pencatat jadi kolom pemilik (wajib, ikut terhapus bersama akunnya); file model
-- Hugging Face pindah ke model_files yang dipakai bersama semua akun, model_anotator jadi "model di daftar akun".
-- Aturan: prompt/complex-problem/PEMISAHAN_DATA_PER_AKUN.md.

-- Data tanpa pemilik → akun paling lama; yang tetap tanpa pemilik (belum ada akun sama sekali) dihapus.
UPDATE datasets SET uploaded_by = (SELECT id FROM users ORDER BY created_at, id LIMIT 1) WHERE uploaded_by IS NULL;
UPDATE model_anotator SET added_by = (SELECT id FROM users ORDER BY created_at, id LIMIT 1) WHERE added_by IS NULL;
DELETE FROM datasets WHERE uploaded_by IS NULL;
DELETE FROM model_anotator WHERE added_by IS NULL;
-- Hasil anotasi dan training selalu milik pemilik datasetnya.
UPDATE annotation_runs r SET created_by = d.uploaded_by FROM datasets d
WHERE d.id = r.dataset_id AND r.created_by IS DISTINCT FROM d.uploaded_by;
UPDATE training_runs t SET created_by = d.uploaded_by FROM datasets d
WHERE d.id = t.dataset_id AND t.created_by IS DISTINCT FROM d.uploaded_by;

ALTER TABLE datasets
	DROP CONSTRAINT datasets_uploaded_by_fkey,
	ALTER COLUMN uploaded_by SET NOT NULL,
	ADD CONSTRAINT datasets_uploaded_by_fkey FOREIGN KEY (uploaded_by) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE annotation_runs
	DROP CONSTRAINT annotation_runs_created_by_fkey,
	ALTER COLUMN created_by SET NOT NULL,
	ADD CONSTRAINT annotation_runs_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE training_runs
	DROP CONSTRAINT training_runs_created_by_fkey,
	ALTER COLUMN created_by SET NOT NULL,
	ADD CONSTRAINT training_runs_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE model_anotator
	DROP CONSTRAINT model_anotator_added_by_fkey,
	ALTER COLUMN added_by SET NOT NULL,
	ADD CONSTRAINT model_anotator_added_by_fkey FOREIGN KEY (added_by) REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX datasets_owner_idx ON datasets (uploaded_by, created_at);
CREATE INDEX annotation_runs_owner_idx ON annotation_runs (created_by, created_at);
CREATE INDEX training_runs_owner_idx ON training_runs (created_by, created_at);

-- Nomor versi model terlatih per akun.
ALTER TABLE training_runs DROP CONSTRAINT training_runs_version_key;
CREATE UNIQUE INDEX training_runs_owner_version_idx ON training_runs (created_by, version);

-- Satu baris = satu salinan file model di SeaweedFS (bucket models, storage_key), dipakai bersama semua akun.
-- Status unduhan ada di sini; file dihapus aplikasi saat tidak ada lagi model_anotator yang merujuknya.
CREATE TABLE model_files (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	repo text NOT NULL,
	revision text NOT NULL,
	pipeline_tag text NOT NULL,
	model_type text NOT NULL DEFAULT '',
	license text NOT NULL DEFAULT '',
	labels jsonb NOT NULL,
	weights_format text NOT NULL CHECK (weights_format IN ('safetensors', 'bin')),
	size_bytes bigint NOT NULL,
	file_count int NOT NULL DEFAULT 0,
	storage_key text NOT NULL UNIQUE,
	status text NOT NULL CHECK (status IN ('downloading', 'ready', 'failed')),
	error text NOT NULL DEFAULT '',
	job_id text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	downloaded_at timestamptz
);
CREATE UNIQUE INDEX model_files_repo_revision_idx ON model_files (lower(repo), revision);
-- Model yang sudah ada: satu file per baris, id sama, storage_key tetap (file tidak dipindah).
INSERT INTO model_files (id, repo, revision, pipeline_tag, model_type, license, labels, weights_format, size_bytes,
	file_count, storage_key, status, error, job_id, created_at, updated_at, downloaded_at)
SELECT id, repo, revision, pipeline_tag, model_type, license, labels, weights_format, size_bytes,
	file_count, storage_key, status, error, job_id, created_at, updated_at, downloaded_at
FROM model_anotator;
ALTER TABLE model_anotator ADD COLUMN file_id uuid REFERENCES model_files(id);
UPDATE model_anotator SET file_id = id;
DROP INDEX model_anotator_repo_lower_idx;
ALTER TABLE model_anotator
	ALTER COLUMN file_id SET NOT NULL,
	DROP COLUMN revision,
	DROP COLUMN pipeline_tag,
	DROP COLUMN model_type,
	DROP COLUMN license,
	DROP COLUMN labels,
	DROP COLUMN weights_format,
	DROP COLUMN size_bytes,
	DROP COLUMN file_count,
	DROP COLUMN storage_key,
	DROP COLUMN status,
	DROP COLUMN error,
	DROP COLUMN job_id,
	DROP COLUMN updated_at,
	DROP COLUMN downloaded_at;
-- Satu repo sekali per akun, tanpa membedakan huruf besar/kecil (repo = salinan model_files.repo).
CREATE UNIQUE INDEX model_anotator_owner_repo_idx ON model_anotator (added_by, lower(repo));
CREATE INDEX model_anotator_file_idx ON model_anotator (file_id);

-- Teks aktif + pemiliknya (pemilik dataset), untuk ringkasan per akun.
CREATE OR REPLACE VIEW v_teks_aktif AS
SELECT r.dataset_id, t.run_id, t.row_no, t.teks, t.daerah AS daerah_mentah, a.daerah_id,
       t.sumber, t.tanggal, t.kind, d.uploaded_by AS user_id
FROM annotation_runs r
JOIN datasets d ON d.id = r.dataset_id
JOIN annotation_texts t ON t.run_id = r.id
LEFT JOIN daerah_alias a ON a.nama_mentah = t.daerah
WHERE r.is_active AND t.kind IS NOT NULL;

-- +goose Down
-- Kembali ke skema 00009. Gagal bila data per akun melanggar aturan lama (repo/versi sama di dua akun).
DROP VIEW v_teks_aktif;
CREATE VIEW v_teks_aktif AS
SELECT r.dataset_id, t.run_id, t.row_no, t.teks, t.daerah AS daerah_mentah, a.daerah_id,
       t.sumber, t.tanggal, t.kind
FROM annotation_runs r
JOIN annotation_texts t ON t.run_id = r.id
LEFT JOIN daerah_alias a ON a.nama_mentah = t.daerah
WHERE r.is_active AND t.kind IS NOT NULL;

DROP INDEX model_anotator_owner_repo_idx;
DROP INDEX model_anotator_file_idx;
ALTER TABLE model_anotator
	ADD COLUMN revision text,
	ADD COLUMN pipeline_tag text,
	ADD COLUMN model_type text NOT NULL DEFAULT '',
	ADD COLUMN license text NOT NULL DEFAULT '',
	ADD COLUMN labels jsonb,
	ADD COLUMN weights_format text,
	ADD COLUMN size_bytes bigint,
	ADD COLUMN file_count int NOT NULL DEFAULT 0,
	ADD COLUMN storage_key text,
	ADD COLUMN status text,
	ADD COLUMN error text NOT NULL DEFAULT '',
	ADD COLUMN job_id text NOT NULL DEFAULT '',
	ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now(),
	ADD COLUMN downloaded_at timestamptz;
UPDATE model_anotator m SET revision = f.revision, pipeline_tag = f.pipeline_tag, model_type = f.model_type,
	license = f.license, labels = f.labels, weights_format = f.weights_format, size_bytes = f.size_bytes,
	file_count = f.file_count, storage_key = f.storage_key, status = f.status, error = f.error, job_id = f.job_id,
	updated_at = f.updated_at, downloaded_at = f.downloaded_at
FROM model_files f WHERE f.id = m.file_id;
ALTER TABLE model_anotator
	ALTER COLUMN revision SET NOT NULL,
	ALTER COLUMN pipeline_tag SET NOT NULL,
	ALTER COLUMN labels SET NOT NULL,
	ALTER COLUMN weights_format SET NOT NULL,
	ALTER COLUMN size_bytes SET NOT NULL,
	ALTER COLUMN storage_key SET NOT NULL,
	ALTER COLUMN status SET NOT NULL,
	ADD CONSTRAINT model_anotator_weights_format_check CHECK (weights_format IN ('safetensors', 'bin')),
	ADD CONSTRAINT model_anotator_status_check CHECK (status IN ('downloading', 'ready', 'failed')),
	DROP COLUMN file_id;
CREATE UNIQUE INDEX model_anotator_repo_lower_idx ON model_anotator (lower(repo));
DROP TABLE model_files;

DROP INDEX training_runs_owner_version_idx;
ALTER TABLE training_runs ADD CONSTRAINT training_runs_version_key UNIQUE (version);

DROP INDEX datasets_owner_idx;
DROP INDEX annotation_runs_owner_idx;
DROP INDEX training_runs_owner_idx;
ALTER TABLE datasets
	DROP CONSTRAINT datasets_uploaded_by_fkey,
	ALTER COLUMN uploaded_by DROP NOT NULL,
	ADD CONSTRAINT datasets_uploaded_by_fkey FOREIGN KEY (uploaded_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE annotation_runs
	DROP CONSTRAINT annotation_runs_created_by_fkey,
	ALTER COLUMN created_by DROP NOT NULL,
	ADD CONSTRAINT annotation_runs_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE training_runs
	DROP CONSTRAINT training_runs_created_by_fkey,
	ALTER COLUMN created_by DROP NOT NULL,
	ADD CONSTRAINT training_runs_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE model_anotator
	DROP CONSTRAINT model_anotator_added_by_fkey,
	ALTER COLUMN added_by DROP NOT NULL,
	ADD CONSTRAINT model_anotator_added_by_fkey FOREIGN KEY (added_by) REFERENCES users(id) ON DELETE SET NULL;
