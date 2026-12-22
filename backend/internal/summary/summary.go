package summary

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/parseraspek"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/parserdaerah"
)

// WIB adalah zona waktu yang menentukan "hari ini".
var WIB = time.FixedZone("WIB", 7*3600)

const (
	MaxTexts = 2000
	MaxWords = 30
	nBuckets = 6
)

var bulan = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

type RegionRow struct {
	ID, Nama, Short, Provinsi string
	Shape                     json.RawMessage
}

type TextRow struct {
	Teks, DaerahMentah string
	DaerahID           *string
	Sumber             string
	Tanggal            time.Time
	Kind               string
	// Aspects: aspek yang disebut teks (parseraspek), tanpa ganda.
	Aspects []string
}

// Raw adalah data mentah dari DB. Texts sudah tersaring periode, urut tanggal turun.
// AllTimeTotal: jumlah teks aktif bertanggal tanpa batas periode.
type Raw struct {
	Regions      []RegionRow
	Texts        []TextRow
	AllTimeTotal int
}

type Counts struct {
	Pos int `json:"pos"`
	Neu int `json:"neu"`
	Neg int `json:"neg"`
}

// Add menambah satu teks berlabel kind; false (tanpa perubahan) bila label tidak dikenal.
func (c *Counts) Add(kind string) bool {
	switch kind {
	case "pos":
		c.Pos++
	case "neu":
		c.Neu++
	case "neg":
		c.Neg++
	default:
		return false
	}
	return true
}

func (c Counts) total() int { return c.Pos + c.Neu + c.Neg }

// Region: MainAspect = aspek dengan teks negatif terbanyak di daerah itu; "" bila tidak ada.
type Region struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Short      string          `json:"short"`
	Counts     Counts          `json:"counts"`
	MainAspect string          `json:"mainAspect"`
	Shape      json.RawMessage `json:"shape"`
}

// Aspect: teks yang menyebut aspek itu, dengan sentimen teksnya. Satu teks bisa dihitung di beberapa aspek.
type Aspect struct {
	Name   string `json:"name"`
	Counts Counts `json:"counts"`
}

type Trend struct {
	Label  string `json:"label"`
	Counts Counts `json:"counts"`
}

type Word struct {
	Lemma    string `json:"lemma"`
	Original string `json:"original"`
	Count    int    `json:"count"`
	Kind     string `json:"kind"`
}

type Text struct {
	ID         int         `json:"id"`
	RegionID   string      `json:"regionId"`
	RegionName string      `json:"regionName"`
	Source     string      `json:"source"`
	Date       string      `json:"date"`
	Text       string      `json:"text"`
	Kind       string      `json:"kind"`
	Aspects    []string    `json:"aspects"`
	LemmaPairs [][2]string `json:"lemmaPairs"`
	Words      []string    `json:"words"`
}

// Summary: Aspects hanya aspek yang punya teks, terbanyak dulu; AspectTexts = teks yang menyebut minimal satu aspek.
// Aspect = filter aspek ("" = semua); Aspects dan AspectTexts tidak ikut tersaring. AspectNames = pilihan filter.
type Summary struct {
	Sample       bool     `json:"sample"`
	Period       string   `json:"period"`
	Aspect       string   `json:"aspect"`
	AspectNames  []string `json:"aspectNames"`
	AllTimeTotal int      `json:"allTimeTotal"`
	Area         string   `json:"area"`
	PeriodLabel  string   `json:"periodLabel"`
	PeriodDays   int      `json:"periodDays"`
	SourcesLabel string   `json:"sourcesLabel"`
	Regions      []Region `json:"regions"`
	Aspects      []Aspect `json:"aspects"`
	AspectTexts  int      `json:"aspectTexts"`
	Trend        []Trend  `json:"trend"`
	CloudWords   []Word   `json:"cloudWords"`
	Texts        []Text   `json:"texts"`
	Unmatched    Counts   `json:"unmatched"`
	Lemmatized   bool     `json:"lemmatized"`
}

func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// PeriodKey adalah kunci periode ringkasan.
type PeriodKey string

