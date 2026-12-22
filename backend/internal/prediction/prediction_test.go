package prediction

import (
	"reflect"
	"testing"
)

func TestParseRows(t *testing.T) {
	rows, err := ParseRows([]byte(`{"row_no":1,"teks":"a","daerah":"Malang","sumber":"","tanggal":"2026-01-02","kind":"pos"}

{"row_no":3,"teks":"b","daerah":"","sumber":"","tanggal":"","kind":null}`))
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	if rows[0].Kind == nil || *rows[0].Kind != "pos" || rows[1].Kind != nil || rows[1].RowNo != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, bad := range []string{`{`, `{"row_no":1,"teks":"a","kind":"LABEL_1"}`} {
		if _, err := ParseRows([]byte(bad)); err == nil {
			t.Fatalf("%s: harus ditolak", bad)
		}
	}
}

type fakeResolver map[string]string

func (f fakeResolver) Parse(raw string) (string, bool) {
	id, ok := f[raw]
	return id, ok
}

func TestAliasRows(t *testing.T) {
	rows := []Row{
		{Daerah: "Kab. Malang"}, {Daerah: "Kab. Malang"}, {Daerah: ""}, {Daerah: "   "}, {Daerah: "Jakarta"}, {Daerah: "Malang"},
	}
	names, ids := aliasRows(rows, fakeResolver{"Kab. Malang": "3507", "Malang": "3573"})
	if want := []string{"Kab. Malang", "Jakarta", "Malang"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %q, want %q", names, want)
	}
	if len(ids) != 3 || ids[0] == nil || *ids[0] != "3507" || ids[1] != nil || ids[2] == nil || *ids[2] != "3573" {
		t.Fatalf("ids = %v", ids)
	}
}

func TestAspectRows(t *testing.T) {
	got := aspectRows("r1", []aspectText{
		{1, "Lokasi strategis tapi mahal"},
		{2, "Terimakasih"},
		{3, "bebas banjir"},
	})
	want := [][]any{{"r1", 1, "Harga"}, {"r1", 1, "Akses"}, {"r1", 3, "Banjir"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
