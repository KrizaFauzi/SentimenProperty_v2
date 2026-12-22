package training

// Algorithm adalah satu pilihan algoritma yang ditanam di kode. Id dan urutan harus sama dengan ALGORITHMS di
// ml/src/ml/train.py (dijaga test di kedua sisi).
type Algorithm struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Features string `json:"features"`
	Model    string `json:"model"`
}

// Library adalah pustaka bahasa untuk stopword dan lemmatization (LIBRARIES di ml/src/ml/preprocess.py).
type Library struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

var Algorithms = []Algorithm{
	{"svm", "TF-IDF + SVM", "TF-IDF", "SVM"},
	{"nb", "TF-IDF + Naive Bayes", "TF-IDF", "Naive Bayes"},
	{"logreg", "TF-IDF + Regresi Logistik", "TF-IDF", "Regresi Logistik"},
	{"rf", "TF-IDF + Random Forest", "TF-IDF", "Random Forest"},
	{"knn", "TF-IDF + KNN", "TF-IDF", "KNN"},
}

var Libraries = []Library{{"sastrawi", "Sastrawi"}}

// KnownAlgorithm: id ada di Algorithms.
func KnownAlgorithm(id string) bool {
	for _, a := range Algorithms {
		if a.ID == id {
			return true
		}
	}
	return false
}

// KnownLibrary: id ada di Libraries.
func KnownLibrary(id string) bool {
	for _, l := range Libraries {
		if l.ID == id {
			return true
		}
	}
	return false
}
