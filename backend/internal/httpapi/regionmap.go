package httpapi

import (
	"net/http"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/regionmap"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
)

// regionMap: isi halaman Peta Daerah dari data yang sama dengan ringkasan. Aturan: prompt/Feature-BE/MAP.md.
func (h *summaryHandlers) regionMap(w http.ResponseWriter, r *http.Request, user auth.User) {
	k, ok := summary.ParsePeriod(r.URL.Query().Get("periode"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_period", "periode harus 30, 90, 365, atau semua")
		return
	}
	body, err := h.cachedJSON(r.Context(), user.ID, k, regionmap.CacheKey,
		func(raw summary.Raw, now time.Time) any { return regionmap.Build(raw, now, k) })
	if err != nil {
		dbError(w, "region map", err)
		return
	}
	writeRawJSON(w, body)
}
