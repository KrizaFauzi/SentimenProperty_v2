<div align="center">

<img src="frontend/src/lib/assets/logo.png" alt="Logo Sentimen Properti" width="360" />

<p>
  Analisis sentimen publik terhadap properti, dipetakan per daerah,<br />
  untuk membantu perusahaan properti memutuskan langkah di tiap daerah.
</p>

<p>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27" />
  <img src="https://img.shields.io/badge/Python-3.13-3776AB?logo=python&logoColor=white" alt="Python 3.13" />
  <img src="https://img.shields.io/badge/SvelteKit-SPA-FF3E00?logo=svelte&logoColor=white" alt="SvelteKit" />
  <img src="https://img.shields.io/badge/PostgreSQL-17%20%2B%20PostGIS-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL 17 + PostGIS" />
  <img src="https://img.shields.io/badge/Redis-8-FF4438?logo=redis&logoColor=white" alt="Redis 8" />
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white" alt="Docker Compose" />
</p>

</div>

---

Teks dari ulasan, media sosial, forum, dan berita diolah menjadi skor sentimen per daerah dan
per aspek: harga, akses, banjir, keamanan, fasilitas, dan legalitas tanah.

## Cara kerja

```
Unggah CSV → Anotasi → Training → Aktifkan model → Ringkasan dan Peta Daerah
```

1. **Unggah dataset.** CSV tanpa label, maksimal 30 MB. Kolom `teks` wajib; `daerah`, `sumber`, dan
   `tanggal` (YYYY-MM-DD) opsional.
2. **Anotasi.** Model klasifikasi teks dari Hugging Face memberi label positif, netral, atau negatif ke
   setiap teks. Hasilnya hanya dipakai sebagai bahan training.
3. **Training.** Latih model sendiri dari hasil anotasi: TF-IDF dengan SVM, Naive Bayes, Regresi
   Logistik, Random Forest, atau KNN. Preprocessing memakai Sastrawi.
4. **Aktifkan.** Model menebak semua dataset akun, lalu menggantikan model aktif sebelumnya. Dataset yang
   diunggah sesudahnya ditebak otomatis.
5. **Baca hasil.** Semua angka di Ringkasan dan Peta Daerah berasal dari tebakan model aktif.

Peta mencakup 38 kabupaten/kota di Jawa Timur. Skor sentimen = (positif − negatif) / total; daerah dengan
kurang dari 15 teks ditandai "Data kurang". Aspek dikenali dengan regex, dan sentimennya mengikuti label
seluruh teks.

## Teknologi

| Bagian | Teknologi |
|---|---|
| Frontend | SvelteKit (SPA), Tailwind v4, Leaflet + Geoman, Chart.js, d3-cloud, Motion; disajikan nginx |
| Backend | Go (`net/http`), pgx, goose, go-redis, aws-sdk-go-v2 |
| ML | Python, FastAPI (`ml-api`) dan worker antrean (`ml-worker`), scikit-learn, Transformers + PyTorch (CPU), Sastrawi, pandas |
| Data | PostgreSQL 17 + PostGIS, Redis 8 (antrean job dan cache), SeaweedFS (penyimpanan S3) |

Browser hanya berbicara dengan backend Go. Pekerjaan ML yang cepat (pratinjau preprocessing) lewat HTTP ke
`ml-api`, sedangkan yang lama (unduh model, anotasi, training, tebakan) lewat antrean Redis ke `ml-worker`.
Penjelasan lengkapnya ada di [`prompt/ARCHITECTURE.md`](prompt/ARCHITECTURE.md).

## Prasyarat

