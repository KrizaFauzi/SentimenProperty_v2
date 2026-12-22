package summary

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now20Dec = time.Date(2026, 12, 20, 5, 0, 0, 0, WIB)

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func idp(s string) *string { return &s }

func TestPeriodBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 19, 17, 30, 0, 0, time.UTC) // 20 Des 00:30 WIB
	from, to := Period(now, Period30)
	if to.Format(time.DateOnly) != "2026-12-20" || from.Format(time.DateOnly) != "2026-11-21" {
		t.Fatalf("from=%v to=%v", from, to)
	}
}

func TestPeriodLabel(t *testing.T) {
	s := Build(Raw{}, now20Dec, Period30)
	if s.PeriodLabel != "21 Nov – 20 Des 2026" || s.PeriodDays != 30 {
		t.Fatalf("label=%q days=%d", s.PeriodLabel, s.PeriodDays)
	}
	s = Build(Raw{}, time.Date(2027, 1, 10, 12, 0, 0, 0, WIB), Period30)
	if s.PeriodLabel != "12 Des 2026 – 10 Jan 2027" {
		t.Fatalf("label=%q", s.PeriodLabel)
	}
}

func TestTrendBuckets(t *testing.T) {
	raw := Raw{Texts: []TextRow{
		{Teks: "a", Tanggal: day(2026, 12, 20), Kind: "neg"},
		{Teks: "b", Tanggal: day(2026, 11, 21), Kind: "pos"},
	}}
	s := Build(raw, now20Dec, Period30)
	want := []string{"21–25 Nov", "26–30", "1–5 Des", "6–10", "11–15", "16–20 Des"}
	if len(s.Trend) != 6 {
		t.Fatalf("len=%d", len(s.Trend))
	}
	for i, w := range want {
		if s.Trend[i].Label != w {
			t.Errorf("label %d = %q, want %q", i, s.Trend[i].Label, w)
		}
	}
	if s.Trend[0].Counts.Pos != 1 || s.Trend[5].Counts.Neg != 1 {
		t.Fatalf("trend=%+v", s.Trend)
	}
}

func TestBuildRegions(t *testing.T) {
	raw := Raw{
		Regions: []RegionRow{
			{ID: "3573", Nama: "Kota Malang", Short: "Malang", Provinsi: "Jawa Timur", Shape: json.RawMessage(`[[[1,2]]]`)},
			{ID: "3507", Nama: "Kabupaten Malang", Short: "Kab. Malang", Provinsi: "Jawa Timur", Shape: json.RawMessage(`[]`)},
		},
		Texts: []TextRow{
			{Teks: "x", DaerahID: idp("3573"), Tanggal: day(2026, 12, 1), Kind: "neu"},
			{Teks: "y", DaerahID: idp("3573"), Tanggal: day(2026, 12, 1), Kind: "neg"},
		},
	}
	s := Build(raw, now20Dec, Period30)
	if len(s.Regions) != 2 || s.Regions[0].ID != "3573" || s.Regions[1].ID != "3507" {
		t.Fatalf("regions=%+v", s.Regions)
	}
	if s.Regions[0].Counts != (Counts{Neu: 1, Neg: 1}) || s.Regions[1].Counts != (Counts{}) {
		t.Fatalf("counts=%+v %+v", s.Regions[0].Counts, s.Regions[1].Counts)
	}
	if string(s.Regions[0].Shape) != `[[[1,2]]]` || s.Regions[0].MainAspect != "" || s.Regions[0].Short != "Malang" || s.Regions[0].Name != "Kota Malang" {
		t.Fatalf("region=%+v", s.Regions[0])
	}
}

func TestBuildMergesSameRegion(t *testing.T) {
	raw := Raw{
		Regions: []RegionRow{{ID: "3573", Nama: "Kota Malang"}},
		Texts: []TextRow{
			{Teks: "a", DaerahMentah: "KOTA MALANG", DaerahID: idp("3573"), Tanggal: day(2026, 12, 2), Kind: "pos"},
			{Teks: "b", DaerahMentah: "Malang", DaerahID: idp("3573"), Tanggal: day(2026, 12, 2), Kind: "pos"},
		},
	}
	s := Build(raw, now20Dec, Period30)
	if s.Regions[0].Counts.Pos != 2 {
		t.Fatalf("counts=%+v", s.Regions[0].Counts)
	}
}

