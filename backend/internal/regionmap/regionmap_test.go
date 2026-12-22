package regionmap

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
)

var now = time.Date(2026, 12, 20, 9, 0, 0, 0, summary.WIB)

func text(teks, daerahID, tanggal, kind string) summary.TextRow {
	d, err := time.Parse(time.DateOnly, tanggal)
	if err != nil {
		panic(err)
	}
	t := summary.TextRow{Teks: teks, Tanggal: d, Kind: kind}
	if daerahID != "" {
		t.DaerahID = &daerahID
	}
	return t
}

// sampleRaw: teks urut tanggal turun, seperti summary.Store.Load.
func sampleRaw() summary.Raw {
	return summary.Raw{
		AllTimeTotal: 9,
		Regions: []summary.RegionRow{
			{ID: "3507", Nama: "Kabupaten Malang", Short: "Kab. Malang", Provinsi: "Jawa Timur", Shape: json.RawMessage(`[[[1,2]]]`)},
			{ID: "3573", Nama: "Kota Malang", Short: "Malang", Provinsi: "Jawa Timur", Shape: json.RawMessage(`[]`)},
			{ID: "3578", Nama: "Kota Surabaya", Short: "Surabaya", Provinsi: "Jawa Timur", Shape: json.RawMessage(`[]`)},
		},
		Texts: []summary.TextRow{
			text("tanpa daerah", "", "2026-12-20", "neg"),
			text("m1", "3507", "2026-12-19", "pos"),
			text("s1", "3578", "2026-12-18", "neg"),
			text("m2", "3507", "2026-12-17", "pos"),
			text("m3", "3507", "2026-12-16", "neu"),
			text("m4", "3507", "2026-12-15", "neg"),
			text("id asing", "9999", "2026-12-14", "pos"),
			text("label asing", "3507", "2026-12-13", "lain"),
		},
	}
}

func words(list []Text) string {
	var out []string
	for _, t := range list {
		out = append(out, t.Text)
	}
	return strings.Join(out, ",")
}

func TestBuildCountsAndTexts(t *testing.T) {
	m := Build(sampleRaw(), now, summary.Period30)
	if m.Area != "Jawa Timur" || m.Period != "30" || m.AllTimeTotal != 9 || m.PeriodLabel != "21 Nov – 20 Des 2026" {
		t.Fatalf("meta %+v", m)
	}
	if len(m.Regions) != 3 || m.Regions[0].ID != "3507" || m.Regions[0].Name != "Kabupaten Malang" ||
		m.Regions[0].Short != "Kab. Malang" || string(m.Regions[0].Shape) != `[[[1,2]]]` {
		t.Fatalf("regions %+v", m.Regions)
	}
	if c := m.Regions[0].Counts; c != (summary.Counts{Pos: 2, Neu: 1, Neg: 1}) {
		t.Fatalf("counts %+v", c)
	}
	// Paling banyak 3 contoh, terbaru dulu.
	if got := words(m.Regions[0].Texts); got != "m1,m2,m3" {
		t.Fatalf("contoh daerah %s", got)
	}
	if got := words(m.AreaTexts); got != "m1,s1,m2" {
		t.Fatalf("contoh area %s (teks tanpa daerah tidak boleh ikut)", got)
	}
	a := m.AreaTexts[1]
	if a.RegionID != "3578" || a.Date != "2026-12-18" || a.Kind != "neg" || a.ID == m.AreaTexts[0].ID {
		t.Fatalf("areaTexts[1] %+v", a)
	}
	// Tanpa daerah + id daerah yang tidak ada di tabel.
	if m.Unmatched != (summary.Counts{Pos: 1, Neg: 1}) {
		t.Fatalf("unmatched %+v", m.Unmatched)
	}
}

