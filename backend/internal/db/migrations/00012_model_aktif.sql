-- +goose Up
-- Aktivasi versi model (Model & Dataset): paling banyak satu model aktif per akun. Nomor versi diambil dari
-- penghitung per akun, jadi tidak terpakai ulang setelah versi tertinggi terhapus bersama datasetnya.
-- Aturan: prompt/Feature-BE/MODEL_DATASET.md.
CREATE UNIQUE INDEX training_runs_active_idx ON training_runs (created_by) WHERE is_active;

ALTER TABLE users ADD COLUMN last_model_version int NOT NULL DEFAULT 0;
UPDATE users u SET last_model_version = t.version
FROM (SELECT created_by, MAX(version) AS version FROM training_runs WHERE version IS NOT NULL GROUP BY created_by) t
WHERE t.created_by = u.id;

-- +goose Down
ALTER TABLE users DROP COLUMN last_model_version;
DROP INDEX training_runs_active_idx;
