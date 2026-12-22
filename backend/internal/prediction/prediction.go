// Package prediction menyimpan tebakan sentimen model terlatih (tabel prediction_runs + prediction_texts): satu
// baris per model per dataset. Hanya tebakan model aktif (dan model yang sedang diaktifkan) yang disimpan; dari
// sinilah Ringkasan dan Peta Daerah mendapat label. Aturan: prompt/complex-problem/LABEL_DARI_MODEL_AKTIF.md.
package prediction

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/parseraspek"
)

// Nilai kolom status.
const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

var (
	ErrNotFound = errors.New("prediction: tidak ditemukan")
	// ErrBadData: Postgres menolak isi hasil; mencoba lagi tidak menolong.
	ErrBadData = errors.New("prediction: isi hasil ditolak database")
)

// Run adalah satu baris prediction_runs.
type Run struct {
	ID, TrainingID, DatasetID     string
	DatasetKey                    string // storage_key CSV datasetnya
	Status, Error, JobID          string
	Total, Pos, Neu, Neg, Skipped int
	Active                        bool // modelnya sedang aktif (false = sedang diaktifkan)
}

// Stale adalah tebakan yang barisnya (akan) dihapus: job-nya perlu dibatalkan dan file hasilnya dibuang.
type Stale struct{ ID, JobID string }

// Row adalah satu baris JSONL yang ditulis ml-worker (ml/src/ml/predict.py). Kind nil = tidak bisa ditebak.
type Row struct {
	RowNo   int     `json:"row_no"`
	Teks    string  `json:"teks"`
	Daerah  string  `json:"daerah"`
	Sumber  string  `json:"sumber"`
	Tanggal string  `json:"tanggal"`
	Kind    *string `json:"kind"`
}

// ParseRows membaca JSONL hasil worker; baris kosong dilewati, label di luar pos/neu/neg ditolak.
func ParseRows(body []byte) ([]Row, error) {
	var out []Row
	for i, line := range bytes.Split(body, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var r Row
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("baris %d: %w", i+1, err)
		}
		if r.Kind != nil && *r.Kind != "pos" && *r.Kind != "neu" && *r.Kind != "neg" {
			return nil, fmt.Errorf("baris %d: label %q tidak dikenal", i+1, *r.Kind)
		}
		out = append(out, r)
	}
	return out, nil
}

// ResultKey adalah kunci JSONL sementara di bucket datasets (dihapus setelah diimpor).
func ResultKey(id string) string { return "predictions/" + id + ".jsonl" }

// AliasResolver memetakan nama daerah mentah ke id daerah standar (parserdaerah.Parser).
type AliasResolver interface {
	Parse(raw string) (string, bool)
}

// aliasRows mengembalikan nama daerah mentah unik (urut kemunculan) beserta id hasil parse; ids[i] nil bila
// tidak dikenali. Nama yang kosong setelah TrimSpace dilewati.
func aliasRows(rows []Row, r AliasResolver) (names []string, ids []*string) {
	seen := map[string]bool{}
	for _, row := range rows {
		name := noNul(row.Daerah)
		if strings.TrimSpace(name) == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
		if id, ok := r.Parse(name); ok {
			ids = append(ids, &id)
		} else {
			ids = append(ids, nil)
		}
	}
	return names, ids
}

// aspectText adalah satu teks yang akan dibaca aspeknya.
type aspectText struct {
	RowNo int
	Teks  string
}

// aspectRows menyusun baris teks_aspek satu hasil: satu baris per aspek yang disebut tiap teks.
func aspectRows(runID string, texts []aspectText) [][]any {
	var out [][]any
	for _, t := range texts {
		for _, a := range parseraspek.Parse(t.Teks) {
			out = append(out, []any{runID, t.RowNo, a})
		}
	}
	return out
}

// noNul membuang karakter NUL yang tidak bisa disimpan di kolom text Postgres.
func noNul(v string) string { return strings.ReplaceAll(v, "\x00", "") }
