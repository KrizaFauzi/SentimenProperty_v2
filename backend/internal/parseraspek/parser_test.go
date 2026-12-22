package parseraspek

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"":                                              "",
		"Terimakasih, pelayanan bagus":                  "",
		"BEBAS BANJIR!":                                 "Banjir",
		"tolong gorong-gorongnya":                       "Banjir",
		"Sertifikat SHM belum jadi":                     "Legalitas tanah",
		"surat-suratnya lengkap":                        "Legalitas tanah",
		"Harganya terjangkau":                           "Harga",
		"satpamnya ramah, murah senyum":                 "Keamanan",
		"tiket murah":                                   "",
		"Aman dan nyaman":                               "Keamanan",
		"suasananya nyaman":                             "",
		"aman dari banjir":                              "Banjir",
		"listrik aman":                                  "Fasilitas",
		"legalitas aman":                                "Legalitas tanah",
		"jalan\n  rusak":                                "Akses",
		"jalannya lebar":                                "Akses",
		"buat jalan-jalan sore":                         "",
		"proses berjalan lancar":                        "",
		"jauh dari pusat kota":                          "Akses",
		"jauh dari kebisingan":                          "",
		"Lokasinya sangat bagus":                        "Akses",
		"kecamatan Taman, kota Madiun":                  "",
		"ada taman bermain":                             "Fasilitas",
		"mushollah dan parkiran luas":                   "Fasilitas",
		"air pdam sering mati":                          "Fasilitas",
		"jual air galon":                                "",
		"wisata air terjun":                             "",
		"problem utama":                                 "",
		"Lokasi strategis, tapi mahal dan rawan banjir": "Banjir,Harga,Akses",
		"rawan mati lampu":                              "",
		"rawan maling":                                  "Keamanan",
		"berlokassi di Jalan Joko Tole":                 "",
		"tempatnya setrategis":                          "Akses",
		"nyaman, trategis":                              "Akses",
	} {
		got := Parse(text)
		if got == nil {
			t.Errorf("%q: nil, harus slice kosong", text)
		}
		if s := strings.Join(got, ","); s != want {
			t.Errorf("%q = %q, want %q", text, s, want)
		}
	}
}

func TestNames(t *testing.T) {
	if got := strings.Join(Names(), ","); got != "Banjir,Legalitas tanah,Harga,Keamanan,Akses,Fasilitas" {
		t.Fatalf("Names = %s", got)
	}
	Names()[0] = "x"
	if Names()[0] != "Banjir" {
		t.Error("Names harus salinan")
	}
}
