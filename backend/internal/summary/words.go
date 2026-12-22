package summary

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// stopwords adalah kata umum yang tidak ikut word cloud.
var stopwords = func() map[string]struct{} {
	m := map[string]struct{}{}
	for _, w := range strings.Fields(`
		yang dan di ke dari ini itu untuk dengan tidak ada juga sangat sudah saya nya aja yg dgn gak
		atau pada akan bisa lebih karena oleh jadi saat sama tapi tetapi kalau kalo kami kita mereka
		dia anda kamu sih deh dong lah kok pun masih belum hanya sekali banget udah udh tdk ga nggak
		lagi dalam agar supaya bila jika para seperti sebuah satu dua yaitu yakni adalah ialah
		sedang telah pernah harus mau ingin hingga sampai antara serta tanpa`) {
		m[w] = struct{}{}
	}
	return m
}()

// Words mengembalikan kata unik dalam teks: huruf kecil, urut kemunculan, hanya huruf,
// minimal 3 huruf, tanpa stopword.
func Words(text string) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if utf8.RuneCountInString(w) < 3 {
			continue
		}
		if _, ok := stopwords[w]; ok {
			continue
		}
		if _, ok := seen[w]; ok {
			continue
		}
		seen[w] = struct{}{}
		out = append(out, w)
	}
	return out
}
