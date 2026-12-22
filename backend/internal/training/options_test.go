package training

import (
	"reflect"
	"testing"
)

func TestAlgorithmIDs(t *testing.T) {
	var ids []string
	for _, a := range Algorithms {
		ids = append(ids, a.ID)
		if a.Label == "" || a.Features != "TF-IDF" || a.Model == "" {
			t.Errorf("algoritma tidak lengkap: %+v", a)
		}
	}
	if want := []string{"svm", "nb", "logreg", "rf", "knn"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if Algorithms[0].Label != "TF-IDF + SVM" || Algorithms[2].Model != "Regresi Logistik" {
		t.Fatalf("label/model salah: %+v", Algorithms)
	}
}

func TestLibraryIDs(t *testing.T) {
	if !reflect.DeepEqual(Libraries, []Library{{"sastrawi", "Sastrawi"}}) {
		t.Fatalf("libraries = %v", Libraries)
	}
}

func TestKnown(t *testing.T) {
	for _, id := range []string{"svm", "nb", "logreg", "rf", "knn"} {
		if !KnownAlgorithm(id) {
			t.Errorf("%s harus dikenal", id)
		}
	}
	if KnownAlgorithm("") || KnownAlgorithm("bert") || KnownAlgorithm("SVM") {
		t.Error("algoritma asing harus ditolak")
	}
	if !KnownLibrary("sastrawi") || KnownLibrary("nltk") || KnownLibrary("") {
		t.Error("KnownLibrary salah")
	}
}