func TestBuildAspects(t *testing.T) {
	d := day(2026, 12, 2)
	raw := Raw{
		Regions: []RegionRow{{ID: "3573", Nama: "Kota Malang"}, {ID: "3507", Nama: "Kabupaten Malang"}},
		Texts: []TextRow{
			{Teks: "a", DaerahID: idp("3573"), Tanggal: d, Kind: "neg", Aspects: []string{"Akses", "Banjir"}},
			{Teks: "b", DaerahID: idp("3573"), Tanggal: d, Kind: "neg", Aspects: []string{"Akses"}},
			{Teks: "c", DaerahID: idp("3507"), Tanggal: d, Kind: "pos", Aspects: []string{"Akses"}},
			{Teks: "tanpa daerah", Tanggal: d, Kind: "neg", Aspects: []string{"Banjir"}},
			{Teks: "tanpa aspek", DaerahID: idp("3507"), Tanggal: d, Kind: "neg"},
			{Teks: "label asing", DaerahID: idp("3507"), Tanggal: d, Kind: "lain", Aspects: []string{"Harga"}},
		},
	}
	s := Build(raw, now20Dec, Period30)
	// Terbanyak dulu; teks beraspek ganda dihitung di keduanya; aspek tanpa teks tidak ikut.
	want := []Aspect{{"Akses", Counts{Pos: 1, Neg: 2}}, {"Banjir", Counts{Neg: 2}}}
	if !reflect.DeepEqual(s.Aspects, want) || s.AspectTexts != 4 {
		t.Fatalf("aspects=%+v texts=%d", s.Aspects, s.AspectTexts)
	}
	// Aspek utama = teks negatif terbanyak; tanpa teks negatif beraspek = kosong.
	if s.Regions[0].MainAspect != "Akses" || s.Regions[1].MainAspect != "" {
		t.Fatalf("mainAspect=%q %q", s.Regions[0].MainAspect, s.Regions[1].MainAspect)
	}
	if !reflect.DeepEqual(s.Texts[0].Aspects, []string{"Akses", "Banjir"}) {
		t.Fatalf("text aspects=%v", s.Texts[0].Aspects)
	}
}

func TestBuildUnmatched(t *testing.T) {
	raw := Raw{
		Regions: []RegionRow{{ID: "3573", Nama: "Kota Malang"}},
		Texts: []TextRow{
			{Teks: "a", DaerahMentah: "Jakarta", Tanggal: day(2026, 12, 2), Kind: "pos"},
			{Teks: "b", DaerahMentah: "", Tanggal: day(2026, 12, 2), Kind: "neg"},
		},
	}
	s := Build(raw, now20Dec, Period30)
	if s.Unmatched != (Counts{Pos: 1, Neg: 1}) {
		t.Fatalf("unmatched=%+v", s.Unmatched)
	}
	if s.Texts[0].RegionID != "" || s.Texts[0].RegionName != "Jakarta" || s.Texts[1].RegionName != "" {
		t.Fatalf("texts=%+v", s.Texts)
	}
	if s.Regions[0].Counts != (Counts{}) {
		t.Fatalf("regions=%+v", s.Regions)
	}
}

func TestBuildTexts(t *testing.T) {
	raw := Raw{
		Regions: []RegionRow{{ID: "3573", Nama: "Kota Malang"}},
		Texts: []TextRow{
			{Teks: "Banjir parah", DaerahMentah: "KOTA MALANG", DaerahID: idp("3573"), Sumber: "Forum", Tanggal: day(2026, 12, 11), Kind: "neg"},
			{Teks: "Banjir lagi", DaerahID: idp("3573"), Sumber: "Forum", Tanggal: day(2026, 12, 10), Kind: "neg"},
			{Teks: "Tenang", DaerahID: idp("3573"), Sumber: "Forum", Tanggal: day(2026, 12, 9), Kind: "pos"},
		},
	}
	s := Build(raw, now20Dec, Period30)
	if len(s.Texts) != 3 {
		t.Fatalf("len=%d", len(s.Texts))
	}
	for i, tx := range s.Texts {
		if tx.ID != i+1 || tx.Aspects == nil || len(tx.Aspects) != 0 || tx.LemmaPairs == nil || len(tx.LemmaPairs) != 0 || tx.Words == nil {
			t.Fatalf("text %d = %+v", i, tx)
		}
	}
	if s.Texts[0].Date != "2026-12-11" || s.Texts[0].Source != "Forum" || s.Texts[0].RegionID != "3573" || s.Texts[0].RegionName != "KOTA MALANG" {
		t.Fatalf("text0=%+v", s.Texts[0])
	}
	if !reflect.DeepEqual(s.Texts[0].Words, []string{"banjir"}) || len(s.Texts[2].Words) != 0 {
		t.Fatalf("words=%v / %v", s.Texts[0].Words, s.Texts[2].Words)
	}

	var many []TextRow
	for i := 0; i < MaxTexts+5; i++ {
		many = append(many, TextRow{Teks: fmt.Sprintf("teks%d", i), Tanggal: day(2026, 12, 1), Kind: "neu"})
	}
	s = Build(Raw{Texts: many}, now20Dec, Period30)
	if len(s.Texts) != MaxTexts || s.Texts[0].Text != "teks"+"0" {
		t.Fatalf("len=%d", len(s.Texts))
	}
	if s.Unmatched.Neu != MaxTexts+5 {
		t.Fatalf("unmatched=%+v", s.Unmatched)
	}
}

