# syntax=docker/dockerfile:1
# API binary + Go/Node toolchains for the local exercise runner.

FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/api ./cmd/api

FROM golang:1.25-bookworm
RUN apt-get update \
  && apt-get install -y --no-install-recommends curl ca-certificates \
  && curl -fsSL https://deb.nodesource.com/setup_20.x | bash - \
  && apt-get install -y --no-install-recommends nodejs \
  && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=build /out/api /app/api

ENV HOME=/tmp \
    GOCACHE=/tmp/go-cache \
    GOTMPDIR=/tmp \
    PORT=4000

EXPOSE 4000
CMD ["/app/api"]
