package controllers

import (
	"errors"
	"log"
	"net/http"
	"time"

	models "github.com/gabszero/url-shortener/pkg/Infrastructure/Models"
	repositories "github.com/gabszero/url-shortener/pkg/Infrastructure/Repositories"
	services "github.com/gabszero/url-shortener/pkg/Services"
	"github.com/gorilla/mux"
	"github.com/redis/go-redis/v9"
)

// maxCacheTTL caps how long a url stays in Redis, so rarely used links leave the cache.
const maxCacheTTL = 24 * time.Hour

type RedirectShortUrlToLongUrlController struct {
	urlService services.UrlService
}

// cacheTTL keeps an entry no longer than the url itself is valid.
func cacheTTL(expireDate time.Time) time.Duration {
	return min(time.Until(expireDate), maxCacheTTL)
}

func (controller *RedirectShortUrlToLongUrlController) Execute(w http.ResponseWriter, req *http.Request) {
	shortUrl := mux.Vars(req)["short_url"]
	ctx := req.Context()

	mainRepo := repositories.Repository{}
	cache := mainRepo.GetRedisInstance()

	long_url, cacheErr := cache.Get(ctx, shortUrl).Result()
	if cacheErr == nil && long_url != "" {
		log.Println("Found url in cache")
		http.Redirect(w, req, long_url, http.StatusSeeOther)
		return
	}
	if cacheErr != nil && !errors.Is(cacheErr, redis.Nil) {
		// Redis is down or slow: the database is still the source of truth.
		log.Printf("cache lookup failed, falling back to the database: %v", cacheErr)
	}

	db := mainRepo.GetDbInstance(controller.urlService.GetShard(shortUrl[:1]))

	url := models.Url{}
	result := db.Where("short_url = ? AND expire_date > ?", shortUrl, time.Now()).Limit(1).Find(&url)
	if result.Error != nil {
		log.Println(result.Error)
		writeJSON(w, http.StatusInternalServerError, false, "Something went wrong", nil)
		return
	}

	if result.RowsAffected == 0 {
		writeJSON(w, http.StatusNotFound, false, "Url not found", nil)
		return
	}

	if ttl := cacheTTL(url.Expire_date); ttl > 0 {
		if err := cache.Set(ctx, url.Short_url, url.Long_url, ttl).Err(); err != nil {
			log.Printf("could not cache url: %v", err)
		}
	}

	if !url.Is_used {
		if err := db.Model(&url).Update("is_used", true).Error; err != nil {
			log.Printf("could not mark url as used: %v", err)
		}
	}

	http.Redirect(w, req, url.Long_url, http.StatusSeeOther)
}
