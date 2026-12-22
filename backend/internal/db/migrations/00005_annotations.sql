-- +goose Up
-- Hasil anotasi (halaman Anotasi). Setiap "Jalankan anotasi" = satu baris annotation_runs; label per teks di
-- annotation_texts. Semua hasil disimpan; hanya hasil is_active (paling banyak satu per dataset) yang boleh
-- dipakai Training/Ringkasan. Aturan: prompt/Feature-BE/hasil_anotasi.md.

-- Pemetaan label terakhir yang dipakai untuk model ini (label asli → pos|neu|neg|ignore). Hanya isian awal di
-- halaman Anotasi; setiap hasil menyimpan salinannya sendiri.
ALTER TABLE model_anotator ADD COLUMN label_map jsonb NOT NULL DEFAULT '{}';

CREATE TABLE annotation_runs (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	dataset_id uuid NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
	-- NULL bila modelnya sudah dihapus; riwayat tetap ada (model_repo/model_revision salinan).
	model_id uuid REFERENCES model_anotator(id) ON DELETE SET NULL,
	model_repo text NOT NULL,
	model_revision text NOT NULL,
	number int NOT NULL CHECK (number > 0),
	label_map jsonb NOT NULL,
	status text NOT NULL CHECK (status IN ('running', 'done', 'failed')),
	error text NOT NULL DEFAULT '',
	job_id text NOT NULL DEFAULT '',
	total int NOT NULL DEFAULT 0,
	pos int NOT NULL DEFAULT 0,
	neu int NOT NULL DEFAULT 0,
	neg int NOT NULL DEFAULT 0,
	-- Teks berlabel "Abaikan" (kind NULL di annotation_texts).
	skipped int NOT NULL DEFAULT 0,
	is_active boolean NOT NULL DEFAULT false CHECK (NOT is_active OR status = 'done'),
	created_by uuid REFERENCES users(id) ON DELETE SET NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	finished_at timestamptz,
	UNIQUE (dataset_id, number)
);
-- Paling banyak satu hasil aktif per dataset.
CREATE UNIQUE INDEX annotation_runs_active_idx ON annotation_runs (dataset_id) WHERE is_active;
CREATE INDEX annotation_runs_model_idx ON annotation_runs (model_id);

CREATE TABLE annotation_texts (
	run_id uuid NOT NULL REFERENCES annotation_runs(id) ON DELETE CASCADE,
	-- Urutan baris data CSV (1 = baris pertama di bawah header), sama dengan parseCsv di browser.
	row_no int NOT NULL,
	teks text NOT NULL,
	daerah text NOT NULL DEFAULT '',
	sumber text NOT NULL DEFAULT '',
	tanggal date,
	raw_label text NOT NULL,
	score real NOT NULL,
	-- NULL = diabaikan.
	kind text CHECK (kind IN ('pos', 'neu', 'neg')),
	PRIMARY KEY (run_id, row_no)
);
CREATE INDEX annotation_texts_kind_idx ON annotation_texts (run_id, kind);

-- +goose Down
DROP TABLE IF EXISTS annotation_texts;
DROP TABLE IF EXISTS annotation_runs;
ALTER TABLE model_anotator DROP COLUMN IF EXISTS label_map;
