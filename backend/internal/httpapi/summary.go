package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
)

// Ringkasan dashboard dari hasil anotasi aktif. Aturan: prompt/Feature-BE/DASHBOARD.md.

const summaryCacheTTL = 24 * time.Hour

// SummaryStore membaca data mentah ringkasan (implementasi: summary.Store).
type SummaryStore interface {
	Fingerprint(ctx context.Context, owner string) (string, error)
	Load(ctx context.Context, owner string, from, to time.Time) (summary.Raw, error)
}

// SummaryCache menyimpan respons JSON; nil = tanpa cache (implementasi: summary.RedisCache).
type SummaryCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
}

type summaryHandlers struct {
	store SummaryStore
	cache SummaryCache
	now   func() time.Time
}

func newSummaryHandlers(d Deps) *summaryHandlers {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &summaryHandlers{store: d.Summary, cache: d.SummaryCache, now: now}
}

func (h *summaryHandlers) get(w http.ResponseWriter, r *http.Request, user auth.User) {
	k, ok := summary.ParsePeriod(r.URL.Query().Get("periode"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_period", "periode harus 30, 90, 365, atau semua")
		return
	}
	aspect, ok := aspectParam(w, r)
	if !ok {
		return
	}
	body, err := h.summaryJSON(r.Context(), user.ID, k, aspect)
	if err != nil {
		dbError(w, "summary", err)
		return
	}
	writeRawJSON(w, body)
}

// regions: satu halaman peringkat daerah (10 baris), dari JSON ringkasan yang sama dengan get
// (cache yang sama, jadi peringkat cocok dengan peta).
func (h *summaryHandlers) regions(w http.ResponseWriter, r *http.Request, user auth.User) {
	q := r.URL.Query()
	k, ok := summary.ParsePeriod(q.Get("periode"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_period", "periode harus 30, 90, 365, atau semua")
		return
	}
	aspect, ok := aspectParam(w, r)
	if !ok {
		return
	}
	page := 1
	if v := q.Get("page"); v != "" {
		n, ok := queryInt(v)
		if !ok || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid_page", "page harus bilangan bulat ≥ 1")
			return
		}
		page = n
	}
	body, err := h.summaryJSON(r.Context(), user.ID, k, aspect)
	if err != nil {
		dbError(w, "summary regions", err)
		return
	}
	var s struct {
		Regions []summary.Region `json:"regions"`
	}
	if err := json.Unmarshal(body, &s); err != nil {
		dbError(w, "summary regions decode", err)
		return
	}
	p := summary.PageRegions(summary.Rank(s.Regions), page, q.Get("daerah"))
	p.Period = string(k)
	writeJSON(w, http.StatusOK, p)
}

// aspectParam membaca `?aspek=` (kosong = semua aspek); nama tidak dikenal → 400 dan false.
func aspectParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	aspect, ok := summary.ParseAspect(r.URL.Query().Get("aspek"))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_aspect", "aspek tidak dikenal")
	}
	return aspect, ok
}

// summaryJSON: JSON ringkasan periode k milik owner, disaring ke aspect ("" = semua).
func (h *summaryHandlers) summaryJSON(ctx context.Context, owner string, k summary.PeriodKey, aspect string) ([]byte, error) {
	return h.cachedJSON(ctx, owner, k,
		func(owner, fingerprint string, now time.Time, k summary.PeriodKey) string {
			return summary.AspectCacheKey(owner, fingerprint, now, k, aspect)
		},
		func(raw summary.Raw, now time.Time) any { return summary.BuildAspect(raw, now, k, aspect) })
}

// cachedJSON: JSON periode k milik owner dari cache Redis (key dari cacheKey), atau dihitung dengan build lalu
// disimpan ke cache. Galat cache hanya dicatat; galat DB dikembalikan.
func (h *summaryHandlers) cachedJSON(ctx context.Context, owner string, k summary.PeriodKey,
	cacheKey func(owner, fingerprint string, now time.Time, k summary.PeriodKey) string,
	build func(raw summary.Raw, now time.Time) any,
) ([]byte, error) {
	now := h.now()
	fp, err := h.store.Fingerprint(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("summary fingerprint: %w", err)
	}
	key := cacheKey(owner, fp, now, k)
	if h.cache != nil {
		body, ok, err := h.cache.Get(ctx, key)
		if err != nil {
			slog.Warn("summary cache get", "err", err)
		} else if ok {
			return body, nil
		}
	}
	from, to := summary.Period(now, k)
	raw, err := h.store.Load(ctx, owner, from, to)
	if err != nil {
		return nil, fmt.Errorf("summary load: %w", err)
	}
	body, err := json.Marshal(build(raw, now))
	if err != nil {
		return nil, fmt.Errorf("summary marshal: %w", err)
	}
	if h.cache != nil {
		if err := h.cache.Set(ctx, key, body, summaryCacheTTL); err != nil {
			slog.Warn("summary cache set", "err", err)
		}
	}
	return body, nil
}

func writeRawJSON(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(body); err != nil {
		slog.Error("write json response", "err", err)
	}
}
