// Package annotation menyimpan hasil anotasi (tabel annotation_runs + annotation_texts).
// Semua hasil disimpan dan hanya dipakai Training; Ringkasan dan Peta Daerah memakai tebakan model aktif
// (internal/prediction). Aturan: prompt/Feature-BE/hasil_anotasi.md.
package annotation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Nilai kolom status.
const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

// ChoiceIgnore = label yang diabaikan (kind NULL).
const ChoiceIgnore = "ignore"

var (
	ErrNotFound        = errors.New("annotation: hasil tidak ditemukan")
	ErrBusy            = errors.New("annotation: ada anotasi lain yang berjalan")
	ErrInvalidLabelMap = errors.New("annotation: pemetaan label tidak valid")
	ErrLabelMismatch   = errors.New("annotation: label model tidak ada di pemetaan")
	// ErrBadData: Postgres menolak isi hasil (mis. baris ganda, teks tak valid); mencoba lagi tidak menolong.
	ErrBadData = errors.New("annotation: isi hasil ditolak database")
)

// LabelMap memetakan label asli model ke pos|neu|neg|ignore.
type LabelMap map[string]string

var validChoice = map[string]bool{"pos": true, "neu": true, "neg": true, ChoiceIgnore: true}

// Validate: kunci persis sama dengan labels, nilai pos|neu|neg|ignore, minimal satu bukan ignore.
func (m LabelMap) Validate(labels []string) error {
	if len(m) != len(labels) {
		return ErrInvalidLabelMap
	}
	used := false
	for _, l := range labels {
		v, ok := m[l]
		if !ok || !validChoice[v] {
			return ErrInvalidLabelMap
		}
		used = used || v != ChoiceIgnore
	}
	if !used {
		return ErrInvalidLabelMap
	}
	return nil
}

// Kind menerjemahkan label asli: kind nil = diabaikan; ok=false bila label tidak ada di pemetaan.
func (m LabelMap) Kind(raw string) (kind *string, ok bool) {
	v, ok := m[raw]
	if !ok {
		return nil, false
	}
	if v == ChoiceIgnore {
		return nil, true
	}
	return &v, true
}

// Run adalah satu baris annotation_runs.
type Run struct {
	ID, DatasetID                 string
	OwnerID                       string  // created_by = pemilik datasetnya
	ModelID                       *string // nil bila model sudah dihapus
	ModelRepo, ModelRevision      string
	Number                        int
	LabelMap                      LabelMap
	Status, Error, JobID          string
	Total, Pos, Neu, Neg, Skipped int
	CreatedAt                     time.Time
	FinishedAt                    *time.Time
}

// NewRun adalah data untuk hasil baru (status running, tanpa job).
type NewRun struct {
	DatasetID, ModelID, ModelRepo, ModelRevision string
	LabelMap                                     LabelMap
	CreatedBy                                    string // users.id
}

// ResultRow adalah satu baris JSONL yang ditulis ml-worker (ml/src/ml/annotate.py).
type ResultRow struct {
	RowNo   int     `json:"row_no"`
	Teks    string  `json:"teks"`
	Daerah  string  `json:"daerah"`
	Sumber  string  `json:"sumber"`
	Tanggal string  `json:"tanggal"`
	Label   string  `json:"label"`
	Score   float64 `json:"score"`
}

// ParseResults membaca JSONL hasil worker; baris kosong dilewati.
func ParseResults(body []byte) ([]ResultRow, error) {
	var out []ResultRow
	for i, line := range bytes.Split(body, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var r ResultRow
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("baris %d: %w", i+1, err)
		}
		out = append(out, r)
	}
	return out, nil
}

// Text adalah satu baris annotation_texts.
type Text struct {
	RowNo                int
	Teks, Daerah, Sumber string
	Tanggal              *time.Time
	RawLabel             string
	Score                float32
	Kind                 *string // nil = diabaikan
}

// TextFilter menyaring daftar teks. Kind: "", pos, neu, neg, ignored.
type TextFilter struct {
	Kind          string
	Query         string
	Offset, Limit int
}

// Batas halaman daftar teks.
const (
	DefaultLimit = 100
	MaxLimit     = 500
)

// TextCounts mengikuti Query tapi bukan Kind (sama dengan annotationCounts() di frontend).
type TextCounts struct {
	All, Pos, Neu, Neg, Ignored int
}

// TextPage adalah satu halaman daftar teks. Total = jumlah yang cocok dengan Kind + Query.
type TextPage struct {
	Total  int
	Counts TextCounts
	Items  []Text
}
