-- +goose Up
-- Akun email + sandi (prompt/Feature-BE/AUTH_DB.md). Akun sandi tidak punya google_sub; email disimpan huruf kecil
-- dan unik tanpa peduli huruf besar. Gagal bila ada dua akun yang emailnya hanya beda huruf besar.
UPDATE users SET email = lower(email);
ALTER TABLE users
	ALTER COLUMN google_sub DROP NOT NULL,
	ADD COLUMN password_hash text,
	ADD COLUMN email_verified_at timestamptz,
	ADD COLUMN company text NOT NULL DEFAULT '',
	ADD CONSTRAINT users_login_method CHECK (google_sub IS NOT NULL OR password_hash IS NOT NULL);
UPDATE users SET email_verified_at = created_at WHERE google_sub IS NOT NULL;
ALTER TABLE users DROP CONSTRAINT users_email_key;
CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email));

-- Token sekali pakai yang dikirim lewat email (verifikasi, atur ulang sandi). Hanya hash SHA-256 yang disimpan.
CREATE TABLE email_tokens (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	purpose text NOT NULL CHECK (purpose IN ('verify', 'reset')),
	token_hash text NOT NULL UNIQUE,
	expires_at timestamptz NOT NULL,
	used_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_tokens_user_purpose_idx ON email_tokens (user_id, purpose);

-- +goose Down
DROP TABLE IF EXISTS email_tokens;
DELETE FROM users WHERE google_sub IS NULL;
DROP INDEX IF EXISTS users_email_lower_key;
ALTER TABLE users
	DROP CONSTRAINT IF EXISTS users_login_method,
	DROP COLUMN IF EXISTS company,
	DROP COLUMN IF EXISTS email_verified_at,
	DROP COLUMN IF EXISTS password_hash,
	ALTER COLUMN google_sub SET NOT NULL,
	ADD CONSTRAINT users_email_key UNIQUE (email);
