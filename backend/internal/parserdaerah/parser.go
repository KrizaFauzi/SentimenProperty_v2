// Package parserdaerah mencocokkan nama daerah mentah di dataset ("kab malang", "KOTA MALANG", "Malang")
// ke daerah standar (kabupaten/kota Jawa Timur) lewat regex. Murni: tanpa DB dan tanpa I/O.
package parserdaerah

import (
	"fmt"
	"regexp"
	"strings"
)

// Version naik bila aturan pencocokan berubah; ikut dalam key cache ringkasan.
const Version = "1"

const (
	awalanKabupaten = "Kabupaten "
	awalanKota      = "Kota "
)

// Daerah adalah satu daerah standar. ID = kode BPS, Nama = "Kabupaten X" atau "Kota X".
type Daerah struct {
	ID, Nama string
}

type entry struct {
	id string
	re *regexp.Regexp
}

// Parser mencocokkan teks mentah ke ID daerah. Aman dipakai bersamaan setelah dibuat.
type Parser struct {
	entries []entry
}

// New menyusun pola per daerah. Error bila nama tidak diawali "Kabupaten "/"Kota ", atau ID/nama ganda.
func New(list []Daerah) (*Parser, error) {
	ids := map[string]bool{}
	names := map[string]bool{}
	kota := map[string]bool{}
	dasarOf := make([]string, len(list))
	for i, d := range list {
		var dasar string
		switch {
		case strings.HasPrefix(d.Nama, awalanKabupaten):
			dasar = strings.TrimPrefix(d.Nama, awalanKabupaten)
		case strings.HasPrefix(d.Nama, awalanKota):
			dasar = strings.TrimPrefix(d.Nama, awalanKota)
			kota[strings.ToLower(dasar)] = true
		default:
			return nil, fmt.Errorf("parserdaerah: nama %q harus diawali %q atau %q", d.Nama, awalanKabupaten, awalanKota)
		}
		if strings.TrimSpace(dasar) == "" {
			return nil, fmt.Errorf("parserdaerah: nama %q kosong setelah awalan", d.Nama)
		}
		if ids[d.ID] {
			return nil, fmt.Errorf("parserdaerah: id %q ganda", d.ID)
		}
		key := strings.ToLower(d.Nama)
		if names[key] {
			return nil, fmt.Errorf("parserdaerah: nama %q ganda", d.Nama)
		}
		ids[d.ID], names[key] = true, true
		dasarOf[i] = dasar
	}

	p := &Parser{}
	for i, d := range list {
		dasar := strings.Join(strings.Fields(dasarOf[i]), " ")
		q := strings.ReplaceAll(regexp.QuoteMeta(dasar), " ", `\s+`)
		var pat string
		switch {
		case strings.HasPrefix(d.Nama, awalanKota):
			pat = `^((kota|kodya)\s+)?` + q + `$`
		case kota[strings.ToLower(dasar)]:
			pat = `^(kabupaten|kab\.?)\s+` + q + `$`
		default:
			pat = `^((kabupaten|kab\.?)\s+)?` + q + `$`
		}
		re, err := regexp.Compile("(?i)" + pat)
		if err != nil {
			return nil, fmt.Errorf("parserdaerah: pola %q: %w", d.Nama, err)
		}
		p.entries = append(p.entries, entry{id: d.ID, re: re})
	}
	return p, nil
}

// Parse mengembalikan ID daerah untuk teks mentah; ok=false bila tidak ada yang cocok.
func (p *Parser) Parse(raw string) (id string, ok bool) {
	s := strings.Join(strings.Fields(raw), " ")
	if s == "" {
		return "", false
	}
	for _, e := range p.entries {
		if e.re.MatchString(s) {
			return e.id, true
		}
	}
	return "", false
}
