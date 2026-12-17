# Restored from git history (deleted in b4267a4) and turned into a multi-stage build.
FROM golang:1.22 AS base
WORKDIR /opt/app/api
COPY go.mod go.sum ./
RUN go mod download

# Development target: mount the source with a volume and run with `go run`.
FROM base AS dev
CMD ["go", "run", "main.go"]

FROM base AS build
COPY . .
RUN CGO_ENABLED=0 go build -o /url-shortener .

# Default target: a small static image.
FROM gcr.io/distroless/static-debian12 AS prod
COPY --from=build /url-shortener /url-shortener
ENTRYPOINT ["/url-shortener"]
