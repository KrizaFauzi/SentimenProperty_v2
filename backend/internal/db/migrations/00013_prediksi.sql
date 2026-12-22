-- +goose Up
-- Label Ringkasan dan Peta Daerah berasal dari tebakan model aktif, bukan dari hasil anotasi. Hasil anotasi hanya
-- dipakai Training, jadi "anotasi aktif" dihapus. Aturan: prompt/complex-problem/LABEL_DARI_MODEL_AKTIF.md.

-- Satu baris = tebakan satu model atas satu dataset. Hanya milik model aktif dan model yang sedang diaktifkan yang
-- disimpan (prediction.Store.Prune).
CREATE TABLE prediction_runs (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	training_id uuid NOT NULL REFERENCES training_runs(id) ON DELETE CASCADE,
	dataset_id uuid NOT NULL REFERENCES datasets(id) ON DELETE CASCADE,
	status text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'failed')),
	error text NOT NULL DEFAULT '',
	-- Kosong = belum diantrekan.
	job_id text NOT NULL DEFAULT '',
	total int NOT NULL DEFAULT 0,
	pos int NOT NULL DEFAULT 0,
	neu int NOT NULL DEFAULT 0,
	neg int NOT NULL DEFAULT 0,
	-- Teks tanpa kata yang dikenal model (kind NULL di prediction_texts).
	skipped int NOT NULL DEFAULT 0,
	-- parseraspek.Version saat aspek dibaca; berbeda dari versi aplikasi = dibaca ulang saat backend start.
	aspek_version text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now(),
	finished_at timestamptz,
	UNIQUE (training_id, dataset_id)
);
CREATE INDEX prediction_runs_dataset_idx ON prediction_runs (dataset_id);

CREATE TABLE prediction_texts (
	run_id uuid NOT NULL REFERENCES prediction_runs(id) ON DELETE CASCADE,
	-- Urutan baris data CSV, sama dengan annotation_texts.row_no.
	row_no int NOT NULL,
	teks text NOT NULL,
	daerah text NOT NULL DEFAULT '',
	sumber text NOT NULL DEFAULT '',
	tanggal date,
	kind text CHECK (kind IN ('pos', 'neu', 'neg')),
	PRIMARY KEY (run_id, row_no)
);

-- '' | running (semua dataset akun sedang ditebak; model lama masih aktif) | failed.
ALTER TABLE training_runs
	ADD COLUMN activation text NOT NULL DEFAULT '' CHECK (activation IN ('', 'running', 'failed')),
	ADD COLUMN activation_error text NOT NULL DEFAULT '';
-- Paling banyak satu model yang sedang diaktifkan per akun.
CREATE UNIQUE INDEX training_runs_activating_idx ON training_runs (created_by) WHERE activation = 'running';

-- Aspek sekarang milik teks yang ditebak. Isinya turunan (regex), diisi ulang saat tebakan diimpor.
DROP TABLE teks_aspek;
CREATE TABLE teks_aspek (
	run_id uuid NOT NULL,
	row_no int NOT NULL,
	aspek text NOT NULL,
	PRIMARY KEY (run_id, row_no, aspek),
	FOREIGN KEY (run_id, row_no) REFERENCES prediction_texts (run_id, row_no) ON DELETE CASCADE
);

DROP VIEW v_teks_aktif;
CREATE VIEW v_teks_aktif AS
SELECT p.dataset_id, t.run_id, t.row_no, t.teks, t.daerah AS daerah_mentah, a.daerah_id,
       t.sumber, t.tanggal, t.kind, d.uploaded_by AS user_id
FROM training_runs m
JOIN prediction_runs p ON p.training_id = m.id
JOIN datasets d ON d.id = p.dataset_id
JOIN prediction_texts t ON t.run_id = p.id
LEFT JOIN daerah_alias a ON a.nama_mentah = t.daerah
WHERE m.is_active AND p.status = 'done' AND t.kind IS NOT NULL;

DROP INDEX annotation_runs_active_idx;
ALTER TABLE annotation_runs DROP COLUMN is_active, DROP COLUMN aspek_version;

-- +goose Down
ALTER TABLE annotation_runs
	ADD COLUMN is_active boolean NOT NULL DEFAULT false CHECK (NOT is_active OR status = 'done'),
	ADD COLUMN aspek_version text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX annotation_runs_active_idx ON annotation_runs (dataset_id) WHERE is_active;
-- Hasil aktif yang lama tidak tercatat lagi: pakai hasil selesai terbaru tiap dataset.
UPDATE annotation_runs SET is_active = true WHERE id IN (
	SELECT DISTINCT ON (dataset_id) id FROM annotation_runs WHERE status = 'done' ORDER BY dataset_id, number DESC);

DROP VIEW v_teks_aktif;
CREATE VIEW v_teks_aktif AS
SELECT r.dataset_id, t.run_id, t.row_no, t.teks, t.daerah AS daerah_mentah, a.daerah_id,
       t.sumber, t.tanggal, t.kind, d.uploaded_by AS user_id
FROM annotation_runs r
JOIN datasets d ON d.id = r.dataset_id
JOIN annotation_texts t ON t.run_id = r.id
LEFT JOIN daerah_alias a ON a.nama_mentah = t.daerah
WHERE r.is_active AND t.kind IS NOT NULL;

DROP TABLE teks_aspek;
CREATE TABLE teks_aspek (
	run_id uuid NOT NULL,
	row_no int NOT NULL,
	aspek text NOT NULL,
	PRIMARY KEY (run_id, row_no, aspek),
	FOREIGN KEY (run_id, row_no) REFERENCES annotation_texts (run_id, row_no) ON DELETE CASCADE
);

DROP INDEX training_runs_activating_idx;
ALTER TABLE training_runs DROP COLUMN activation, DROP COLUMN activation_error;
DROP TABLE prediction_texts;
DROP TABLE prediction_runs;
