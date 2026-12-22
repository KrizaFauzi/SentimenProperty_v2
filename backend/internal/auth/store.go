package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store menyimpan pengguna dan sesi di PostgreSQL (tabel users, sessions).
type Store struct {
	pool *pgxpool.Pool
}

// NewStore membuat Store di atas connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// UpsertUser menyimpan pengguna yang masuk dengan Google, dalam satu transaksi:
//  1. google_sub dikenal → perbarui email & nama;
//  2. belum dikenal tapi ada akun dengan email sama → sambungkan google_sub ke akun itu. Bila akun itu
//     belum terverifikasi, sandi dan token emailnya dihapus dulu (orang lain bisa saja mendaftar dengan
//     email ini lebih dulu; Google membuktikan pemilik emailnya);
//  3. selain itu → akun baru (terverifikasi).
func (s *Store) UpsertUser(ctx context.Context, p Profile) (User, error) {
	var u User
	email := NormalizeEmail(p.Email)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE users SET email = $2, name = $3, updated_at = now()
			WHERE google_sub = $1 RETURNING `+userCols,
			p.Sub, email, p.Name,
		).Scan(&u.ID, &u.Email, &u.Name)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		var verified bool
		err = tx.QueryRow(ctx,
			`SELECT id::text, email_verified_at IS NOT NULL FROM users WHERE lower(email) = $1 FOR UPDATE`,
			email,
		).Scan(&u.ID, &verified)
		if errors.Is(err, pgx.ErrNoRows) {
			return tx.QueryRow(ctx, `
				INSERT INTO users (google_sub, email, name, email_verified_at) VALUES ($1, $2, $3, now())
				RETURNING `+userCols,
				p.Sub, email, p.Name,
			).Scan(&u.ID, &u.Email, &u.Name)
		}
		if err != nil {
			return err
		}
		if !verified {
			if _, err := tx.Exec(ctx, `DELETE FROM email_tokens WHERE user_id = $1`, u.ID); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, `
			UPDATE users SET google_sub = $2, name = $3, updated_at = now(),
				password_hash = CASE WHEN email_verified_at IS NULL THEN NULL ELSE password_hash END,
				email_verified_at = coalesce(email_verified_at, now())
			WHERE id = $1 RETURNING `+userCols,
			u.ID, p.Sub, p.Name,
		).Scan(&u.ID, &u.Email, &u.Name)
	})
	if err != nil {
		return User{}, fmt.Errorf("upsert user: %w", err)
	}
	return u, nil
}

// CreateSession menyimpan sesi baru untuk pengguna.
func (s *Store) CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, tokenHash, expiresAt,
	)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// UserBySession mencari pemilik sesi yang belum kedaluwarsa pada waktu now.
func (s *Store) UserBySession(ctx context.Context, tokenHash string, now time.Time) (User, bool, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id::text, u.email, u.name
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`,
		tokenHash, now,
	).Scan(&u.ID, &u.Email, &u.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	if err != nil {
		return User{}, false, fmt.Errorf("find session: %w", err)
	}
	return u, true, nil
}

// DeleteSession menghapus sesi; tidak error bila sesi sudah tidak ada.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

const userCols = `id::text, email, name`

// UserByEmail mencari akun berdasarkan email (tanpa peduli huruf besar).
func (s *Store) UserByEmail(ctx context.Context, email string) (Account, bool, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `
		SELECT `+userCols+`, coalesce(password_hash, ''), email_verified_at IS NOT NULL
		FROM users WHERE lower(email) = $1`,
		NormalizeEmail(email),
	).Scan(&a.ID, &a.Email, &a.Name, &a.PasswordHash, &a.Verified)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, false, nil
	}
	if err != nil {
		return Account{}, false, fmt.Errorf("find user by email: %w", err)
	}
	return a, true, nil
}

