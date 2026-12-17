package services

import (
	"errors"
	"log"
	"math/rand"
	"strings"

	models "github.com/gabszero/url-shortener/pkg/Infrastructure/Models"
	repositories "github.com/gabszero/url-shortener/pkg/Infrastructure/Repositories"
)

const maxRandomAttempts = 10

var ErrShortUrlInUse = errors.New("custom url provided is already in use")

type UrlService struct {
}

// GetShard picks the database shard from the first character of the short url.
func (us *UrlService) GetShard(firstLetter string) int {

	const firstShardLetters = "abcdefghijklmnopqrstuvwxyzABCDE"
	if firstLetter != "" && strings.Contains(firstShardLetters, firstLetter) {
		return 1
	}

	return 2
}

func (us *UrlService) RandomString(size int) string {
	const alphaNumerical = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ123456789"

	b := make([]byte, size)
	for i := range b {
		b[i] = alphaNumerical[rand.Intn(len(alphaNumerical))]
	}
	return string(b)
}

func (us *UrlService) exists(shortUrl string) (bool, error) {
	mainRepo := repositories.Repository{}
	db := mainRepo.GetDbInstance(us.GetShard(shortUrl[:1]))

	var count int64
	err := db.Model(&models.Url{}).Where("short_url = ?", shortUrl).Count(&count).Error
	return count > 0, err
}

func (us *UrlService) CreateRandomShortUrl(url *models.Url, urlSize int) error {
	for attempt := 0; attempt < maxRandomAttempts; attempt++ {
		candidate := us.RandomString(urlSize)

		// The shard depends on the candidate, so it is picked again on every attempt.
		inUse, err := us.exists(candidate)
		if err != nil {
			log.Println(err)
			return errors.New("something went wrong while saving the url")
		}
		if inUse {
			continue
		}

		url.Short_url = candidate
		return us.save(url)
	}

	return errors.New("could not generate a unique short url")
}

func (us *UrlService) CreateCustomShortUrl(url *models.Url) error {
	inUse, err := us.exists(url.Short_url)
	if err != nil {
		log.Println(err)
		return errors.New("something went wrong while saving the url")
	}
	if inUse {
		return ErrShortUrlInUse
	}

	return us.save(url)
}

func (us *UrlService) save(url *models.Url) error {
	mainRepo := repositories.Repository{}
	db := mainRepo.GetDbInstance(us.GetShard(url.Short_url[:1]))

	if err := db.Create(url).Error; err != nil {
		log.Println(err)
		return errors.New("something went wrong while saving the url")
	}
	return nil
}