const (
	Period30  PeriodKey = "30"
	Period90  PeriodKey = "90"
	Period365 PeriodKey = "365"
	PeriodAll PeriodKey = "semua"
)

// ParsePeriod membaca kunci periode dari query; "" berarti bawaan (30).
func ParsePeriod(s string) (PeriodKey, bool) {
	switch PeriodKey(s) {
	case "":
		return Period30, true
	case Period30, Period90, Period365, PeriodAll:
		return PeriodKey(s), true
	}
	return "", false
}

func (k PeriodKey) days() int {
	switch k {
	case Period90:
		return 90
	case Period365:
		return 365
	}
	return 30
}

// Period mengembalikan rentang periode termasuk hari ini (WIB), keduanya pukul 00:00 WIB.
// Untuk PeriodAll from adalah time.Time{} (tanpa batas bawah); Build menentukan from dari data.
func Period(now time.Time, k PeriodKey) (from, to time.Time) {
	n := now.In(WIB)
	to = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, WIB)
	if k == PeriodAll {
		return time.Time{}, to
	}
	return to.AddDate(0, 0, -(k.days() - 1)), to
}

// CacheKey adalah key Redis untuk ringkasan satu akun.
func CacheKey(owner, fingerprint string, now time.Time, k PeriodKey) string {
	return "summary:v5:" + KeyHash(owner, fingerprint, now, k)
}

// AspectCacheKey adalah CacheKey untuk ringkasan yang disaring ke satu aspek; "" = sama dengan CacheKey.
func AspectCacheKey(owner, fingerprint string, now time.Time, k PeriodKey, aspect string) string {
	key := CacheKey(owner, fingerprint, now, k)
	if aspect == "" {
		return key
	}
	return key + ":" + aspect
}

// ParseAspect membaca nama aspek dari query; "" berarti semua aspek.
func ParseAspect(s string) (string, bool) {
	return s, s == "" || slices.Contains(parseraspek.Names(), s)
}

// KeyHash adalah bagian hash key cache (ringkasan dan Peta Daerah): akun + sidik jari data + tanggal WIB +
// kunci periode + versi parser. Akun ikut di-hash karena sidik jari "" (belum ada hasil aktif) sama untuk semua akun.
func KeyHash(owner, fingerprint string, now time.Time, k PeriodKey) string {
	_, to := Period(now, k)
	sum := sha256.Sum256([]byte(owner + "|" + fingerprint + "|" + to.Format(time.DateOnly) + "|" + string(k) + "|" +
		parserdaerah.Version + "|" + parseraspek.Version))
	return hex.EncodeToString(sum[:])
}

// PeriodLabel adalah label rentang periode, mis. "21 Nov – 20 Des 2026"; texts hanya dipakai untuk PeriodAll.
func PeriodLabel(texts []TextRow, now time.Time, k PeriodKey) string {
	return periodLabel(span(texts, now, k))
}

// span mengembalikan rentang periode sebagai tanggal murni (UTC), keduanya termasuk. PeriodAll dimulai dari
// teks paling awal.
func span(texts []TextRow, now time.Time, k PeriodKey) (from, to time.Time) {
	from, to = Period(now, k)
	from, to = dateOf(from), dateOf(to)
	if k != PeriodAll {
		return from, to
	}
	from = to
	for _, t := range texts {
		if d := dateOf(t.Tanggal); d.Before(from) {
			from = d
		}
	}
	// Lebarkan ke belakang agar keenam batang sama besar dan yang terakhir berakhir di `to`.
	days := int(to.Sub(from).Hours()/24) + 1
	size := (days + nBuckets - 1) / nBuckets
	return to.AddDate(0, 0, -(nBuckets*size - 1)), to
}

func periodLabel(from, to time.Time) string {
	f := fmt.Sprintf("%d %s", from.Day(), bulan[from.Month()-1])
	if from.Year() != to.Year() {
		f += fmt.Sprintf(" %d", from.Year())
	}
	return fmt.Sprintf("%s – %d %s %d", f, to.Day(), bulan[to.Month()-1], to.Year())
}