func TestBuildSourcesAndArea(t *testing.T) {
	d := day(2026, 12, 5)
	raw := Raw{
		Regions: []RegionRow{{ID: "1", Provinsi: "Jawa Timur"}},
		Texts: []TextRow{
			{Teks: "a", Sumber: "Forum", Tanggal: d, Kind: "pos"},
			{Teks: "b", Sumber: "Google Maps", Tanggal: d, Kind: "pos"},
			{Teks: "c", Sumber: "Google Maps", Tanggal: d, Kind: "pos"},
			{Teks: "d", Sumber: "", Tanggal: d, Kind: "pos"},
			{Teks: "e", Sumber: "Google Maps", Tanggal: d, Kind: "pos"},
		},
	}
	s := Build(raw, now20Dec, Period30)
	if s.SourcesLabel != "Google Maps, Forum" || s.Area != "Jawa Timur" {
		t.Fatalf("sources=%q area=%q", s.SourcesLabel, s.Area)
	}
	if Build(Raw{}, now20Dec, Period30).Area != "" {
		t.Fatal("area harus kosong tanpa daerah")
	}
}

func TestBuildEmpty(t *testing.T) {
	s := Build(Raw{}, now20Dec, Period30)
	if len(s.Texts) != 0 || len(s.Trend) != 6 || s.Unmatched != (Counts{}) {
		t.Fatalf("s=%+v", s)
	}
	for _, b := range s.Trend {
		if b.Counts != (Counts{}) {
			t.Fatalf("trend=%+v", s.Trend)
		}
	}
	buf, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	j := string(buf)
	for _, k := range []string{`"cloudWords":[]`, `"texts":[]`, `"regions":[]`, `"aspects":[]`, `"sample":false`, `"lemmatized":false`, `"periodDays":30`} {
		if !strings.Contains(j, k) {
			t.Errorf("JSON tanpa %s: %s", k, j)
		}
	}
}

func TestCloudWords(t *testing.T) {
	d := day(2026, 12, 5)
	raw := Raw{Texts: []TextRow{
		{Teks: "banjir banjir parah", Tanggal: d, Kind: "neg"},
		{Teks: "banjir parah", Tanggal: d, Kind: "neg"},
		{Teks: "akses mudah", Tanggal: d, Kind: "pos"},
		{Teks: "akses sulit", Tanggal: d, Kind: "neg"},
		{Teks: "harga murah", Tanggal: d, Kind: "pos"},
		{Teks: "harga mahal", Tanggal: d, Kind: "neu"},
		{Teks: "unik sekali", Tanggal: d, Kind: "neu"},
	}}
	s := Build(raw, now20Dec, Period30)
	want := []Word{
		{Lemma: "banjir", Original: "banjir", Count: 2, Kind: "neg"},
		{Lemma: "parah", Original: "parah", Count: 2, Kind: "neg"},
		{Lemma: "akses", Original: "akses", Count: 2, Kind: "neg"},
		{Lemma: "harga", Original: "harga", Count: 2, Kind: "neu"},
	}
	// urut count turun lalu abjad
	want = []Word{want[2], want[0], want[3], want[1]}
	if !reflect.DeepEqual(s.CloudWords, want) {
		t.Fatalf("cloud=%+v\nwant=%+v", s.CloudWords, want)
	}

	// batas MaxWords
	var many []TextRow
	for i := 0; i < MaxWords+10; i++ {
		w := fmt.Sprintf("kata%s", strings.Repeat("x", i))
		many = append(many, TextRow{Teks: w + " " + w, Tanggal: d, Kind: "pos"}, TextRow{Teks: w, Tanggal: d, Kind: "pos"})
	}
	s = Build(Raw{Texts: many}, now20Dec, Period30)
	if len(s.CloudWords) != MaxWords {
		t.Fatalf("len=%d", len(s.CloudWords))
	}
}

