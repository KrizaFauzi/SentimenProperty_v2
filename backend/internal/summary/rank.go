package summary

import (
	"math"
	"sort"
)

// Aturan sentimen ini salinan frontend/src/lib/sentiment.ts (MIN_TEXTS, THRESHOLD, score, classify) dan
// urutan peringkat salinan rankRegions di frontend/src/lib/features/dashboard/dashboard.ts.
// Ubah keduanya sekaligus; tabel classifyCases di rank_test.go dan dashboard.test.ts menjaga kesamaannya.

const (
	// MinTexts: di bawah jumlah teks ini sebuah daerah "Data kurang" (= MIN_TEXTS).
	MinTexts = 15
	// Threshold: skor di atas +ambang positif, di bawah −ambang negatif (= THRESHOLD).
	Threshold = 0.1
	// RegionPageSize: baris per halaman peringkat daerah.
	RegionPageSize = 10
)

// Score = (pos − neg) / total; 0 bila total 0.
func Score(c Counts) float64 {
	t := c.Pos + c.Neu + c.Neg
	if t == 0 {
		return 0
	}
	return float64(c.Pos-c.Neg) / float64(t)
}

// Classify memberi "pos", "neu", "neg", atau "nodata" (kurang dari MinTexts teks).
func Classify(c Counts) string {
	if c.Pos+c.Neu+c.Neg < MinTexts {
		return "nodata"
	}
	// Dibulatkan 6 desimal seperti Math.round di sentiment.ts, agar 0,1 hasil pembagian float tidak
	// jatuh ke sisi yang salah.
	s := math.Floor(Score(c)*1e6+0.5) / 1e6
	switch {
	case s > Threshold:
		return "pos"
	case s < -Threshold:
		return "neg"
	}
	return "neu"
}

// RankedRegion adalah satu baris peringkat daerah.
type RankedRegion struct {
	Rank  int     `json:"rank"` // 1-based, posisi di seluruh peringkat
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Total int     `json:"total"`
	Score float64 `json:"score"`
	Kind  string  `json:"kind"`
}

// Rank mengurutkan daerah yang punya teks: "Data kurang" selalu di bawah, lalu skor terendah dulu.
// Skor sama → urutan masukan.
func Rank(regions []Region) []RankedRegion {
	out := make([]RankedRegion, 0, len(regions))
	for _, r := range regions {
		t := r.Counts.Pos + r.Counts.Neu + r.Counts.Neg
		if t == 0 {
			continue
		}
		out = append(out, RankedRegion{ID: r.ID, Name: r.Name, Total: t, Score: Score(r.Counts), Kind: Classify(r.Counts)})
	}
	sort.SliceStable(out, func(a, b int) bool {
		na, nb := out[a].Kind == "nodata", out[b].Kind == "nodata"
		if na != nb {
			return nb
		}
		return out[a].Score < out[b].Score
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}

// RegionPage adalah satu halaman peringkat daerah (GET /api/summary/regions).
type RegionPage struct {
	Period     string         `json:"period"`
	Page       int            `json:"page"`
	PageSize   int            `json:"pageSize"`
	Total      int            `json:"total"`
	TotalPages int            `json:"totalPages"`
	Items      []RankedRegion `json:"items"`
}

// PageRegions memotong peringkat menjadi halaman RegionPageSize baris. page dijepit ke 1..TotalPages
// (data bisa menyusut di antara request). focus = id daerah: bila ada di peringkat, halamannya yang
// dikembalikan (mengalahkan page). Period diisi pemanggil.
func PageRegions(ranked []RankedRegion, page int, focus string) RegionPage {
	n := len(ranked)
	pages := (n + RegionPageSize - 1) / RegionPageSize
	if focus != "" {
		for i, r := range ranked {
			if r.ID == focus {
				page = i/RegionPageSize + 1
				break
			}
		}
	}
	page = max(1, min(page, pages))
	start := min((page-1)*RegionPageSize, n)
	end := min(start+RegionPageSize, n)
	items := make([]RankedRegion, end-start)
	copy(items, ranked[start:end])
	return RegionPage{Page: page, PageSize: RegionPageSize, Total: n, TotalPages: pages, Items: items}
}
