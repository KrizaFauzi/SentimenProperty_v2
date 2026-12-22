package annotator

import (
	"reflect"
	"testing"
)

func TestStorageKey(t *testing.T) {
	if got := StorageKey("a/b", "abc"); got != "annotators/a/b/abc/" {
		t.Fatalf("StorageKey = %q", got)
	}
}

func TestSortLabels(t *testing.T) {
	got := sortLabels(map[string]string{"10": "j", "2": "b", "0": "a", "x": "?"})
	want := []Label{{ID: 0, Name: "a"}, {ID: 2, Name: "b"}, {ID: 10, Name: "j"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sortLabels = %+v, want %+v", got, want)
	}
}
