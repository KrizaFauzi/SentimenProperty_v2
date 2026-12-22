#!/usr/bin/env bash
# `make dev`: jalankan backend, ML API, ML worker, dan frontend sekaligus di satu
# terminal, log diberi label berwarna. Ctrl-C menghentikan semuanya; infra
# (postgres, redis, seaweedfs) tetap jalan, hentikan dengan `make down`.
# Kalau satu proses berhenti (mis. error saat start), yang lain ikut dihentikan.
set -u
cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
	echo "Belum ada .env. Jalankan dulu: cp .env.dev.example .env"
	exit 1
fi
if [ -n "$(docker compose ps -q backend frontend ml-api ml-worker 2>/dev/null)" ]; then
	echo "Stack 'make up' masih jalan (port bentrok). Hentikan dulu: make down"
	exit 1
fi

# Job control: tiap proses di process group sendiri, jadi Ctrl-C hanya sampai ke
# skrip ini, lalu diteruskan rapi ke tiap grup (docker compose sempat mematikan
# containernya sendiri).
set -m
pids=()

run() {
	local prefix
	prefix=$(printf '\033[%sm%-9s\033[0m│ ' "$1" "$2")
	# stdin dari /dev/null: proses latar yang membaca terminal akan di-stop (SIGTTIN).
	# sed mengabaikan SIGINT agar tetap meneruskan log penutup sampai pipa ditutup.
	(make --no-print-directory "$3" </dev/null 2>&1 | {
		trap '' INT
		sed -u "s/^/$prefix/"
	}) &
	pids+=($!)
}

stop() {
	trap '' INT TERM
	echo "Menghentikan semua proses dev…"
	for p in "${pids[@]}"; do kill -INT -- "-$p" 2>/dev/null; done
	wait
	exit 0
}
trap stop INT TERM

run 34 backend dev-be
run 35 ml-api dev-ml-api
run 33 ml-worker dev-ml-worker
run 36 frontend dev-fe

port=$(sed -n 's/^FRONTEND_HOST_PORT=//p' .env)
echo "Frontend → http://localhost:${port:-3000} · backend → :8080 · ml-api → :8000. Ctrl-C untuk berhenti."
wait -n
stop
