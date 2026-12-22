package summary

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

// Kasus yang sama dipakai di frontend/src/lib/features/dashboard/dashboard.test.ts ("classify sama dengan Go").
// Ubah keduanya sekaligus.
var classifyCases = []struct {
	c    Counts
	want string
}{
	{Counts{0, 0, 0}, "nodata"},
	{Counts{14, 0, 0}, "nodata"},
	{Counts{15, 0, 0}, "pos"},
	{Counts{2, 18, 0}, "neu"}, // skor tepat 0,1
	{Counts{0, 18, 2}, "neu"}, // skor tepat −0,1
	{Counts{3, 17, 0}, "pos"}, // 0,15
	{Counts{0, 17, 3}, "neg"}, // −0,15
	{Counts{3, 16, 1}, "neu"}, // 0,1 lewat pembagian float
}

func TestClassifyMatchesFrontend(t *testing.T) {
	for _, tc := range classifyCases {
		if got := Classify(tc.c); got != tc.want {
			t.Errorf("Classify(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestScore(t *testing.T) {
	if got := Score(Counts{3, 16, 1}); math.Abs(got-0.1) > 1e-9 {
		t.Errorf("Score = %v, want 0.1", got)
	}
	if got := Score(Counts{}); got != 0 {
		t.Errorf("Score(kosong) = %v, want 0", got)
	}
}

func reg(id string, c Counts) Region { return Region{ID: id, Name: "Daerah " + id, Counts: c} }

func ids(rs []RankedRegion) string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return strings.Join(out, ",")
}

func TestRankSkipsEmptyAndPutsNodataLast(t *testing.T) {
	got := Rank([]Region{
		reg("A", Counts{0, 0, 0}),
		reg("B", Counts{5, 0, 0}),
		reg("C", Counts{0, 10, 10}),
		reg("D", Counts{10, 10, 0}),
		reg("E", Counts{0, 15, 5}),
		reg("F", Counts{1, 0, 0}),
	})
	if s := ids(got); s != "C,E,D,B,F" {
		t.Fatalf("urutan = %s, want C,E,D,B,F", s)
	}
	for i, r := range got {
		if r.Rank != i+1 {
			t.Errorf("%s: Rank = %d, want %d", r.ID, r.Rank, i+1)
		}
	}
	if c := got[0]; c.Total != 20 || c.Kind != "neg" || math.Abs(c.Score+0.5) > 1e-9 || c.Name != "Daerah C" {
		t.Errorf("C = %+v", c)
	}
	if b := got[3]; b.Kind != "nodata" || b.Total != 5 {
		t.Errorf("B = %+v", b)
	}
}

func TestRankTiesKeepInputOrder(t *testing.T) {
	got := Rank([]Region{reg("Y", Counts{0, 10, 10}), reg("X", Counts{0, 10, 10}), reg("Z", Counts{0, 20, 0})})
	if s := ids(got); s != "Y,X,Z" {
		t.Fatalf("urutan = %s, want Y,X,Z", s)
	}
}

// ranked23 membuat 23 daerah yang sudah urut peringkat, id r01..r23.
func ranked23() []RankedRegion {
	out := make([]RankedRegion, 23)
	for i := range out {
		out[i] = RankedRegion{Rank: i + 1, ID: fmt.Sprintf("r%02d", i+1)}
	}
	return out
}

func TestPageRegions(t *testing.T) {
	tests := []struct {
		name              string
		page              int
		focus             string
		wantPage, wantLen int
		wantFirst         int
	}{
		{"halaman 1", 1, "", 1, 10, 1},
		{"halaman terakhir", 3, "", 3, 3, 21},
		{"dijepit ke terakhir", 9, "", 3, 3, 21},
		{"nol jadi 1", 0, "", 1, 10, 1},
		{"fokus pindah halaman", 1, "r15", 2, 10, 11},
		{"fokus tak dikenal", 2, "tidak-ada", 2, 10, 11},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := PageRegions(ranked23(), tc.page, tc.focus)
			if p.Page != tc.wantPage || p.PageSize != 10 || p.Total != 23 || p.TotalPages != 3 {
				t.Fatalf("page=%d size=%d total=%d pages=%d", p.Page, p.PageSize, p.Total, p.TotalPages)
			}
			if len(p.Items) != tc.wantLen || p.Items[0].Rank != tc.wantFirst {
				t.Fatalf("len=%d first=%d", len(p.Items), p.Items[0].Rank)
			}
		})
	}
}

func TestPageRegionsEmpty(t *testing.T) {
	p := PageRegions(nil, 1, "")
	if p.Page != 1 || p.TotalPages != 0 || p.Total != 0 || p.Items == nil {
		t.Fatalf("%+v", p)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"items":[]`) {
		t.Errorf("json = %s", b)
	}
}