func TestCacheKey(t *testing.T) {
	a := CacheKey("u1", "fp", time.Date(2026, 12, 20, 1, 0, 0, 0, WIB), Period30)
	b := CacheKey("u1", "fp", time.Date(2026, 12, 20, 23, 0, 0, 0, WIB), Period30)
	if a != b || !strings.HasPrefix(a, "summary:v5:") {
		t.Fatalf("a=%s b=%s", a, b)
	}
	if a == CacheKey("u1", "fp2", time.Date(2026, 12, 20, 1, 0, 0, 0, WIB), Period30) {
		t.Fatal("fingerprint harus mempengaruhi key")
	}
	if a == CacheKey("u1", "fp", time.Date(2026, 12, 21, 1, 0, 0, 0, WIB), Period30) {
		t.Fatal("tanggal harus mempengaruhi key")
	}
	// 20 Des 00:30 WIB = 19 Des 17:30 UTC -> sama dengan 20 Des WIB
	if a != CacheKey("u1", "fp", time.Date(2026, 12, 19, 17, 30, 0, 0, time.UTC), Period30) {
		t.Fatal("tanggal harus dalam WIB")
	}
}

// Dua akun dengan sidik jari kosong yang sama ("" = belum ada hasil aktif) tetap punya key berbeda.
func TestCacheKeyPerUser(t *testing.T) {
	for _, fp := range []string{"", "fp"} {
		a := CacheKey("u1", fp, now20Dec, Period30)
		b := CacheKey("u2", fp, now20Dec, Period30)
		if a == b || !strings.HasPrefix(b, "summary:v5:") {
			t.Fatalf("fp %q: u1=%s u2=%s", fp, a, b)
		}
	}
}

func TestParsePeriod(t *testing.T) {
	for in, want := range map[string]PeriodKey{"": Period30, "30": Period30, "90": Period90, "365": Period365, "semua": PeriodAll} {
		if k, ok := ParsePeriod(in); !ok || k != want {
			t.Errorf("ParsePeriod(%q) = %q,%v", in, k, ok)
		}
	}
	for _, in := range []string{"7", "all", "SEMUA", " 30", "0"} {
		if _, ok := ParsePeriod(in); ok {
			t.Errorf("ParsePeriod(%q) harus ditolak", in)
		}
	}
}

func TestPeriodRanges(t *testing.T) {
	for k, want := range map[PeriodKey]string{Period30: "2026-11-21", Period90: "2026-09-22", Period365: "2025-12-21"} {
		from, to := Period(now20Dec, k)
		if from.Format(time.DateOnly) != want || to.Format(time.DateOnly) != "2026-12-20" {
			t.Errorf("%s: from=%v to=%v", k, from, to)
		}
	}
	from, to := Period(now20Dec, PeriodAll)
	if !from.IsZero() || to.Format(time.DateOnly) != "2026-12-20" {
		t.Fatalf("semua: from=%v to=%v", from, to)
	}
}

func labelsOf(s Summary) []string {
	out := make([]string, len(s.Trend))
	for i, b := range s.Trend {
		out[i] = b.Label
	}
	return out
}

func trendTotal(s Summary) int {
	n := 0
	for _, b := range s.Trend {
		n += b.Counts.Pos + b.Counts.Neu + b.Counts.Neg
	}
	return n
}

func TestTrendBucketsPeriods(t *testing.T) {
	// 90 hari: 22 Sep .. 20 Des, batang 15 hari.
	raw := Raw{Texts: []TextRow{
		{Teks: "a", Tanggal: day(2026, 12, 20), Kind: "neg"},
		{Teks: "b", Tanggal: day(2026, 9, 22), Kind: "pos"},
		{Teks: "c", Tanggal: day(2026, 11, 6), Kind: "neu"},
	}}
	s := Build(raw, now20Dec, Period90)
	want := []string{"22 Sep – 6 Okt", "7–21", "22 Okt – 5 Nov", "6–20", "21 Nov – 5 Des", "6–20 Des"}
	if !reflect.DeepEqual(labelsOf(s), want) {
		t.Fatalf("90: %q", labelsOf(s))
	}
	if s.Trend[0].Counts.Pos != 1 || s.Trend[3].Counts.Neu != 1 || s.Trend[5].Counts.Neg != 1 {
		t.Fatalf("90 trend=%+v", s.Trend)
	}

	// 365 hari: 21 Des 2025 .. 20 Des 2026, batang 61 hari, melintasi dua tahun kalender.
	raw = Raw{Texts: []TextRow{
		{Teks: "a", Tanggal: day(2026, 12, 20), Kind: "neg"},
		{Teks: "b", Tanggal: day(2025, 12, 21), Kind: "pos"},
	}}
	s = Build(raw, now20Dec, Period365)
	l := labelsOf(s)
	if len(l) != 6 || l[0] != "21 Des 2025 – 19 Feb 2026" || !strings.HasSuffix(l[5], "20 Des 2026") {
		t.Fatalf("365: %q", l)
	}
	if s.Trend[0].Counts.Pos != 1 || s.Trend[5].Counts.Neg != 1 || trendTotal(s) != 2 {
		t.Fatalf("365 trend=%+v", s.Trend)
	}

	// semua: dari teks paling awal (tidak bergantung urutan Texts).
	raw = Raw{Texts: []TextRow{
		{Teks: "x", Tanggal: day(2026, 12, 16), Kind: "neg"},
		{Teks: "y", Tanggal: day(2025, 3, 10), Kind: "pos"},
		{Teks: "z", Tanggal: day(2026, 1, 5), Kind: "neu"},
	}}
	s = Build(raw, now20Dec, PeriodAll)
	l = labelsOf(s)
	if len(l) != 6 || !strings.Contains(l[0], "2025") || !strings.Contains(l[5], "2026") {
		t.Fatalf("semua: %q", l)
	}
	if trendTotal(s) != 3 || s.Trend[0].Counts.Pos != 1 || s.Trend[5].Counts.Neg != 1 {
		t.Fatalf("semua trend=%+v", s.Trend)
	}
}

