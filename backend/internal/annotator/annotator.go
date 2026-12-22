// Package annotator menyimpan model Hugging Face penanda sentimen. Daftar model per akun ada di tabel
// model_anotator; file modelnya (satu salinan per repo + revisi, di SeaweedFS) dipakai bersama semua akun dan
// dicatat di model_files. Paket ini hanya metadata. Aturan: prompt/Feature-BE/MODEL_DATASET.md.
package annotator

import (
	"errors"
	"sort"
	"strconv"
	"time"
)

// Nilai kolom status.
const (
	StatusDownloading = "downloading"
	StatusReady       = "ready"
	StatusFailed      = "failed"
)

var (
	ErrDuplicate   = errors.New("annotator: repo sudah ada")
	ErrNotFound    = errors.New("annotator: model tidak ditemukan")
	ErrDownloading = errors.New("annotator: file sedang diunduh")
)

// Label adalah satu label keluaran model (id2label).
type Label struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Model adalah satu model di daftar satu akun (model_anotator) beserta file bersamanya (model_files): status,
// ukuran, job, dan galat berasal dari file, jadi sama untuk semua akun yang memakainya.
type Model struct {
	ID, Repo, Revision, PipelineTag, ModelType, License, WeightsFormat string
	// OwnerID = model_anotator.added_by; FileID = model_files.id.
	OwnerID, FileID string
	// Labels urut menurut ID.
	Labels []Label
	// LabelMap = pemetaan label terakhir yang dipakai di Anotasi (label asli → pos|neu|neg|ignore); isian awal saja.
	LabelMap      map[string]string
	SizeBytes     int64
	FileCount     int
	StorageKey    string
	Status, Error string
	JobID         string
	AddedByName   string // "" bila penambahnya sudah dihapus
	CreatedAt     time.Time
	DownloadedAt  *time.Time
}

// NewModel adalah hasil pemeriksaan Hugging Face untuk file baru (status downloading, tanpa job). Lokasi file =
// StorageKey(Repo, Revision).
type NewModel struct {
	Repo, Revision, PipelineTag, ModelType, License, WeightsFormat string
	// Labels = id2label mentah dari config.json.
	Labels    map[string]string
	SizeBytes int64
}

// StorageKey adalah prefix objek model di bucket models.
func StorageKey(repo, revision string) string {
	return "annotators/" + repo + "/" + revision + "/"
}

// sortLabels mengubah id2label menjadi daftar urut menurut id. Kunci bukan angka dibuang.
func sortLabels(m map[string]string) []Label {
	out := make([]Label, 0, len(m))
	for k, v := range m {
		id, err := strconv.Atoi(k)
		if err != nil {
			continue
		}
		out = append(out, Label{ID: id, Name: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
