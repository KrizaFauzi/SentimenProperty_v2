# Build context: backend/.
# Target: runtime (production, default compose) | dev (lint & test, source di-mount).
FROM golang:1.27-alpine AS dev
ENV CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM dev AS build
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot AS runtime
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
