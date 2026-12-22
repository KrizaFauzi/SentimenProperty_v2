//go:build integration

package summary

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/db"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/parserdaerah"
)

// Butuh Postgres + PostGIS dan DATABASE_URL ke DB test terpisah (sentimen_test), bukan DB dev.

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestSeedJatim(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)

	rows, err := pool.Query(ctx, `SELECT id, nama FROM daerah WHERE kode_provinsi = '35' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var list []parserdaerah.Daerah
	names := map[string]string{}
	for rows.Next() {
		var d parserdaerah.Daerah
		if err := rows.Scan(&d.ID, &d.Nama); err != nil {
			t.Fatal(err)
		}
		list = append(list, d)
		names[d.ID] = d.Nama
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(list) != 38 {
		t.Fatalf("jumlah daerah = %d, want 38", len(list))
	}
	if _, err := parserdaerah.New(list); err != nil {
		t.Fatalf("parserdaerah.New: %v", err)
	}
	var invalid int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM daerah WHERE NOT ST_IsValid(geom)`).Scan(&invalid); err != nil {
		t.Fatal(err)
	}
	if invalid != 0 {
		t.Fatalf("geometri tidak valid = %d, want 0", invalid)
	}
	if names["3507"] != "Kabupaten Malang" || names["3578"] != "Kota Surabaya" {
		t.Fatalf("nama 3507/3578 = %q/%q", names["3507"], names["3578"])
	}
}

func testParser(t *testing.T, s *Store) *parserdaerah.Parser {
	t.Helper()
	list, err := s.Daerah(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p, err := parserdaerah.New(list)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// newUser membuat akun uji dan menghapusnya (beserta datanya) setelah test.
func newUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `INSERT INTO users (google_sub, email, name)
		VALUES ('test-summary-' || gen_random_uuid()::text, gen_random_uuid()::text || '@example.invalid', 'Ani')
		RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id) })
	return id
}

// newRun membuat dataset + tebakan done milik owner (dari model aktif bila active) dan membersihkannya setelah test.
func newRun(t *testing.T, pool *pgxpool.Pool, owner string, active bool) string {
	t.Helper()
	ctx := context.Background()
	var ds, run string
	if err := pool.QueryRow(ctx, `INSERT INTO datasets (id, file_name, storage_key, size_bytes, rows, has_region, has_source,
		has_date, uploaded_by) VALUES (gen_random_uuid(), 'd.csv', gen_random_uuid()::text, 10, 3, true, true, true, $1)
		RETURNING id::text`, owner).Scan(&ds); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM datasets WHERE id = $1`, ds) })
	// Satu model (aktif atau tidak) per akun, dipakai bersama semua datasetnya.
	var model string
	err := pool.QueryRow(ctx, `SELECT id::text FROM training_runs WHERE created_by = $1 AND is_active = $2`, owner, active).
		Scan(&model)
	if errors.Is(err, pgx.ErrNoRows) {
		err = pool.QueryRow(ctx, `
			WITH a AS (
				INSERT INTO annotation_runs (dataset_id, model_repo, model_revision, number, label_map, status, created_by)
				VALUES ($1, 'o/m', 'rev', 1, '{}', 'done', $2) RETURNING id
			)
			INSERT INTO training_runs (dataset_id, annotation_run_id, algorithm, library, preprocess, status, is_active, created_by)
			SELECT $1, a.id, 'svm', 'sastrawi', '{}', 'done', $3, $2 FROM a RETURNING id::text`, ds, owner, active).Scan(&model)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO prediction_runs (training_id, dataset_id, status)
		VALUES ($1, $2, 'done') RETURNING id::text`, model, ds).Scan(&run); err != nil {
		t.Fatal(err)
	}
	return run
}

func addText(t *testing.T, pool *pgxpool.Pool, run string, rowNo int, daerah, tanggal, kind string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO prediction_texts (run_id, row_no, teks, daerah, sumber,
		tanggal, kind) VALUES ($1, $2::int, 'teks ' || $2::text, $3, 'Maps', NULLIF($4, '')::date, NULLIF($5, ''))`, run, rowNo, daerah, tanggal, kind); err != nil {
		t.Fatal(err)
	}
}

func cleanAliases(t *testing.T, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM daerah_alias WHERE nama_mentah = ANY($1)`, names)
	})
}

func TestRebuildAliases(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := NewStore(pool)
	run := newRun(t, pool, newUser(t, pool), false)
	addText(t, pool, run, 1, "Gresik", "2026-12-20", "pos")
	cleanAliases(t, pool, "Malang", "Gresik")
	if _, err := pool.Exec(ctx, `INSERT INTO daerah_alias VALUES ('Malang', '3507')
		ON CONFLICT (nama_mentah) DO UPDATE SET daerah_id = '3507'`); err != nil {
		t.Fatal(err)
	}
	if err := s.RebuildAliases(ctx, testParser(t, s)); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, err := pool.Query(ctx, `SELECT nama_mentah, daerah_id FROM daerah_alias WHERE nama_mentah IN ('Malang', 'Gresik')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n, id string
		if err := rows.Scan(&n, &id); err != nil {
			t.Fatal(err)
		}
		got[n] = id
	}
	if got["Malang"] != "3573" || got["Gresik"] != "3525" {
		t.Fatalf("alias = %v", got)
	}
}

