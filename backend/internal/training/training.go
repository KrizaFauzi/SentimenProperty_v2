// Package training menyimpan percobaan training model klasifikasi (tabel training_runs) dan membaca data
// latihnya dari hasil anotasi. Aturan: prompt/Feature-BE/TRAINING.md.
package training

import (
	"encoding/json"
	"errors"
	"time"
)

// Nilai kolom status.
const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

// MinPerLabel adalah jumlah teks minimal per label agar training boleh jalan.
const MinPerLabel = 10

var (
	ErrNotFound   = errors.New("training: tidak ditemukan")
	ErrBusy       = errors.New("training: ada training lain yang berjalan")
	ErrNotRunning = errors.New("training: tidak sedang berjalan")
	ErrNotDone    = errors.New("training: belum selesai")
	ErrBadResult  = errors.New("training: hasil worker rusak")
)

// Preprocess adalah sakelar preprocessing (salinan pilihan pengguna).
type Preprocess struct {
	CaseFolding  bool `json:"caseFolding"`
	CleanSymbols bool `json:"cleanSymbols"`
	Stopwords    bool `json:"stopwords"`
	Lemmatize    bool `json:"lemmatize"`
}

// Nilai kolom activation selain "" (tidak sedang diaktifkan).
const (
	ActivationRunning = "running"
	ActivationFailed  = "failed"
)

// Run adalah satu baris training_runs.
type Run struct {
	ID, DatasetID, FileName, AnnotationRunID string
	OwnerID                                  string // created_by = pemilik datasetnya
	AnnotationNumber                         int
	Algorithm, Library                       string
	Preprocess                               Preprocess
	Status, Error, JobID                     string
	Version, TrainCount, TestCount           *int
	IsActive                                 bool // paling banyak satu per akun
	// Activation: "" | ActivationRunning (dataset sedang ditebak, belum aktif) | ActivationFailed.
	Activation, ActivationError string
	Confusion                   [][]int
	ArtifactKey                 string
	CreatedAt                   time.Time
	FinishedAt                  *time.Time
}

// NewRun adalah isian untuk Store.Create.
type NewRun struct {
	DatasetID, AnnotationRunID, Algorithm, Library string
	Preprocess                                     Preprocess
	CreatedBy                                      string
}

// Result adalah isi result.json yang ditulis worker.
type Result struct {
	Train, Test int
	Confusion   [][]int
}

// ParseResult membaca result.json: matriks 3x3 non-negatif yang jumlahnya sama dengan Test.
func ParseResult(body []byte) (Result, error) {
	var raw struct {
		Train     int     `json:"train"`
		Test      int     `json:"test"`
		Confusion [][]int `json:"confusion"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Result{}, ErrBadResult
	}
	if raw.Train < 0 || raw.Test < 0 || len(raw.Confusion) != 3 {
		return Result{}, ErrBadResult
	}
	sum := 0
	for _, row := range raw.Confusion {
		if len(row) != 3 {
			return Result{}, ErrBadResult
		}
		for _, v := range row {
			if v < 0 {
				return Result{}, ErrBadResult
			}
			sum += v
		}
	}
	if sum != raw.Test {
		return Result{}, ErrBadResult
	}
	return Result{Train: raw.Train, Test: raw.Test, Confusion: raw.Confusion}, nil
}

// Source adalah dataset yang punya hasil anotasi selesai.
type Source struct {
	DatasetID, FileName string
	HasRegion           bool
	Runs                []SourceRun
}

// SourceRun adalah satu hasil anotasi selesai.
type SourceRun struct {
	ID            string
	Number        int
	ModelRepo     string
	FinishedAt    *time.Time
	Pos, Neu, Neg int
}

// DataRow adalah satu teks berlabel (baris data.jsonl dan contoh pratinjau).
type DataRow struct {
	RowNo int    `json:"row_no"`
	Teks  string `json:"teks"`
	Kind  string `json:"kind"`
}

// Kunci objek di SeaweedFS.
func DataKey(id string) string        { return "trainings/" + id + "/data.jsonl" }
func DataPrefix(id string) string     { return "trainings/" + id + "/" }
func ArtifactPrefix(id string) string { return "trained/" + id + "/" }
func ResultKey(id string) string      { return "trained/" + id + "/result.json" }
