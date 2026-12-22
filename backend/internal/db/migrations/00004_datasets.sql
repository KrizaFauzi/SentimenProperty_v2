-- +goose Up
-- Dataset CSV unggahan (tanpa label). File CSV-nya di SeaweedFS (bucket datasets, storage_key = <id>.csv);
-- tabel ini hanya metadata. rows/skipped/has_* dihitung browser saat memeriksa file (checkCsv).
CREATE TABLE datasets (
	id uuid PRIMARY KEY,
	file_name text NOT NULL,
	storage_key text NOT NULL,
	size_bytes bigint NOT NULL,
	rows int NOT NULL CHECK (rows >= 0),
	skipped int NOT NULL DEFAULT 0 CHECK (skipped >= 0),
	has_region boolean NOT NULL,
	has_source boolean NOT NULL,
	has_date boolean NOT NULL,
	uploaded_by uuid REFERENCES users(id) ON DELETE SET NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS datasets;