func TestFingerprint(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := NewStore(pool)
	owner := newUser(t, pool)
	// Hasil aktif akun lain tidak ikut sidik jari.
	newRun(t, pool, newUser(t, pool), true)
	if fp, err := s.Fingerprint(ctx, owner); err != nil || fp != "" {
		t.Fatalf("fingerprint kosong = %q, %v", fp, err)
	}
	a := newRun(t, pool, owner, true)
	if fp, _ := s.Fingerprint(ctx, owner); fp != a {
		t.Fatalf("fingerprint = %q, want %q", fp, a)
	}
	b := newRun(t, pool, owner, true)
	ids := []string{a, b}
	sort.Strings(ids)
	if fp, _ := s.Fingerprint(ctx, owner); fp != strings.Join(ids, ",") {
		t.Fatalf("fingerprint = %q, want %q", fp, strings.Join(ids, ","))
	}
}

func TestLoadPerOwner(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := NewStore(pool)
	a, b := newUser(t, pool), newUser(t, pool)
	run := newRun(t, pool, a, true)
	addText(t, pool, run, 1, "Gresik", "2026-12-20", "pos")
	from, to := Period(time.Date(2026, 12, 20, 12, 0, 0, 0, WIB), PeriodAll)
	raw, err := s.Load(ctx, b, from, to)
	if err != nil || len(raw.Texts) != 0 || raw.AllTimeTotal != 0 || len(raw.Regions) != 38 {
		t.Fatalf("Load(B) texts=%d total=%d regions=%d err=%v", len(raw.Texts), raw.AllTimeTotal, len(raw.Regions), err)
	}
	if fp, err := s.Fingerprint(ctx, b); err != nil || fp != "" {
		t.Fatalf("Fingerprint(B) = %q, %v", fp, err)
	}
	if raw, err := s.Load(ctx, a, from, to); err != nil || len(raw.Texts) != 1 || raw.AllTimeTotal != 1 {
		t.Fatalf("Load(A) texts=%d total=%d err=%v", len(raw.Texts), raw.AllTimeTotal, err)
	}
}

func TestLoad(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := NewStore(pool)
	owner := newUser(t, pool)
	active := newRun(t, pool, owner, true)
	inactive := newRun(t, pool, owner, false)
	cleanAliases(t, pool, "Kab. Malang LoadTest")
	if _, err := pool.Exec(ctx, `INSERT INTO daerah_alias VALUES ('Kab. Malang LoadTest', '3507')
		ON CONFLICT (nama_mentah) DO UPDATE SET daerah_id = '3507'`); err != nil {
		t.Fatal(err)
	}
	n := "Kab. Malang LoadTest"
	addText(t, pool, active, 1, n, "2026-12-20", "pos")
	addText(t, pool, active, 2, n, "2026-11-21", "neg")
	addText(t, pool, active, 3, n, "2026-11-20", "neu")
	addText(t, pool, active, 4, n, "", "neu")
	addText(t, pool, active, 5, n, "2026-12-01", "")
	addText(t, pool, inactive, 1, n, "2026-12-10", "pos")
	addText(t, pool, active, 6, n, "2026-12-25", "pos")

	from, to := Period(time.Date(2026, 12, 20, 12, 0, 0, 0, WIB), Period30)
	raw, err := s.Load(ctx, owner, from, to)
	if err != nil {
		t.Fatal(err)
	}
	var mine []TextRow
	for _, tx := range raw.Texts {
		if tx.DaerahMentah == n {
			mine = append(mine, tx)
		}
	}
	if len(mine) != 2 {
		t.Fatalf("texts = %d, want 2: %+v", len(mine), mine)
	}
	if mine[0].Kind != "pos" || mine[0].Tanggal.Format(time.DateOnly) != "2026-12-20" || mine[1].Kind != "neg" || mine[1].Tanggal.Format(time.DateOnly) != "2026-11-21" {
		t.Fatalf("urutan/tanggal salah: %+v", mine)
	}
	if mine[0].DaerahID == nil || *mine[0].DaerahID != "3507" {
		t.Fatalf("DaerahID = %v", mine[0].DaerahID)
	}
	if len(raw.Regions) != 38 {
		t.Fatalf("regions = %d, want 38", len(raw.Regions))
	}
	// from nol: tanpa batas bawah, teks lama ikut, tanpa tanggal tetap tidak.
	allRaw, err := s.Load(ctx, owner, time.Time{}, to)
	if err != nil {
		t.Fatal(err)
	}
	var allMine int
	for _, tx := range allRaw.Texts {
		if tx.DaerahMentah == n {
			allMine++
		}
	}
	if allMine != 3 {
		t.Fatalf("from nol: texts = %d, want 3", allMine)
	}
	if allRaw.AllTimeTotal < 3 || allRaw.AllTimeTotal != raw.AllTimeTotal || allRaw.AllTimeTotal != len(allRaw.Texts) {
		t.Fatalf("AllTimeTotal = %d / %d, texts = %d", allRaw.AllTimeTotal, raw.AllTimeTotal, len(allRaw.Texts))
	}
	var coords []any
	if err := json.Unmarshal(raw.Regions[0].Shape, &coords); err != nil || len(coords) == 0 {
		t.Fatalf("shape tidak valid: %v", err)
	}
}