func TestTrendShortPeriod(t *testing.T) {
	// Semua dengan 1 hari data: 6 batang satu hari yang berakhir di `to`, tanpa label masa depan.
	raw := Raw{Texts: []TextRow{{Teks: "a", Tanggal: day(2026, 12, 20), Kind: "pos"}}}
	s := Build(raw, now20Dec, PeriodAll)
	if len(s.Trend) != 6 || s.PeriodDays != 6 || s.Trend[5].Counts.Pos != 1 || trendTotal(s) != 1 {
		t.Fatalf("trend=%+v days=%d", s.Trend, s.PeriodDays)
	}
	want := []string{"15 Des", "16 Des", "17 Des", "18 Des", "19 Des", "20 Des"}
	if !reflect.DeepEqual(labelsOf(s), want) || s.PeriodLabel != "15 Des – 20 Des 2026" {
		t.Fatalf("labels=%q label=%q", labelsOf(s), s.PeriodLabel)
	}

	// Semua tanpa teks: from = to, 6 batang nol, periodDays 1.
	s = Build(Raw{}, now20Dec, PeriodAll)
	if len(s.Trend) != 6 || s.PeriodDays != 6 || trendTotal(s) != 0 || s.PeriodLabel != "15 Des – 20 Des 2026" {
		t.Fatalf("kosong: %+v days=%d label=%q", s.Trend, s.PeriodDays, s.PeriodLabel)
	}
}

func TestBuildPeriodFields(t *testing.T) {
	cases := map[PeriodKey]int{Period30: 30, Period90: 90, Period365: 365}
	for k, days := range cases {
		s := Build(Raw{AllTimeTotal: 7}, now20Dec, k)
		if s.Period != string(k) || s.AllTimeTotal != 7 || s.PeriodDays != days {
			t.Errorf("%s: period=%q all=%d days=%d", k, s.Period, s.AllTimeTotal, s.PeriodDays)
		}
	}
	raw := Raw{AllTimeTotal: 2, Texts: []TextRow{
		{Teks: "a", Tanggal: day(2026, 12, 16), Kind: "pos"},
		{Teks: "b", Tanggal: day(2026, 12, 10), Kind: "pos"},
	}}
	s := Build(raw, now20Dec, PeriodAll)
	if s.Period != "semua" || s.PeriodDays != 12 || s.PeriodLabel != "9 Des – 20 Des 2026" {
		t.Fatalf("semua: %+v", s)
	}
	buf, _ := json.Marshal(s)
	for _, k := range []string{`"period":"semua"`, `"allTimeTotal":2`, `"periodDays":12`} {
		if !strings.Contains(string(buf), k) {
			t.Errorf("JSON tanpa %s", k)
		}
	}
}

func TestCacheKeyPeriod(t *testing.T) {
	a := CacheKey("u1", "fp", now20Dec, Period30)
	if a != CacheKey("u1", "fp", now20Dec, Period30) || !strings.HasPrefix(a, "summary:v5:") {
		t.Fatal("kunci periode sama harus sama")
	}
	seen := map[string]PeriodKey{}
	for _, k := range []PeriodKey{Period30, Period90, Period365, PeriodAll} {
		key := CacheKey("u1", "fp", now20Dec, k)
		if o, dup := seen[key]; dup {
			t.Fatalf("%s dan %s sama", k, o)
		}
		seen[key] = k
	}
}
