-- +goose Up
-- Daerah (kab/kota) dengan batas PostGIS, alias nama mentah → daerah, dan VIEW teks hasil anotasi aktif.
-- Aturan: prompt/Feature-BE/DASHBOARD.md ("Tabel daerah", "Tabel kedua daerah_alias", "VIEW v_teks_aktif").
-- Datanya diisi migrasi seed (00007_daerah_jatim.sql) dan parser Go (daerah_alias).
CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE daerah (
	-- Kode BPS kab/kota, mis. 3507.
	id text PRIMARY KEY,
	-- Nama standar BPS, mis. "Kabupaten Malang".
	nama text NOT NULL UNIQUE,
	nama_pendek text NOT NULL,
	provinsi text NOT NULL,
	kode_provinsi text NOT NULL,
	geom geometry(MultiPolygon, 4326) NOT NULL,
	label_at geometry(Point, 4326)
);

-- Nama daerah apa adanya dari dataset → daerah standar. Diisi hanya oleh parserdaerah (Go). NULL = tidak dikenali.
CREATE TABLE daerah_alias (
	nama_mentah text PRIMARY KEY,
	daerah_id text REFERENCES daerah(id)
);

-- Teks dari hasil anotasi aktif saja; satu-satunya tempat aturan is_active untuk dashboard.
CREATE VIEW v_teks_aktif AS
SELECT r.dataset_id, t.run_id, t.row_no, t.teks, t.daerah AS daerah_mentah, a.daerah_id,
       t.sumber, t.tanggal, t.kind
FROM annotation_runs r
JOIN annotation_texts t ON t.run_id = r.id
LEFT JOIN daerah_alias a ON a.nama_mentah = t.daerah
WHERE r.is_active AND t.kind IS NOT NULL;

-- +goose Down
DROP VIEW IF EXISTS v_teks_aktif;
DROP TABLE IF EXISTS daerah_alias;
DROP TABLE IF EXISTS daerah;