// SavePendingUser menyimpan pendaftar yang belum terverifikasi. Email belum ada → akun baru;
// ada tapi belum terverifikasi → nama, perusahaan, dan hash sandi ditimpa; sudah terverifikasi →
// tidak berubah dan alreadyVerified = true.
func (s *Store) SavePendingUser(ctx context.Context, in SignupInput, passwordHash string) (u User, alreadyVerified bool, err error) {
	email := NormalizeEmail(in.Email)
	name, company := strings.TrimSpace(in.Name), strings.TrimSpace(in.Company)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT `+userCols+`, email_verified_at IS NOT NULL
			FROM users WHERE lower(email) = $1 FOR UPDATE`,
			email,
		).Scan(&u.ID, &u.Email, &u.Name, &alreadyVerified)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return tx.QueryRow(ctx, `
				INSERT INTO users (email, name, company, password_hash) VALUES ($1, $2, $3, $4)
				RETURNING `+userCols,
				email, name, company, passwordHash,
			).Scan(&u.ID, &u.Email, &u.Name)
		case err != nil:
			return err
		case alreadyVerified:
			return nil
		}
		return tx.QueryRow(ctx, `
			UPDATE users SET name = $2, company = $3, password_hash = $4, updated_at = now()
			WHERE id = $1 RETURNING `+userCols,
			u.ID, name, company, passwordHash,
		).Scan(&u.ID, &u.Email, &u.Name)
	})
	if err != nil {
		return User{}, false, fmt.Errorf("save pending user: %w", err)
	}
	return u, alreadyVerified, nil
}

// CreateEmailToken menyimpan token email baru dan membatalkan token belum terpakai dengan tujuan sama.
func (s *Store) CreateEmailToken(ctx context.Context, userID, purpose, tokenHash string, expiresAt time.Time) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`DELETE FROM email_tokens WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`,
			userID, purpose,
		); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO email_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
			userID, purpose, tokenHash, expiresAt,
		)
		return err
	})
	if err != nil {
		return fmt.Errorf("create email token: %w", err)
	}
	return nil
}

// VerifyEmail memakai token verifikasi pada waktu now.
func (s *Store) VerifyEmail(ctx context.Context, tokenHash string, now time.Time) (User, VerifyResult, error) {
	var u User
	res := VerifyInvalid
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var tokenID string
		var used bool
		err := tx.QueryRow(ctx, `
			SELECT t.id::text, t.used_at IS NOT NULL, u.id::text, u.email, u.name
			FROM email_tokens t JOIN users u ON u.id = t.user_id
			WHERE t.token_hash = $1 AND t.purpose = $2 AND t.expires_at > $3
			FOR UPDATE OF t`,
			tokenHash, PurposeVerify, now,
		).Scan(&tokenID, &used, &u.ID, &u.Email, &u.Name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if used {
			res = VerifyAlreadyUsed
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE email_tokens SET used_at = $2 WHERE id = $1`, tokenID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE users SET email_verified_at = coalesce(email_verified_at, $2), updated_at = now() WHERE id = $1`,
			u.ID, now,
		); err != nil {
			return err
		}
		res = VerifyOK
		return nil
	})
	if err != nil {
		return User{}, VerifyInvalid, fmt.Errorf("verify email: %w", err)
	}
	if res == VerifyInvalid {
		return User{}, res, nil
	}
	return u, res, nil
}

// ResetPassword memakai token atur ulang: mengganti sandi, menandai email terverifikasi, dan menghapus
// semua sesi pengguna itu. ok = false bila token tidak ada, sudah dipakai, atau kedaluwarsa.
func (s *Store) ResetPassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (User, bool, error) {
	var u User
	ok := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var tokenID, userID string
		err := tx.QueryRow(ctx, `
			SELECT id::text, user_id::text FROM email_tokens
			WHERE token_hash = $1 AND purpose = $2 AND expires_at > $3 AND used_at IS NULL
			FOR UPDATE`,
			tokenHash, PurposeReset, now,
		).Scan(&tokenID, &userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE email_tokens SET used_at = $2 WHERE id = $1`, tokenID, now); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			UPDATE users SET password_hash = $2, email_verified_at = coalesce(email_verified_at, $3), updated_at = now()
			WHERE id = $1 RETURNING `+userCols,
			userID, passwordHash, now,
		).Scan(&u.ID, &u.Email, &u.Name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
			return err
		}
		ok = true
		return nil
	})
	if err != nil {
		return User{}, false, fmt.Errorf("reset password: %w", err)
	}
	if !ok {
		return User{}, false, nil
	}
	return u, true, nil
}
