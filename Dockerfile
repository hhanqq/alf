# Интерфейс: React + core-components, собирается в web/dist.
FROM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY contracts/paid-products.json /contracts/paid-products.json
COPY web/ ./
RUN npm run build

# Один образ на все Go-сервисы: бинарники из cmd/ лежат в /app, нужный выбирается через command.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM alpine:3.22
RUN adduser -D -H app
WORKDIR /app
COPY --from=build /out/ /app/
COPY seed /app/seed
USER app
