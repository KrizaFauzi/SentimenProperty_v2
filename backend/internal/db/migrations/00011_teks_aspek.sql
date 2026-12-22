-- +goose Up
-- Aspek yang disebut tiap teks (regex, internal/parseraspek); satu teks bisa punya beberapa aspek atau tanpa aspek.
-- Sentimen aspek = label teksnya (annotation_texts.kind). Aturan: prompt/Feature-BE/ASPEK.md.
CREATE TABLE teks_aspek (
	run_id uuid NOT NULL,
	row_no int NOT NULL,
	aspek text NOT NULL,
	PRIMARY KEY (run_id, row_no, aspek),
	FOREIGN KEY (run_id, row_no) REFERENCES annotation_texts (run_id, row_no) ON DELETE CASCADE
);
-- parseraspek.Version saat aspek hasil ini dibaca; berbeda dari versi aplikasi = dibaca ulang saat backend start.
ALTER TABLE annotation_runs ADD COLUMN aspek_version text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE annotation_runs DROP COLUMN aspek_version;
DROP TABLE teks_aspek;
