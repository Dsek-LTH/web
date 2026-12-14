# The poppler image (`--target poppler`): cmd/poppler with poppler's
# pdftotext, which the distroless api image can't hold. It comes first and
# uses only the standard library, so it builds from cmd/poppler alone and
# without BuildKit (docker compose builds it for `make db`).
FROM golang:1.27 AS poppler-build

WORKDIR /src

COPY go.mod ./
COPY cmd/poppler ./cmd/poppler
RUN CGO_ENABLED=0 go build -trimpath -o /out/poppler ./cmd/poppler

FROM alpine:3.24 AS poppler

RUN apk add --no-cache poppler-utils

COPY --from=poppler-build /out/poppler /app/poppler

ENV PORT="8800"

EXPOSE 8800

USER nobody

ENTRYPOINT ["/app/poppler"]

# The api image, the default target: its stages stay last.
FROM golang:1.27 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

# The server, the migration command the deployment runs before it starts
# (`/app/migrate up`), and the seed PR previews fill their own database with
# (`/app/seed`; it wipes the database, so nothing else may run it).
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api \
  && CGO_ENABLED=0 go build -trimpath -o /out/migrate ./cmd/migrate \
  && CGO_ENABLED=0 go build -trimpath -o /out/seed ./cmd/seed

# Includes CA certificates and time zone data (Europe/Stockholm).
FROM gcr.io/distroless/static-debian12:nonroot AS runtime

WORKDIR /app

COPY --from=build /out/api /out/migrate /out/seed ./
# migrate reads them from file://internal/db/migrations, relative to /app.
COPY internal/db/migrations ./internal/db/migrations

ENV ADDR=":8090"

EXPOSE 8090

ENTRYPOINT ["/app/api"]
