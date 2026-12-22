-- +goose Up
-- Training model klasifikasi (halaman Training). Satu baris = satu percobaan; batal = baris dihapus.
-- Versi model diberikan saat selesai. Aturan: prompt/Feature-BE/TRAINING.md.
CREATE TABLE training_runs (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	dataset_id uuid NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
	annotation_run_id uuid NOT NULL REFERENCES annotation_runs(id) ON DELETE CASCADE,
	algorithm text NOT NULL,
	library text NOT NULL,
	-- Salinan pilihan sakelar preprocessing.
	preprocess jsonb NOT NULL,
	status text NOT NULL CHECK (status IN ('running', 'done', 'failed')),
	error text NOT NULL DEFAULT '',
	job_id text NOT NULL DEFAULT '',
	-- Terisi saat done.
	version int UNIQUE,
	train_count int,
	test_count int,
	-- 3x3, baris = label asli, kolom = prediksi, urutan neg, neu, pos.
	confusion jsonb,
	artifact_key text NOT NULL DEFAULT '',
	-- Dipakai nanti (aktivasi di Model & Dataset).
	is_active boolean NOT NULL DEFAULT false CHECK (NOT is_active OR status = 'done'),
	created_by uuid REFERENCES users(id) ON DELETE SET NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	finished_at timestamptz
);
-- Satu training berjalan sekaligus (seluruh sistem).
CREATE UNIQUE INDEX training_runs_one_running ON training_runs ((true)) WHERE status = 'running';
CREATE INDEX training_runs_dataset_idx ON training_runs (dataset_id);
CREATE INDEX training_runs_annotation_idx ON training_runs (annotation_run_id);

-- +goose Down
DROP TABLE IF EXISTS training_runs;
