# URL Shortener

![CI](https://github.com/GabsZero/url-shortener/actions/workflows/ci.yml/badge.svg)
![Go](https://img.shields.io/github/go-mod/go-version/GabsZero/url-shortener)

A URL shortener written in Go, built to practice scalability patterns: load balancing across app instances, Redis caching, and application-level sharding across two MySQL databases.

## Architecture

```mermaid
flowchart LR
    client([Client]) --> nginx[nginx<br/>load balancer :9999]
    subgraph app [Go app servers]
        s1[server-1 :8080]
        s2[server-2 :8081]
    end
    nginx --> s1
    nginx --> s2
    app --> redis[(Redis<br/>cache)]
    app -->|first char a-z, A-E| db1[(mysql-1<br/>shard 1)]
    app -->|any other first char| db2[(mysql-2<br/>shard 2)]
```

- **Load balancing:** nginx spreads requests across two identical Go servers (round robin).
- **Sharding:** the first character of the short code decides which MySQL database stores the URL. Codes starting with `a`–`z` or `A`–`E` go to shard 1; everything else goes to shard 2.
- **Caching:** redirects are served from Redis when possible. On a miss, the server reads the right shard and caches the result until the link expires (at most 24 hours). If Redis is down, redirects keep working from the database.
- **Short codes are case sensitive:** `aBc1234` and `abc1234` are different links (binary collation, unique index).

## Running it

Requirements: Docker with Docker Compose.

```bash
cp .env.example .env
# Replace every "change-me" in .env, for example with: openssl rand -hex 24
docker compose up --build
```

This starts nginx, both app servers, Redis and both MySQL shards. The API is available at `http://localhost:9999`. The first start takes a little longer while MySQL initializes.

## API

### Shorten a URL with a random code

```bash
curl -X POST localhost:9999/shorten-url -d long_url=https://go.dev
```

```json
{"success": true, "message": "Success!", "data": {"short_url": "3zAWvgw"}}
```

### Shorten a URL with a custom code

Custom codes have 8 to 64 characters: letters, numbers, `-` or `_`.

```bash
curl -X POST localhost:9999/custom-short-url -d long_url=https://go.dev -d custom_url=go-website
```

Returns `201` on success, `400` for an invalid URL or code, and `409` if the code is taken.

### Follow a short URL

```bash
curl -i localhost:9999/3zAWvgw
```

Redirects (`303`) to the original URL, or returns `404` if the code does not exist or has expired.

Only `http` and `https` URLs are accepted. An [Insomnia](https://insomnia.rest/) collection with every request is in [`endpoints.json`](endpoints.json); it can also be imported into Postman.

## Tests

```bash
go test ./...
```

The tests cover shard selection, random code generation, and the HTTP handlers (create, redirect from the database and from the cache, expired links, Redis outages), using an in-memory SQLite database and [miniredis](https://github.com/alicebob/miniredis). No Docker needed.

## Project layout

```
main.go                       entry point
nginx/nginx.conf              load balancer config
pkg/Application/Routes        HTTP routes
pkg/Application/Controllers   request handlers
pkg/Services                  sharding and short code generation
pkg/Infrastructure            models and database/cache connections
```

## Roadmap

- [x] Shorten a URL with a random code
- [x] Shorten a URL with a custom code
- [x] Redirect to the original URL
- [x] Load balancing with nginx
- [x] Redis cache for redirects
- [x] Application-level sharding
- [x] Tests and CI
- [ ] Restructure into a more idiomatic Go layout (`cmd/`, `internal/`)
- [ ] Configurable link expiration

## License

[MIT](LICENSE)
