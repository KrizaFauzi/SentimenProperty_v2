// Package parseraspek mengenali aspek properti yang dibicarakan sebuah teks (banjir, harga, akses, …) lewat
// regex. Murni: tanpa DB dan tanpa I/O. Aspek = topik saja, bukan sentimen: "bebas banjir" tetap aspek Banjir.
// Aturan: prompt/Feature-BE/ASPEK.md.
package parseraspek

import (
	"regexp"
	"strings"
)

// Version naik bila aturan atau daftar aspek berubah: saat backend start teks lama dibaca ulang, dan ikut dalam
// key cache ringkasan dan Peta Daerah.
const Version = "2"

type rule struct {
	name string
	// exclude dibuang dari teks sebelum match dicocokkan (mis. "murah senyum" bukan soal harga).
	exclude, match *regexp.Regexp
}

// words menyusun pola kata utuh; tiap kata boleh berakhiran "nya".
func words(alts ...string) *regexp.Regexp {
	return regexp.MustCompile(`\b(?:` + strings.Join(alts, "|") + `)(?:\s?nya)?\b`)
}

// Urutan = urutan kolom tabel daerah × aspek.
var rules = []rule{
	{
		name:  "Banjir",
		match: words(`banjir`, `kebanjiran`, `banjiran`, `genangan`, `tergenang`, `menggenang`, `rob`, `drainase`, `gorong[ -]?gorong`),
	},
	{
		name: "Legalitas tanah",
		match: words(`legalitas`, `sertifikat`, `sertipikat`, `shm`, `hgb`, `imb`, `pbg`, `ajb`, `bphtb`, `sengketa`,
			`balik nama`, `surat[ -]?surat`, `surat (?:tanah|rumah)`, `perizinan`, `perijinan`, `i[zj]in bangunan`),
	},
	{
		name:    "Harga",
		exclude: words(`murah (?:hati|senyum)`, `harga (?:diri|mati)`, `tiket (?:masuk )?(?:murah|mahal)`),
		match: words(`harga`, `murah`, `termurah`, `mahal`, `kemahalan`, `terjangkau`, `cicilan`, `angsuran`, `kpr`, `dp`,
			`uang muka`, `promo`, `diskon`, `biaya`),
	},
	{
		name: "Keamanan",
		// Aman untuk hal lain: aspeknya hal itu, bukan keamanan lingkungan.
		exclude: words(`aman dari banjir`, `(?:legalitas|listrik|air|surat|sinyal) (?:nya )?aman`),
		match: words(`aman`, `keamanan`, `satpam`, `security`, `securiti`, `scurity`, `sekuriti`, `cctv`, `one gate`,
			`maling`, `kemalingan`, `pencuri`, `pencurian`, `begal`, `rawan (?:kejahatan|kriminal)`, `ronda`, `pos jaga`),
	},
	{
		name: "Akses",
		// Termasuk nama alamat: "berlokasi di Jalan Joko Tole", "warga Jalan Papa Biru".
		exclude: words(`jalan[ -]?jalan`, `jalan kaki`, `jalan keluar`,
			`(?:berlokas+i|terletak|beralamat|alamat|warga) (?:di )?(?:jalan|jln)`),
		match: words(`akses`, `(?:yg)?s?e?s?trategis`, `sestragis`, `dekat`, `deket`, `dkt`, `jalan`, `jln`, `tol`, `macet`,
			`lokasi(?:nya)? (?:(?:yang|yg|sangat|cukup|lumayan) )*(?:bagus|enak|mudah|oke|ok|nyaman|mantap|pas|terpencil)`,
			`jauh (?:dari|dgn|dengan|ke|di) ?(?:\w+ ){0,2}?(?:kota|pusat|pasar|sekolah|kantor|jalan)`),
	},
	{
		name:    "Fasilitas",
		exclude: words(`(?:kecamatan|kec\.?|desa|kelurahan|perum|perumahan|jalan|jl\.?) taman`),
		match: words(`fasilitas`, `fasum`, `fasos`, `masjid`, `mushol+ah?`, `musol+ah?`, `kolam`, `playground`, `lapangan`,
			`taman`, `parkir`, `parkiran`, `pdam`, `listrik`, `penerangan`, `wifi`, `indihome`, `internet`, `gym`,
			`club ?house`, `air (?:bersih|lancar|mati|sering|susah|keruh|jernih)`,
			`(?:kran|keran|pompa|saluran|susah|sumber) air`),
	},
}

// Names mengembalikan daftar aspek (salinan), urut seperti kolom tabel.
func Names() []string {
	out := make([]string, len(rules))
	for i, r := range rules {
		out[i] = r.name
	}
	return out
}

// Parse mengembalikan semua aspek yang disebut teks, urut Names dan tanpa ganda; tidak ada → slice kosong (bukan nil).
func Parse(text string) []string {
	t := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	out := []string{}
	for _, r := range rules {
		s := t
		if r.exclude != nil {
			s = r.exclude.ReplaceAllString(s, "|")
		}
		if r.match.MatchString(s) {
			out = append(out, r.name)
		}
	}
	return out
}
