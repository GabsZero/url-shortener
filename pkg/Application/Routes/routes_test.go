package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	models "github.com/gabszero/url-shortener/pkg/Infrastructure/Models"
	repositories "github.com/gabszero/url-shortener/pkg/Infrastructure/Repositories"
	services "github.com/gabszero/url-shortener/pkg/Services"
	"github.com/glebarez/sqlite"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testEnv struct {
	handler http.Handler
	cache   *miniredis.Miniredis
	shards  []*gorm.DB
}

func openShard(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1) // each connection to :memory: is a separate database
	t.Cleanup(func() { sqlDB.Close() })

	// The model's column type is MySQL specific, so the test schema is written by hand.
	err = db.Exec(`CREATE TABLE urls (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		long_url TEXT NOT NULL,
		short_url TEXT NOT NULL UNIQUE,
		is_used NUMERIC,
		expire_date DATETIME
	)`).Error
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	cache := miniredis.RunT(t)
	shards := []*gorm.DB{openShard(t), openShard(t)}
	repositories.UseConnections(shards, redis.NewClient(&redis.Options{Addr: cache.Addr(), MaxRetries: -1}))

	router := Router{}
	return &testEnv{handler: router.Handler(), cache: cache, shards: shards}
}

func (env *testEnv) shardFor(shortUrl string) *gorm.DB {
	us := services.UrlService{}
	return env.shards[us.GetShard(shortUrl[:1])-1]
}

func (env *testEnv) insert(t *testing.T, shortUrl, longUrl string, expire time.Time) {
	t.Helper()
	err := env.shardFor(shortUrl).Create(&models.Url{Short_url: shortUrl, Long_url: longUrl, Expire_date: expire}).Error
	if err != nil {
		t.Fatal(err)
	}
}

func (env *testEnv) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	body := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestRedirectFromDatabaseFillsCache(t *testing.T) {
	env := setup(t)
	env.insert(t, "abcdefg", "https://example.com/a", time.Now().Add(time.Hour))

	rec := env.do(http.MethodGet, "/abcdefg", nil)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "https://example.com/a" {
		t.Fatalf("got %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if got, _ := env.cache.Get("abcdefg"); got != "https://example.com/a" {
		t.Errorf("cache has %q", got)
	}
	if ttl := env.cache.TTL("abcdefg"); ttl <= 0 || ttl > time.Hour {
		t.Errorf("cache TTL = %v, want until the url expires (at most 1h)", ttl)
	}

	stored := models.Url{}
	env.shardFor("abcdefg").First(&stored, "short_url = ?", "abcdefg")
	if !stored.Is_used {
		t.Error("url was not marked as used")
	}
}

func TestRedirectCapsCacheTTL(t *testing.T) {
	env := setup(t)
	env.insert(t, "Zlong01", "https://example.com/long", time.Now().AddDate(100, 0, 0))

	env.do(http.MethodGet, "/Zlong01", nil)

	if ttl := env.cache.TTL("Zlong01"); ttl <= 0 || ttl > 24*time.Hour {
		t.Errorf("cache TTL = %v, want between 0 and 24h", ttl)
	}
}

func TestRedirectFromCache(t *testing.T) {
	env := setup(t)
	env.cache.Set("Fcached", "https://example.com/cached")

	rec := env.do(http.MethodGet, "/Fcached", nil)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "https://example.com/cached" {
		t.Fatalf("got %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRedirectExpiredUrl(t *testing.T) {
	env := setup(t)
	env.insert(t, "abcdefg", "https://example.com/old", time.Now().Add(-time.Minute))

	rec := env.do(http.MethodGet, "/abcdefg", nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
	if env.cache.Exists("abcdefg") {
		t.Error("expired url was cached")
	}
}

func TestRedirectUnknownUrl(t *testing.T) {
	env := setup(t)

	rec := env.do(http.MethodGet, "/nothere", nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
	if body := decode(t, rec); body["success"] != false {
		t.Errorf("body = %v", body)
	}
}

func TestRedirectWorksWhenRedisIsDown(t *testing.T) {
	env := setup(t)
	env.insert(t, "Qdown12", "https://example.com/down", time.Now().Add(time.Hour))
	env.cache.Close()

	rec := env.do(http.MethodGet, "/Qdown12", nil)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "https://example.com/down" {
		t.Fatalf("got %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestShortenUrl(t *testing.T) {
	env := setup(t)

	rec := env.do(http.MethodPost, "/shorten-url", url.Values{"long_url": {"https://example.com/new"}})

	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	shortUrl, _ := body["data"].(map[string]any)["short_url"].(string)
	if body["success"] != true || len(shortUrl) != 7 {
		t.Fatalf("body = %v", body)
	}

	// The url must be saved in the shard GetShard picks, or the redirect never finds it.
	redirect := env.do(http.MethodGet, "/"+shortUrl, nil)
	if redirect.Header().Get("Location") != "https://example.com/new" {
		t.Fatalf("redirect got %d to %q", redirect.Code, redirect.Header().Get("Location"))
	}
}

func TestShortenUrlRejectsInvalidUrls(t *testing.T) {
	env := setup(t)

	for _, longUrl := range []string{"", "not a url", "javascript:alert(1)", "ftp://example.com", "https://", "/relative"} {
		rec := env.do(http.MethodPost, "/shorten-url", url.Values{"long_url": {longUrl}})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("long_url %q: got %d, want 400", longUrl, rec.Code)
		}
		decode(t, rec)
	}
}

func TestCustomShortUrl(t *testing.T) {
	env := setup(t)
	form := url.Values{"long_url": {"https://example.com/custom"}, "custom_url": {"my-custom-link"}}

	rec := env.do(http.MethodPost, "/custom-short-url", form)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if body := decode(t, rec); body["data"].(map[string]any)["short_url"] != "my-custom-link" {
		t.Errorf("body = %v", body)
	}

	again := env.do(http.MethodPost, "/custom-short-url", form)
	if again.Code != http.StatusConflict {
		t.Errorf("duplicate custom url: got %d, want 409", again.Code)
	}

	for _, custom := range []string{"short", "has space in it", "with/slash1"} {
		form.Set("custom_url", custom)
		if rec := env.do(http.MethodPost, "/custom-short-url", form); rec.Code != http.StatusBadRequest {
			t.Errorf("custom_url %q: got %d, want 400", custom, rec.Code)
		}
	}
}
