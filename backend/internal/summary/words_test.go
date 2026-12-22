package summary

import (
	"reflect"
	"testing"
)

func TestWords(t *testing.T) {
	got := Words("Banjir banjir!! di Perumahan, 2x yg parah 😡")
	want := []string{"banjir", "perumahan", "parah"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Words = %v, want %v", got, want)
	}
}

func TestStopwords(t *testing.T) {
	for _, w := range []string{"yang", "dan", "di", "ke", "dari", "ini", "itu", "untuk", "dengan", "tidak", "ada", "juga", "sangat", "sudah", "saya", "nya", "aja", "yg", "dgn", "gak"} {
		if _, ok := stopwords[w]; !ok {
			t.Errorf("%q bukan stopword", w)
		}
	}
}
