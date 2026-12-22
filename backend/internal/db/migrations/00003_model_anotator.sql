-- +goose Up
-- Model Hugging Face penanda sentimen untuk Anotasi. File modelnya di SeaweedFS (bucket models,
-- storage_key); tabel ini hanya metadata. Status diselesaikan backend dari status job unduhan.
CREATE TABLE model_anotator (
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
	storage_key text NOT NULL,
	status text NOT NULL CHECK (status IN ('downloading', 'ready', 'failed')),
	error text NOT NULL DEFAULT '',
	job_id text NOT NULL DEFAULT '',
	added_by uuid REFERENCES users(id) ON DELETE SET NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	downloaded_at timestamptz
);
-- Satu repo sekali saja, tanpa membedakan huruf besar/kecil.
CREATE UNIQUE INDEX model_anotator_repo_lower_idx ON model_anotator (lower(repo));

-- +goose Down
DROP TABLE IF EXISTS model_anotator;
