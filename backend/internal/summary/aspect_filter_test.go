package summary

import (
	"reflect"
	"testing"
	"time"
)

func aspectRaw() Raw {
	id := "3578"
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	return Raw{
		AllTimeTotal: 5,
		Regions:      []RegionRow{{ID: id, Nama: "Kota Surabaya"}},
		Texts: []TextRow{
			{Teks: "akses banjir", DaerahID: &id, Tanggal: day(20), Kind: "neg", Aspects: []string{"Banjir", "Akses"}},
			{Teks: "akses mudah", DaerahID: &id, Tanggal: day(19), Kind: "pos", Aspects: []string{"Akses"}},
			{Teks: "akses jauh", Tanggal: day(18), Kind: "neu", Aspects: []string{"Akses"}},
			{Teks: "terima kasih", DaerahID: &id, Tanggal: day(1), Kind: "pos"},
			{Teks: "label rusak", DaerahID: &id, Tanggal: day(1), Kind: "x", Aspects: []string{"Akses"}},
		},
	}
}

func TestBuildAspect(t *testing.T) {
	raw := aspectRaw()
	all := Build(raw, now20Dec, PeriodAll)
	s := BuildAspect(raw, now20Dec, PeriodAll, "Akses")

	if s.Aspect != "Akses" || all.Aspect != "" || len(s.AspectNames) != 6 {
		t.Fatalf("aspect %q/%q, names %v", s.Aspect, all.Aspect, s.AspectNames)
	}
	if got := s.Regions[0].Counts; got != (Counts{Pos: 1, Neg: 1}) {
		t.Errorf("daerah %+v", got)
	}
	if s.Unmatched != (Counts{Neu: 1}) {
		t.Errorf("tanpa daerah %+v", s.Unmatched)
	}
	if len(s.Texts) != 3 {
		t.Errorf("teks %d", len(s.Texts))
	}
	var trend Counts
	for _, b := range s.Trend {
		trend.Pos += b.Counts.Pos
		trend.Neu += b.Counts.Neu
		trend.Neg += b.Counts.Neg
	}
	if trend != (Counts{Pos: 1, Neu: 1, Neg: 1}) {
		t.Errorf("tren %+v", trend)
	}
	// Banjir dan Akses sama-sama 1 teks negatif: yang dipilih yang disebut.
	if s.Regions[0].MainAspect != "Akses" {
		t.Errorf("mainAspect %q", s.Regions[0].MainAspect)
	}
	// Tidak ikut tersaring.
	if !reflect.DeepEqual(s.Aspects, all.Aspects) || s.AspectTexts != all.AspectTexts || s.AspectTexts != 3 {
		t.Errorf("aspek ikut tersaring: %+v / %+v", s.Aspects, all.Aspects)
	}
	if s.PeriodLabel != all.PeriodLabel || s.PeriodDays != all.PeriodDays || s.AllTimeTotal != 5 {
		t.Errorf("periode berubah: %s / %s", s.PeriodLabel, all.PeriodLabel)
	}

	if none := BuildAspect(raw, now20Dec, PeriodAll, "Harga"); len(none.Texts) != 0 || none.Unmatched != (Counts{}) {
		t.Errorf("aspek tanpa teks: %+v", none.Texts)
	}
}

func TestParseAspectAndCacheKey(t *testing.T) {
	for _, s := range []string{"", "Banjir", "Legalitas tanah"} {
		if got, ok := ParseAspect(s); !ok || got != s {
			t.Errorf("%q ditolak", s)
		}
	}
	if _, ok := ParseAspect("banjir"); ok {
		t.Error("nama tidak dikenal harus ditolak")
	}
	base := CacheKey("u1", "fp", now20Dec, Period30)
	a, b := AspectCacheKey("u1", "fp", now20Dec, Period30, "Akses"), AspectCacheKey("u1", "fp", now20Dec, Period30, "Harga")
	if AspectCacheKey("u1", "fp", now20Dec, Period30, "") != base || a == base || a == b {
		t.Errorf("key %q %q %q", base, a, b)
	}
}
