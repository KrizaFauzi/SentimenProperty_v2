# Build context: ml/. Satu image untuk ml-api dan ml-worker (beda command).
# Target: runtime (production, default compose) | dev (lint, test, --reload).
FROM ghcr.io/astral-sh/uv:python3.13-bookworm-slim AS base
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
WORKDIR /app
ENV PATH=/app/.venv/bin:$PATH

# Layer dependensi dulu agar cache tidak pecah saat source berubah.
COPY pyproject.toml uv.lock .python-version ./
RUN uv sync --locked --no-dev --no-install-project

# Dev: + grup dev (pytest, ruff, …). src/ dan tests/ di-mount read-only saat
# dijalankan, jadi tidak ada file yang ditulis ke host.
FROM base AS dev
ENV PYTHONDONTWRITEBYTECODE=1
RUN uv sync --locked --no-install-project
COPY src ./src
RUN uv sync --locked
EXPOSE 8000
CMD ["uvicorn", "ml.api:app", "--host", "0.0.0.0", "--port", "8000", "--reload"]

FROM base AS runtime
COPY src ./src
RUN uv sync --locked --no-dev
RUN useradd --system --uid 10001 app
USER app
EXPOSE 8000
CMD ["uvicorn", "ml.api:app", "--host", "0.0.0.0", "--port", "8000"]
