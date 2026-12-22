// Package dataset menyimpan metadata dataset CSV unggahan (tabel datasets).
// File CSV-nya ada di SeaweedFS (bucket datasets); paket ini hanya metadata.
package dataset

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("dataset: tidak ditemukan")

// Dataset adalah satu baris datasets.
type Dataset struct {
	ID, FileName, StorageKey      string
	SizeBytes                     int64
	Rows, Skipped                 int
	HasRegion, HasSource, HasDate bool
	OwnerID                       string // datasets.uploaded_by: pemilik dataset (dan hasil anotasi/training-nya)
	UploadedByName                string
	CreatedAt                     time.Time
}

// NewDataset adalah data untuk baris baru. ID dibuat pemanggil (dipakai juga untuk key objek).
type NewDataset struct {
	ID, FileName, StorageKey      string
	SizeBytes                     int64
	Rows, Skipped                 int
	HasRegion, HasSource, HasDate bool
	UploadedBy                    string // users.id
}

// StorageKey adalah key objek CSV di bucket datasets.
func StorageKey(id string) string {
	return id + ".csv"
}
