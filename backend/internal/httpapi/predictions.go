package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/prediction"
)

// Tebakan model aktif: sumber label Ringkasan dan Peta Daerah. Pembuatannya dikerjakan prediction.Runner di latar;
// di sini hanya pembacaannya. Aturan: prompt/complex-problem/LABEL_DARI_MODEL_AKTIF.md.

// PredictionStore membaca tebakan (implementasi: prediction.Store).
type PredictionStore interface {
	List(ctx context.Context, owner string) ([]prediction.Run, error)
	ForDataset(ctx context.Context, datasetID string) ([]prediction.Stale, error)
	Pipeline(ctx context.Context, owner string) (prediction.Pipeline, error)
}

// activationProgress: rata-rata progres tebakan semua dataset untuk model yang sedang diaktifkan (0–100). Galat
// hanya dicatat: progres bukan alasan menggagalkan daftar training.
func activationProgress(ctx context.Context, store PredictionStore, jobs JobQueue, owner, trainingID string) int {
	if store == nil {
		return 0
	}
	runs, err := store.List(ctx, owner)
	if err != nil {
		slog.Error("activation progress", "err", err)
		return 0
	}
	sum, n := 0, 0
	for _, r := range runs {
		if r.TrainingID != trainingID {
			continue
		}
		n++
		if r.Status != prediction.StatusRunning {
			sum += 100
			continue
		}
		if r.JobID == "" {
			continue
		}
		st, ok, err := jobs.Get(ctx, r.JobID)
		if err != nil {
			slog.Error("get prediction job", "id", r.ID, "err", err)
			continue
		}
		if ok {
			sum += st.Progress
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

// datasetPredictionJSON adalah tebakan model aktif atas satu dataset (kartu Dataset).
type datasetPredictionJSON struct {
	Status  string        `json:"status"`
	Error   string        `json:"error"`
	Total   int           `json:"total"`
	Counts  runCountsJSON `json:"counts"`
	Skipped int           `json:"skipped"`
}

// activePredictions mengembalikan tebakan model aktif milik owner per id dataset.
func activePredictions(ctx context.Context, store PredictionStore, owner string) (map[string]*datasetPredictionJSON, error) {
	out := map[string]*datasetPredictionJSON{}
	if store == nil {
		return out, nil
	}
	runs, err := store.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if r.Active {
			out[r.DatasetID] = &datasetPredictionJSON{Status: r.Status, Error: r.Error, Total: r.Total,
				Counts: runCountsJSON{Pos: r.Pos, Neu: r.Neu, Neg: r.Neg}, Skipped: r.Skipped}
		}
	}
	return out, nil
}

type pipelineModelJSON struct {
	Version   int     `json:"version"`
	Confusion [][]int `json:"confusion"`
}

type pipelineJSON struct {
	Datasets          int                `json:"datasets"`
	Annotations       int                `json:"annotations"`
	Models            int                `json:"models"`
	Active            *pipelineModelJSON `json:"active"`
	Pending           int                `json:"pending"`
	Failed            int                `json:"failed"`
	ActivatingVersion *int               `json:"activating_version"`
}

// pipelineHandler: posisi akun di alur unggah → anotasi → training → model aktif, untuk arahan dan sumber label di
// Ringkasan dan Peta Daerah. Sengaja tanpa cache: berubah tanpa mengubah angka ringkasan.
func pipelineHandler(store PredictionStore) func(http.ResponseWriter, *http.Request, auth.User) {
	return func(w http.ResponseWriter, r *http.Request, user auth.User) {
		p, err := store.Pipeline(r.Context(), user.ID)
		if err != nil {
			dbError(w, "pipeline", err)
			return
		}
		out := pipelineJSON{Datasets: p.Datasets, Annotations: p.Annotations, Models: p.Models, Pending: p.Pending,
			Failed: p.Failed, ActivatingVersion: p.ActivatingVersion}
		if p.ActiveVersion != nil {
			out.Active = &pipelineModelJSON{Version: *p.ActiveVersion, Confusion: p.Confusion}
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// SyncLoop mengimpor hasil anotasi dan training yang selesai di worker setiap interval sampai ctx selesai, jadi
// hasilnya tersimpan walau tidak ada halaman yang dibuka.
func SyncLoop(ctx context.Context, d Deps, interval time.Duration) {
	an, tr := newAnnotationHandlers(d), newTrainingHandlers(d)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		an.syncRunning(ctx)
		tr.syncRunning(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
