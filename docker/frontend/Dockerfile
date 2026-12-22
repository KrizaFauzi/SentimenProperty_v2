# Build context: root repo (agar nginx.conf di docker/frontend/ ikut terbaca
# tanpa BuildKit). Root .dockerignore membatasi isi context ke frontend/ dan docker/frontend/.
# Target: runtime (nginx, default compose) | dev (lint & test, source di-mount).
FROM oven/bun:1 AS dev
WORKDIR /app
COPY frontend/package.json frontend/bun.lock ./
RUN bun install --frozen-lockfile

FROM dev AS build
COPY frontend/ .
RUN bun run build

FROM nginx:alpine AS runtime
COPY docker/frontend/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/build /usr/share/nginx/html
EXPOSE 80
