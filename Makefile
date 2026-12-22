# Semua target dijalankan dari root repo. Mode dev native (dev-be, dev-fe) butuh .env
# (cp .env.dev.example .env; make up + Gmail: .env.up.example). ML, lint, dan test berjalan di Docker: tidak butuh
# uv/Python di host.
#
# `make` tanpa argumen menampilkan bantuan. Teks bantuan diambil dari komentar
# `## …` di baris target, dan `##@ …` untuk judul grup: tambahkan keduanya untuk target baru.
.DEFAULT_GOAL := help
.PHONY: help up down restart logs dev dev-infra dev-be dev-ml-api dev-ml-worker dev-fe lint test

# Jalankan satu perintah di container tools (profil "tools"), lalu hapus containernya.
TOOLS = docker compose run --rm --build --no-deps

help: ## Tampilkan daftar perintah ini
	@printf '\033[1mSentimen Properti\033[0m — pemakaian: make <perintah>\n\n'
	@awk 'BEGIN { FS = ":.*## " } \
		/^##@ / { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } \
		/^[a-zA-Z0-9_-]+:.*## / { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
	@printf '\nContoh: make up · make restart S=backend · make logs S="backend ml-worker"\n'

##@ Full stack (semua di Docker, seperti production)

up: ## Build & jalankan 8 container → http://localhost:3000 (email dev: http://localhost:8025)
	docker compose up -d --build --wait

down: ## Hentikan semua container (termasuk dev & tools)
	docker compose --profile '*' down

restart: ## Build ulang & jalankan ulang; pilih layanan: make restart S="backend"
	docker compose up -d --build --force-recreate --wait $(if $(S),--no-deps) $(S)

logs: ## Ikuti log; pilih layanan: make logs S="backend ml-worker"
	@if [ -z "$$(docker compose --profile '*' ps -q $(S))" ]; then \
		echo "Tidak ada container$(if $(S), untuk '$(S)',) yang berjalan. Jalankan dulu: make up (atau make dev-infra)."; \
		exit 1; \
	fi
	@docker compose --profile '*' logs -f --tail=100 $(S)

##@ Dev harian (hot reload)

dev: dev-infra ## Semua sekaligus: infra + backend + ML API + worker + frontend → :3000
	@./scripts/dev.sh

dev-infra: ## Hanya postgres, redis, seaweedfs, mailpit (Docker); dev-* di bawah butuh ini
	docker compose up -d --wait postgres redis seaweedfs mailpit

dev-be: ## Backend Go + hot reload (native, butuh Go & .env) → :8080
	cd backend && set -a && . ../.env && set +a && go tool air

dev-ml-api: ## ML API + --reload (Docker) → :8000. Jangan bersamaan dengan make up
	docker compose up --build --no-deps ml-api-dev

dev-ml-worker: ## Worker antrean ML + auto-restart saat kode berubah (Docker)
	docker compose up --build --no-deps ml-worker-dev

dev-fe: ## Frontend Vite (native, butuh bun) → :3000 (FRONTEND_HOST_PORT), proxy /api → :8080
	cd frontend && bun run dev

##@ Pemeriksaan (Docker)

lint: ## gofmt + go vet, ruff, svelte-check + eslint
	$(TOOLS) backend-tools sh -c 'test -z "$$(gofmt -l .)" && go vet ./...'
	$(TOOLS) ml-tools sh -c 'ruff check --no-cache . && ruff format --no-cache --check .'
	$(TOOLS) frontend-tools sh -c 'bun run check && bun run lint'

test: ## go test, pytest, vitest
	$(TOOLS) backend-tools go test ./...
	$(TOOLS) ml-tools pytest -q -p no:cacheprovider
	$(TOOLS) frontend-tools bun run test