// trendLabels membuat label 6 batang dari from..to (tanggal murni, UTC), tiap batang `size` hari.
// Batang terakhir dipotong di `to` (untuk periode tetap yang tidak habis dibagi 6).
func trendLabels(from, to time.Time, size int) []string {
	multiYear := from.Year() != to.Year()
	labels := make([]string, nBuckets)
	var prevEnd time.Time
	for i := range labels {
		s := from.AddDate(0, 0, i*size)
		e := s.AddDate(0, 0, size-1)
		if e.After(to) {
			e = to
		}
		showMonth := i == 0 || i == nBuckets-1 || e.Month() != prevEnd.Month()
		showYear := multiYear && (i == 0 || i == nBuckets-1 || e.Year() != prevEnd.Year())
		var l string
		if s.Month() != e.Month() || s.Year() != e.Year() {
			l = fmt.Sprintf("%d %s", s.Day(), bulan[s.Month()-1])
			if s.Year() != e.Year() {
				l += fmt.Sprintf(" %d", s.Year())
			}
			l += fmt.Sprintf(" – %d %s", e.Day(), bulan[e.Month()-1])
		} else if s.Equal(e) {
			l = fmt.Sprintf("%d %s", s.Day(), bulan[s.Month()-1])
		} else {
			l = fmt.Sprintf("%d–%d", s.Day(), e.Day())
			if showMonth {
				l += " " + bulan[e.Month()-1]
			}
		}
		if showYear {
			l += fmt.Sprintf(" %d", e.Year())
		}
		labels[i] = l
		prevEnd = e
	}
	return labels
}

func kindWinner(c Counts) string {
	k, best := "neg", c.Neg
	if c.Neu > best {
		k, best = "neu", c.Neu
	}
	if c.Pos > best {
		k = "pos"
	}
	return k
}

// Build menghitung semua kartu ringkasan dari data mentah, tanpa filter aspek. Murni.
func Build(raw Raw, now time.Time, k PeriodKey) Summary {
	return BuildAspect(raw, now, k, "")
}

