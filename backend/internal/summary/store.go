package summary

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/parserdaerah"
)

// AliasParser memetakan nama daerah mentah ke id daerah standar (parserdaerah.Parser).
type AliasParser interface {
	Parse(raw string) (string, bool)
}

// Store membaca data ringkasan dari PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore membuat Store di atas connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Daerah mengembalikan daftar daerah (urut id) untuk membangun parser.
func (s *Store) Daerah(ctx context.Context) ([]parserdaerah.Daerah, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, nama FROM daerah ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list daerah: %w", err)
	}
	defer rows.Close()
	var out []parserdaerah.Daerah
	for rows.Next() {
		var d parserdaerah.Daerah
		if err := rows.Scan(&d.ID, &d.Nama); err != nil {
			return nil, fmt.Errorf("scan daerah: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list daerah: %w", err)
	}
	return out, nil
}

// RebuildAliases mem-parse ulang semua nama di daerah_alias dan semua nama berbeda di prediction_texts, lalu
// menulis ulang daerah_alias dalam satu transaksi. Nama kosong tidak disimpan.
func (s *Store) RebuildAliases(ctx context.Context, p AliasParser) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT nama_mentah FROM daerah_alias
			UNION
			SELECT DISTINCT daerah FROM prediction_texts`)
		if err != nil {
			return err
		}
		var names []string
		var ids []*string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return err
			}
			if strings.TrimSpace(n) == "" {
				continue
			}
			names = append(names, n)
			if id, ok := p.Parse(n); ok {
				ids = append(ids, &id)
			} else {
				ids = append(ids, nil)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM daerah_alias WHERE btrim(nama_mentah) = ''`); err != nil {
			return err
		}
		if len(names) == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO daerah_alias (nama_mentah, daerah_id) SELECT * FROM unnest($1::text[], $2::text[])
			ON CONFLICT (nama_mentah) DO UPDATE SET daerah_id = EXCLUDED.daerah_id`, names, ids)
		return err
	})
	if err != nil {
		return fmt.Errorf("rebuild aliases: %w", err)
	}
	return nil
}

// Fingerprint adalah id tebakan selesai dari model aktif milik owner, terurut dipisah koma; "" bila tidak ada.
func (s *Store) Fingerprint(ctx context.Context, owner string) (string, error) {
	var fp string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(string_agg(p.id::text, ',' ORDER BY p.id), '')
		FROM prediction_runs p JOIN training_runs t ON t.id = p.training_id
		WHERE t.is_active AND t.created_by = $1 AND p.status = 'done'`, owner).Scan(&fp)
	if err != nil {
		return "", fmt.Errorf("fingerprint: %w", err)
	}
	return fp, nil
}

// Load membaca semua daerah dan teks yang ditebak model aktif milik owner dengan tanggal di antara from dan to (inklusif).
// from nol berarti tanpa batas bawah. AllTimeTotal diisi tanpa batas bawah (tetap dibatasi `to`),
// sehingga sama dengan jumlah teks periode "semua".
func (s *Store) Load(ctx context.Context, owner string, from, to time.Time) (Raw, error) {
	var raw Raw
	rows, err := s.pool.Query(ctx, `
		SELECT id, nama, nama_pendek, provinsi, ST_AsGeoJSON(geom)::json->'coordinates' FROM daerah ORDER BY id`)
	if err != nil {
		return Raw{}, fmt.Errorf("load daerah: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r RegionRow
		var shape []byte
		if err := rows.Scan(&r.ID, &r.Nama, &r.Short, &r.Provinsi, &shape); err != nil {
			return Raw{}, fmt.Errorf("scan daerah: %w", err)
		}
		r.Shape = json.RawMessage(shape)
		raw.Regions = append(raw.Regions, r)
	}
	if err := rows.Err(); err != nil {
		return Raw{}, fmt.Errorf("load daerah: %w", err)
	}
	rows.Close()

	where := `tanggal BETWEEN $2 AND $3`
	args := []any{owner, from, to}
	if from.IsZero() {
		where = `tanggal IS NOT NULL AND tanggal <= $2`
		args = []any{owner, to}
	}
	trows, err := s.pool.Query(ctx, `
		SELECT teks, daerah_mentah, daerah_id, sumber, tanggal, kind, ARRAY(
			SELECT a.aspek FROM teks_aspek a WHERE a.run_id = v.run_id AND a.row_no = v.row_no ORDER BY a.aspek)
		FROM v_teks_aktif v WHERE user_id = $1 AND `+where+` ORDER BY tanggal DESC, run_id, row_no`, args...)
	if err != nil {
		return Raw{}, fmt.Errorf("load texts: %w", err)
	}
	defer trows.Close()
	for trows.Next() {
		var t TextRow
		if err := trows.Scan(&t.Teks, &t.DaerahMentah, &t.DaerahID, &t.Sumber, &t.Tanggal, &t.Kind, &t.Aspects); err != nil {
			return Raw{}, fmt.Errorf("scan text: %w", err)
		}
		raw.Texts = append(raw.Texts, t)
	}
	if err := trows.Err(); err != nil {
		return Raw{}, fmt.Errorf("load texts: %w", err)
	}
	trows.Close()
	if err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM v_teks_aktif WHERE user_id = $1 AND tanggal IS NOT NULL AND tanggal <= $2`,
		owner, to).Scan(&raw.AllTimeTotal); err != nil {
		return Raw{}, fmt.Errorf("count texts: %w", err)
	}
	return raw, nil
}
