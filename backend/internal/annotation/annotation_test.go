package annotation

import (
	"errors"
	"testing"
)

func TestLabelMapValidate(t *testing.T) {
	labels := []string{"POSITIVE", "NEUTRAL", "NEGATIVE"}
	ok := LabelMap{"POSITIVE": "pos", "NEUTRAL": "neu", "NEGATIVE": "ignore"}
	if err := ok.Validate(labels); err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]LabelMap{
		"kosong":        {},
		"kurang":        {"POSITIVE": "pos", "NEUTRAL": "neu"},
		"lebih":         {"POSITIVE": "pos", "NEUTRAL": "neu", "NEGATIVE": "neg", "X": "pos"},
		"nilai salah":   {"POSITIVE": "positif", "NEUTRAL": "neu", "NEGATIVE": "neg"},
		"semua abaikan": {"POSITIVE": "ignore", "NEUTRAL": "ignore", "NEGATIVE": "ignore"},
	} {
		if !errors.Is(m.Validate(labels), ErrInvalidLabelMap) {
			t.Errorf("%s: want ErrInvalidLabelMap", name)
		}
	}
}

func TestLabelMapKind(t *testing.T) {
	m := LabelMap{"POSITIVE": "pos", "NEUTRAL": "ignore"}
	if k, ok := m.Kind("POSITIVE"); !ok || k == nil || *k != "pos" {
		t.Fatalf("POSITIVE = %v %v", k, ok)
	}
	if k, ok := m.Kind("NEUTRAL"); !ok || k != nil {
		t.Fatalf("NEUTRAL = %v %v, want nil true", k, ok)
	}
	if _, ok := m.Kind("NEGATIVE"); ok {
		t.Fatal("NEGATIVE: want not ok")
	}
}

func TestParseResults(t *testing.T) {
	body := []byte(`{"row_no":1,"teks":"a","daerah":"Kota Surabaya","sumber":"Google Maps","tanggal":"2025-01-02","label":"POSITIVE","score":0.9}` +
		"\n\n" + `{"row_no":3,"teks":"b","daerah":"","sumber":"","tanggal":"","label":"NEGATIVE","score":0.5}` + "\n")
	rows, err := ParseResults(body)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResultRow{
		{RowNo: 1, Teks: "a", Daerah: "Kota Surabaya", Sumber: "Google Maps", Tanggal: "2025-01-02", Label: "POSITIVE", Score: 0.9},
		{RowNo: 3, Teks: "b", Label: "NEGATIVE", Score: 0.5},
	}
	if len(rows) != len(want) || rows[0] != want[0] || rows[1] != want[1] {
		t.Fatalf("rows = %+v", rows)
	}
	if _, err := ParseResults([]byte("{\"row_no\":1}\nbukan json\n")); err == nil {
		t.Fatal("want error for garbage line")
	}
}
