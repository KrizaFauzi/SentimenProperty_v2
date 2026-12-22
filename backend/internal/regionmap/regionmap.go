// Package regionmap menghitung isi halaman Peta Daerah dari data mentah ringkasan.
// Aturan: prompt/Feature-BE/MAP.md dan ASPEK.md.
package regionmap

import (
	"encoding/json"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/parseraspek"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
)

// SampleTexts adalah jumlah contoh teks yang ditampilkan per pilihan (daerah atau seluruh area, dengan atau
// tanpa filter aspek).
const SampleTexts = 3

// Text adalah satu contoh teks; ID = nomor urut teks dalam periode (sama di Region.Texts dan AreaTexts).
type Text struct {
	ID       int      `json:"id"`
	RegionID string   `json:"regionId"`
	Text     string   `json:"text"`
	Date     string   `json:"date"`
	Kind     string   `json:"kind"`
	Aspects  []string `json:"aspects"`
}

// Region: Counts dihitung dari semua teks daerah, bukan dari Cells (jumlah per aspek, urutan Map.Aspects):
// teks bisa tanpa aspek atau punya beberapa aspek. Texts cukup untuk 3 contoh di setiap pilihan aspek.
type Region struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Short  string           `json:"short"`
	Shape  json.RawMessage  `json:"shape"`
	Counts summary.Counts   `json:"counts"`
	Cells  []summary.Counts `json:"cells"`
	Texts  []Text           `json:"texts"`
}

// Map adalah respons GET /api/map. NoAspect = teks di peta yang tidak menyebut aspek apa pun.
// Ubah bentuk/isi → naikkan versi di CacheKey.
type Map struct {
	Area         string         `json:"area"`
	Period       string         `json:"period"`
	PeriodLabel  string         `json:"periodLabel"`
	AllTimeTotal int            `json:"allTimeTotal"`
	Aspects      []string       `json:"aspects"`
	NoAspect     int            `json:"noAspect"`
	Regions      []Region       `json:"regions"`
	AreaTexts    []Text         `json:"areaTexts"`
	Unmatched    summary.Counts `json:"unmatched"`
}

// CacheKey adalah key Redis Peta Daerah satu akun; berganti pada kondisi yang sama dengan ringkasan.
func CacheKey(owner, fingerprint string, now time.Time, k summary.PeriodKey) string {
	return "map:v3:" + summary.KeyHash(owner, fingerprint, now, k)
}

// sampler memilih contoh teks: SampleTexts terbaru dari semua teks, ditambah SampleTexts terbaru tiap aspek.
type sampler struct {
	all      int
	byAspect []int
}

func newSampler(aspects int) *sampler { return &sampler{byAspect: make([]int, aspects)} }

// take mencatat satu teks (terbaru dulu) dan melaporkan apakah teks itu perlu dikirim.
func (s *sampler) take(aspects []int) bool {
	keep := s.all < SampleTexts
	s.all++
	for _, a := range aspects {
		keep = keep || s.byAspect[a] < SampleTexts
		s.byAspect[a]++
	}
	return keep
}

// Build menghitung isi Peta Daerah. raw.Texts sudah tersaring periode dan urut terbaru dulu. Murni.
func Build(raw summary.Raw, now time.Time, k summary.PeriodKey) Map {
	names := parseraspek.Names()
	aspectIdx := make(map[string]int, len(names))
	for i, n := range names {
		aspectIdx[n] = i
	}
	m := Map{
		Period:       string(k),
		PeriodLabel:  summary.PeriodLabel(raw.Texts, now, k),
		AllTimeTotal: raw.AllTimeTotal,
		Aspects:      names,
		Regions:      make([]Region, 0, len(raw.Regions)),
		AreaTexts:    []Text{},
	}
	if len(raw.Regions) > 0 {
		m.Area = raw.Regions[0].Provinsi
	}
	index := make(map[string]int, len(raw.Regions))
	samplers := make([]*sampler, len(raw.Regions))
	area := newSampler(len(names))
	for i, r := range raw.Regions {
		index[r.ID] = i
		samplers[i] = newSampler(len(names))
		m.Regions = append(m.Regions, Region{
			ID: r.ID, Name: r.Nama, Short: r.Short, Shape: r.Shape,
			Cells: make([]summary.Counts, len(names)), Texts: []Text{},
		})
	}
	for i, t := range raw.Texts {
		ri, ok := -1, false
		if t.DaerahID != nil {
			ri, ok = index[*t.DaerahID]
		}
		if !ok {
			m.Unmatched.Add(t.Kind)
			continue
		}
		r := &m.Regions[ri]
		if !r.Counts.Add(t.Kind) {
			continue
		}
		tx := Text{ID: i + 1, RegionID: r.ID, Text: t.Teks, Date: t.Tanggal.Format(time.DateOnly), Kind: t.Kind, Aspects: []string{}}
		var idx []int
		for _, name := range t.Aspects {
			if ai, ok := aspectIdx[name]; ok {
				r.Cells[ai].Add(t.Kind)
				tx.Aspects = append(tx.Aspects, name)
				idx = append(idx, ai)
			}
		}
		if len(idx) == 0 {
			m.NoAspect++
		}
		if samplers[ri].take(idx) {
			r.Texts = append(r.Texts, tx)
		}
		if area.take(idx) {
			m.AreaTexts = append(m.AreaTexts, tx)
		}
	}
	return m
}