- Docker dengan Docker Compose
- `make`
- Untuk mode dev: Go 1.27+ (backend) dan [bun](https://bun.sh) (frontend)
- Ruang disk yang cukup: image ML berisi PyTorch (±4 GB), jadi build pertama lama
- Internet, untuk mengunduh model Hugging Face, login Google, dan tile peta

Python **tidak** perlu dipasang di host: semua perintah ML berjalan di container.

## Mulai

```sh
cp .env.dev.example .env   # make dev: email ditangkap Mailpit (http://localhost:8025)
# atau
cp .env.up.example .env    # make up: email dikirim sungguhan lewat Gmail (isi tiga nilai "ISI")
```

Kedua file berisi kunci yang sama; bedanya hanya blok email (SMTP).

Lalu pilih salah satu mode:

| Mode | Perintah | Buka |
|---|---|---|
| Dev harian (hot reload, satu terminal) | `make dev` | http://localhost:3000 |
| Full stack (seperti production) | `make up` | http://localhost:3000 |

Keduanya memakai port yang sama, jadi jalankan `make down` sebelum berganti mode. Di mode full stack,
perubahan kode butuh `make restart` (atau `make restart S="backend"`). Migrasi database jalan otomatis saat
backend start. Jalankan `make` tanpa argumen untuk melihat semua perintah.

### Akun

Daftar di `/signup` dengan email dan sandi, lalu klik tautan verifikasi di email. Di mode dev, emailnya ada
di Mailpit (http://localhost:8025).

Masuk dengan Google bersifat opsional: isi `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, dan
`GOOGLE_REDIRECT_URL` di `.env`, atau kosongkan ketiganya. Backend gagal start bila hanya sebagian yang
terisi. Cara membuat OAuth client ada di [`prompt/Feature-BE/AUTH.md`](prompt/Feature-BE/AUTH.md).

Setelah mengubah `.env`, jalankan ulang backend; hot reload tidak membacanya lagi.

### Mencoba dengan data

1. Di Model & Dataset, unggah `data/gmaps-jatim/dataset.csv` (2.302 ulasan Google Maps tentang perumahan
   di Jawa Timur).
2. Di halaman yang sama, tambahkan model Hugging Face, mis. `crypter70/IndoBERT-Sentiment-Analysis`, dan
   tunggu sampai "Siap pakai".
3. Jalankan Anotasi, lalu Training.
4. Kembali ke Model & Dataset dan klik Aktifkan.

Pada dataset ini, di CPU mesin dev, anotasi memakan waktu sekitar 4,5 menit dan tebakan pertama sekitar
7 menit.

## Halaman

| Rute | Isi |
|---|---|
| `/` | Landing page dengan data contoh |
| `/signup`, `/login` | Daftar dan masuk, dengan email + sandi atau Google |
| `/forgot-password`, `/reset-password` | Lupa sandi dan atur ulang lewat tautan email |
| `/dashboard` | Ringkasan: angka utama, peta, peringkat daerah, word cloud, tren, aspek, daftar teks |
| `/dashboard/map` | Peta Daerah: filter periode dan aspek, rincian per daerah, tabel daerah × aspek |
| `/dashboard/annotation` | Anotasi dataset dengan model Hugging Face |
| `/dashboard/training` | Training: algoritma, preprocessing, progres, evaluasi |
| `/dashboard/models` | Model & Dataset: versi model, aktivasi, unggah dataset, model Hugging Face |
| `/health_info` | Cek integrasi: status layanan, job `ping`, demo peta dan grafik |

Semua halaman `/dashboard` butuh login, dan tiap akun hanya melihat datanya sendiri. Di mode dev, tambahkan
`?contoh` ke URL halaman dashboard untuk melihat data contoh.

## Pemeriksaan

```sh
make lint   # gofmt + go vet, ruff, svelte-check + eslint
make test   # go test, pytest, vitest
```

Khusus frontend:

```sh
cd frontend && bun run check && bun run lint && bun run test && bun run build
```

Test integrasi Go mengosongkan tabel, jadi jalankan hanya ke database terpisah `sentimen_test`. Perintahnya
ada di [`prompt/Feature-BE/hasil_anotasi.md`](prompt/Feature-BE/hasil_anotasi.md).

## Struktur repo

```
backend/              Go: satu-satunya API publik
ml/                   Python: ml-api dan ml-worker (satu image)
frontend/             SvelteKit SPA
data/                 dataset contoh
docker/<image>/       compose.yaml (dan Dockerfile bila perlu) per image
docker-compose.yaml   hanya meng-include docker/*/compose.yaml
scripts/dev.sh        dipakai make dev
prompt/               dokumen kerja
```

## Dokumen

| Dokumen | Isi |
|---|---|
| [`prompt/ARCHITECTURE.md`](prompt/ARCHITECTURE.md) | Arsitektur, kontrak API dan antrean, port, cara menjalankan |
| [`prompt/DATABASE.md`](prompt/DATABASE.md) | Tabel, migrasi, dan pemilik data |
| [`prompt/SYSTEM DESIGN.md`](<prompt/SYSTEM DESIGN.md>) | Sistem desain: warna, tipografi, komponen, navigasi HP |
| [`prompt/AGENTS.md`](prompt/AGENTS.md) | Konvensi kode dan state kerja terkini |
| [`prompt/Feature-BE/`](prompt/Feature-BE) | Spesifikasi per fitur: auth, dataset, anotasi, training, dashboard, peta, aspek |
| [`prompt/complex-problem/`](prompt/complex-problem) | Keputusan besar: data per akun, label dari model aktif |

## Batasan

Aplikasi ini masih prototipe. Sebelum dibuka ke publik, perhatikan:

- Semua port hanya bind ke `127.0.0.1`. TLS, CI/CD, dan deploy production belum ada.
- Siapa pun bisa mendaftar; belum ada peran admin atau daftar email yang diizinkan.
- Rate limit hanya ada di rute masuk dan kirim email. Di `make up`, semua pengunjung berbagi satu batas per
  IP; di belakang Cloudflare, isi `CLIENT_IP_HEADER=CF-Connecting-IP`.
- Hanya satu anotasi dan satu training yang bisa berjalan dalam satu waktu, untuk semua akun.
- Metrik model mengukur kecocokan dengan label anotasi Hugging Face, bukan dengan label manusia. Ketepatan
  regex aspek belum diukur.
- Kredensial database dan S3 di `.env.dev.example` / `.env.up.example` hanya untuk dev.
- Tile peta dari `tile.openstreetmap.org` hanya untuk dev; ganti penyedia sebelum rilis.

## Sumber data peta

- Landing: BPS 2020 via [geoBoundaries](https://www.geoboundaries.org), lisensi CC BY 3.0 IGO.
- Dashboard: BPS via [OCHA HDX](https://data.humdata.org/dataset/cod-ab-idn), 38 kabupaten/kota Jawa Timur,
  lisensi CC BY-IGO.