func TestBuildAspects(t *testing.T) {
	raw := sampleRaw()
	with := func(teks, kind string, aspects ...string) summary.TextRow {
		r := text(teks, "3507", "2026-12-10", kind)
		r.Aspects = aspects
		return r
	}
	raw.Texts = append(raw.Texts,
		with("b1", "neg", "Banjir", "Harga"), with("b2", "pos", "Banjir"), with("b3", "neg", "Banjir"),
		with("b4", "neg", "Banjir"), with("h2", "neu", "Harga"), with("asing", "pos", "Tidak ada"))
	m := Build(raw, now, summary.Period30)
	cell := func(region int, name string) summary.Counts {
		for i, n := range m.Aspects {
			if n == name {
				return m.Regions[region].Cells[i]
			}
		}
		t.Fatalf("aspek %s tidak ada di %v", name, m.Aspects)
		return summary.Counts{}
	}
	if c := cell(0, "Banjir"); c != (summary.Counts{Pos: 1, Neg: 3}) {
		t.Errorf("banjir %+v", c)
	}
	if c := cell(0, "Harga"); c != (summary.Counts{Neu: 1, Neg: 1}) {
		t.Errorf("harga %+v", c)
	}
	if c := cell(1, "Banjir"); c != (summary.Counts{}) {
		t.Errorf("daerah lain %+v", c)
	}
	// 3 terbaru dari semua teks + 3 terbaru tiap aspek, tanpa ganda; b4 (Banjir ke-4) tidak ikut.
	if got := words(m.Regions[0].Texts); got != "m1,m2,m3,b1,b2,b3,h2" {
		t.Errorf("contoh daerah %s", got)
	}
	if got := words(m.AreaTexts); got != "m1,s1,m2,b1,b2,b3,h2" {
		t.Errorf("contoh area %s", got)
	}
	// m1–m4, s1, dan "asing" (aspek tak dikenal = tanpa aspek).
	if m.NoAspect != 6 {
		t.Errorf("noAspect %d", m.NoAspect)
	}
}

func TestBuildEmptyListsAreArrays(t *testing.T) {
	raw := sampleRaw()
	raw.Texts = nil
	b, err := json.Marshal(Build(raw, now, summary.Period30))
	if err != nil {
		t.Fatal(err)
	}
	// Daftar aspek selalu lengkap; `cells` sepanjang daftar itu walau tanpa teks.
	for _, want := range []string{`"aspects":["Banjir",`, `"areaTexts":[]`, `"cells":[{"pos":0,"neu":0,"neg":0},`, `"texts":[]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("tidak ada %s di %s", want, b)
		}
	}
	if b, _ := json.Marshal(Build(summary.Raw{}, now, summary.PeriodAll)); !strings.Contains(string(b), `"regions":[]`) {
		t.Errorf("regions harus [] : %s", b)
	}
}

// Angka Peta Daerah harus sama dengan Ringkasan untuk data dan periode yang sama.
func TestBuildMatchesSummary(t *testing.T) {
	for _, k := range []summary.PeriodKey{summary.Period30, summary.Period90, summary.Period365, summary.PeriodAll} {
		raw := sampleRaw()
		m, s := Build(raw, now, k), summary.Build(raw, now, k)
		if m.PeriodLabel != s.PeriodLabel || m.Unmatched != s.Unmatched || m.Area != s.Area {
			t.Errorf("%s: %q %+v vs %q %+v", k, m.PeriodLabel, m.Unmatched, s.PeriodLabel, s.Unmatched)
		}
		for i, r := range s.Regions {
			if m.Regions[i].ID != r.ID || m.Regions[i].Counts != r.Counts {
				t.Errorf("%s: daerah %s %+v vs %+v", k, r.ID, m.Regions[i].Counts, r.Counts)
			}
		}
	}
}

func TestCacheKey(t *testing.T) {
	a := CacheKey("u1", "A", now, summary.Period30)
	if !strings.HasPrefix(a, "map:v3:") {
		t.Fatalf("key %s", a)
	}
	for name, b := range map[string]string{
		"akun":    CacheKey("u2", "A", now, summary.Period30),
		"hasil":   CacheKey("u1", "B", now, summary.Period30),
		"tanggal": CacheKey("u1", "A", now.AddDate(0, 0, 1), summary.Period30),
		"periode": CacheKey("u1", "A", now, summary.Period90),
	} {
		if a == b {
			t.Errorf("key tidak berganti saat %s berubah", name)
		}
	}
}
