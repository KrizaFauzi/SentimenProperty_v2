package parserdaerah

import (
	"strings"
	"testing"
)

func mustNew(t *testing.T, list []Daerah) *Parser {
	t.Helper()
	p, err := New(list)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return p
}

func TestParse(t *testing.T) {
	p := mustNew(t, jatim)
	cases := map[string]string{
		"Kabupaten Malang": "3507", "kab malang": "3507", "Kab. Malang": "3507", "KAB.MALANG": "",
		"Kota Malang": "3573", "Malang": "3573", "kodya malang": "3573",
		"Gresik": "3525", "kab gresik": "3525", "Surabaya": "3578", "Batu": "3579",
		"Malang Kota": "", "Kabupaten Malang Selatan": "", "Jakarta": "", "": "", "Kota Gresik": "",
	}
	for raw, want := range cases {
		id, ok := p.Parse(raw)
		if want == "" {
			if ok {
				t.Errorf("Parse(%q) = %q, want tidak cocok", raw, id)
			}
			continue
		}
		if !ok || id != want {
			t.Errorf("Parse(%q) = %q,%v, want %q", raw, id, ok, want)
		}
	}
}

func TestParseWhitespace(t *testing.T) {
	p := mustNew(t, jatim)
	cases := map[string]string{
		"  KAB.  MALANG ": "3507", "Kota\tMalang": "3573", "Kota\u00a0Malang": "3573",
	}
	for raw, want := range cases {
		if id, ok := p.Parse(raw); !ok || id != want {
			t.Errorf("Parse(%q) = %q,%v, want %q", raw, id, ok, want)
		}
	}
}

func TestEveryStandardNameParsesToItself(t *testing.T) {
	p := mustNew(t, jatim)
	if len(jatim) != 38 {
		t.Fatalf("fixture berisi %d daerah, want 38", len(jatim))
	}
	for _, d := range jatim {
		if id, ok := p.Parse(d.Nama); !ok || id != d.ID {
			t.Errorf("Parse(%q) = %q,%v, want %q", d.Nama, id, ok, d.ID)
		}
	}
}

func TestNoNameMatchesTwoRegions(t *testing.T) {
	p := mustNew(t, jatim)
	for _, d := range jatim {
		dasar := strings.TrimPrefix(strings.TrimPrefix(d.Nama, "Kabupaten "), "Kota ")
		for _, v := range []string{d.Nama, dasar, "kab " + dasar, "kota " + dasar} {
			n := 0
			norm := strings.Join(strings.Fields(v), " ")
			for _, e := range p.entries {
				if e.re.MatchString(norm) {
					n++
				}
			}
			if n > 1 {
				t.Errorf("%q cocok dengan %d pola", v, n)
			}
		}
	}
}

func TestNewRejectsBadList(t *testing.T) {
	bad := map[string][]Daerah{
		"tanpa awalan": {{"3507", "Malang"}},
		"id ganda":     {{"3507", "Kabupaten Malang"}, {"3507", "Kota Malang"}},
		"nama ganda":   {{"3507", "Kabupaten Malang"}, {"3573", "Kabupaten Malang"}},
	}
	for name, list := range bad {
		if _, err := New(list); err == nil {
			t.Errorf("%s: New seharusnya error", name)
		}
	}
}
