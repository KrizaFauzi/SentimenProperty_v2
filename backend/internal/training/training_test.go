package training

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseResult(t *testing.T) {
	ok := `{"train":8,"test":6,"confusion":[[1,0,1],[0,2,0],[0,1,1]]}`
	r, err := ParseResult([]byte(ok))
	if err != nil {
		t.Fatal(err)
	}
	if r.Train != 8 || r.Test != 6 || !reflect.DeepEqual(r.Confusion, [][]int{{1, 0, 1}, {0, 2, 0}, {0, 1, 1}}) {
		t.Fatalf("result = %+v", r)
	}
	bad := map[string]string{
		"bukan 3x3 (baris)": `{"train":1,"test":1,"confusion":[[1,0,0],[0,0,0]]}`,
		"bukan 3x3 (kolom)": `{"train":1,"test":1,"confusion":[[1,0],[0,0],[0,0]]}`,
		"negatif":           `{"train":1,"test":0,"confusion":[[1,0,0],[0,0,0],[0,0,-1]]}`,
		"jumlah beda test":  `{"train":1,"test":5,"confusion":[[1,0,0],[0,0,0],[0,0,0]]}`,
		"tanpa confusion":   `{"train":1,"test":0}`,
		"JSON rusak":        `{`,
		"bukan objek":       `[]`,
		"train negatif":     `{"train":-1,"test":0,"confusion":[[0,0,0],[0,0,0],[0,0,0]]}`,
	}
	for name, body := range bad {
		if _, err := ParseResult([]byte(body)); !errors.Is(err, ErrBadResult) {
			t.Errorf("%s: err = %v, want ErrBadResult", name, err)
		}
	}
}

func TestKeys(t *testing.T) {
	if DataKey("x") != "trainings/x/data.jsonl" || DataPrefix("x") != "trainings/x/" ||
		ArtifactPrefix("x") != "trained/x/" || ResultKey("x") != "trained/x/result.json" {
		t.Fatal("kunci objek salah")
	}
}