// BuildAspect seperti Build, tetapi hanya menghitung teks yang menyebut aspect ("" = semua teks). Rentang periode
// dan daftar Aspects tetap dari semua teks, supaya tidak berubah saat filter aspek diganti. Murni.
func BuildAspect(raw Raw, now time.Time, k PeriodKey, aspect string) Summary {
	fromD, toD := span(raw.Texts, now, k)
	days := int(toD.Sub(fromD).Hours()/24) + 1
	size := (days + nBuckets - 1) / nBuckets

	s := Summary{
		Period:       string(k),
		Aspect:       aspect,
		AspectNames:  parseraspek.Names(),
		AllTimeTotal: raw.AllTimeTotal,
		PeriodLabel:  periodLabel(fromD, toD),
		PeriodDays:   days,
		Regions:      make([]Region, 0, len(raw.Regions)),
		Aspects:      []Aspect{},
		Trend:        make([]Trend, nBuckets),
		CloudWords:   []Word{},
		Texts:        []Text{},
	}
	for i, l := range trendLabels(fromD, toD, size) {
		s.Trend[i].Label = l
	}
	if len(raw.Regions) > 0 {
		s.Area = raw.Regions[0].Provinsi
	}
	regIdx := map[string]int{}
	for i, r := range raw.Regions {
		regIdx[r.ID] = i
		s.Regions = append(s.Regions, Region{ID: r.ID, Name: r.Nama, Short: r.Short, Shape: r.Shape})
	}

	names := parseraspek.Names()
	aspectIdx := make(map[string]int, len(names))
	for i, n := range names {
		aspectIdx[n] = i
	}
	aspects := make([]Counts, len(names))
	regionNeg := make([][]int, len(raw.Regions)) // teks negatif per daerah per aspek
	for i := range regionNeg {
		regionNeg[i] = make([]int, len(names))
	}

	// Satu lintasan: hitungan daerah, tak cocok, aspek, tren, sumber, kata.
	type wordAgg struct {
		counts Counts
		n      int
	}
	cloud := map[string]*wordAgg{}
	textWords := make([][]string, len(raw.Texts))
	valid := make([]bool, len(raw.Texts))
	srcCount := map[string]int{}
	var srcOrder []string
	for i, t := range raw.Texts {
		var probe Counts
		if !probe.Add(t.Kind) {
			continue
		}
		if len(t.Aspects) > 0 {
			s.AspectTexts++
		}
		for _, name := range t.Aspects {
			if ai, ok := aspectIdx[name]; ok {
				aspects[ai].Add(t.Kind)
			}
		}
		if aspect != "" && !slices.Contains(t.Aspects, aspect) {
			continue
		}
		valid[i] = true
		ri, matched := -1, false
		if t.DaerahID != nil {
			ri, matched = regIdx[*t.DaerahID]
		}
		if matched {
			s.Regions[ri].Counts.Add(t.Kind)
		} else {
			s.Unmatched.Add(t.Kind)
		}
		if matched && t.Kind == "neg" {
			for _, name := range t.Aspects {
				// Dengan filter aspek, aspek lain di teks yang sama tidak bersaing menjadi MainAspect.
				if ai, ok := aspectIdx[name]; ok && (aspect == "" || name == aspect) {
					regionNeg[ri][ai]++
				}
			}
		}
		if d := dateOf(t.Tanggal); !d.Before(fromD) {
			if b := int(d.Sub(fromD).Hours()/24) / size; b < nBuckets {
				s.Trend[b].Counts.Add(t.Kind)
			}
		}
		if t.Sumber != "" {
			if srcCount[t.Sumber] == 0 {
				srcOrder = append(srcOrder, t.Sumber)
			}
			srcCount[t.Sumber]++
		}
		ws := Words(t.Teks)
		textWords[i] = ws
		for _, w := range ws {
			a := cloud[w]
			if a == nil {
				a = &wordAgg{}
				cloud[w] = a
			}
			a.n++
			a.counts.Add(t.Kind)
		}
	}

	for i, c := range aspects {
		if c != (Counts{}) {
			s.Aspects = append(s.Aspects, Aspect{Name: names[i], Counts: c})
		}
	}
	sort.SliceStable(s.Aspects, func(a, b int) bool { return s.Aspects[a].Counts.total() > s.Aspects[b].Counts.total() })
	for ri, neg := range regionNeg {
		best := 0
		for ai, n := range neg {
			if n > best {
				best = n
				s.Regions[ri].MainAspect = names[ai]
			}
		}
	}

	sort.SliceStable(srcOrder, func(a, b int) bool { return srcCount[srcOrder[a]] > srcCount[srcOrder[b]] })
	s.SourcesLabel = strings.Join(srcOrder, ", ")

	for w, a := range cloud {
		if a.n >= 2 {
			s.CloudWords = append(s.CloudWords, Word{Lemma: w, Original: w, Count: a.n, Kind: kindWinner(a.counts)})
		}
	}
	sort.Slice(s.CloudWords, func(a, b int) bool {
		x, y := s.CloudWords[a], s.CloudWords[b]
		if x.Count != y.Count {
			return x.Count > y.Count
		}
		return x.Lemma < y.Lemma
	})
	if len(s.CloudWords) > MaxWords {
		s.CloudWords = s.CloudWords[:MaxWords]
	}
	inCloud := make(map[string]struct{}, len(s.CloudWords))
	for _, w := range s.CloudWords {
		inCloud[w.Lemma] = struct{}{}
	}

	for i, t := range raw.Texts {
		if !valid[i] {
			continue
		}
		if len(s.Texts) >= MaxTexts {
			break
		}
		tx := Text{
			ID:         len(s.Texts) + 1,
			RegionName: t.DaerahMentah,
			Source:     t.Sumber,
			Date:       t.Tanggal.Format(time.DateOnly),
			Text:       t.Teks,
			Kind:       t.Kind,
			Aspects:    append([]string{}, t.Aspects...),
			LemmaPairs: [][2]string{},
			Words:      []string{},
		}
		if t.DaerahID != nil {
			if _, ok := regIdx[*t.DaerahID]; ok {
				tx.RegionID = *t.DaerahID
			}
		}
		for _, w := range textWords[i] {
			if _, ok := inCloud[w]; ok {
				tx.Words = append(tx.Words, w)
			}
		}
		s.Texts = append(s.Texts, tx)
	}
	return s
}
