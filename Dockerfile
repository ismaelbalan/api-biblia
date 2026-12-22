# Etapa 1: compilación estática del binario Go
FROM golang:alpine AS builder

WORKDIR /src

# Cacheo de dependencias
COPY go.mod go.sum ./
RUN go mod download

# Código fuente
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY slices/ ./slices/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api-biblia ./cmd/api

# Etapa 2: imagen final minimalista
FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=builder /out/api-biblia /app/api-biblia

RUN mkdir -p /app/data

ENV PORT=8080 \
    GIN_MODE=release \
    BIBLE_API_TIMEOUT_SECONDS=10 \
    FAVORITES_FILE=/app/data/favorites.json

EXPOSE 8080

CMD ["/app/api-biblia"]
