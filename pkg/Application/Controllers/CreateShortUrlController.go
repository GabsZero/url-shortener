package controllers

import (
	"errors"
	"net/http"
	neturl "net/url"
	"regexp"
	"time"

	models "github.com/gabszero/url-shortener/pkg/Infrastructure/Models"
	services "github.com/gabszero/url-shortener/pkg/Services"
)

const (
	randomShortUrlLength = 7
	maxLongUrlLength     = 2048
)

var customShortUrlPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

type CreateShortUrlController struct {
	urlService services.UrlService
}

func validateLongUrl(longUrl string) error {
	parsed, err := neturl.ParseRequestURI(longUrl)
	if err != nil || len(longUrl) > maxLongUrlLength ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("long_url must be a valid http or https url")
	}
	return nil
}

func (controller *CreateShortUrlController) newUrl(long_url string, short_url string, isCustom bool) (models.Url, error) {
	if err := validateLongUrl(long_url); err != nil {
		return models.Url{}, err
	}

	if isCustom && !customShortUrlPattern.MatchString(short_url) {
		return models.Url{}, errors.New("custom url needs 8 to 64 characters: letters, numbers, - or _")
	}

	url := models.Url{
		Long_url:    long_url,
		Short_url:   short_url,
		Expire_date: time.Now().AddDate(100, 0, 0), //default value
	}

	return url, nil
}

func (controller *CreateShortUrlController) CustomShortUrl(w http.ResponseWriter, req *http.Request) {
	req.ParseForm()
	long_url := req.PostFormValue("long_url")
	custom_url := req.PostFormValue("custom_url")

	url, newUrlError := controller.newUrl(long_url, custom_url, true)
	if newUrlError != nil {
		writeJSON(w, http.StatusBadRequest, false, newUrlError.Error(), map[string]any{
			"long_url":   long_url,
			"custom_url": custom_url,
			"length":     len(custom_url),
		})
		return
	}

	if err := controller.urlService.CreateCustomShortUrl(&url); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, services.ErrShortUrlInUse) {
			status = http.StatusConflict
		}
		writeJSON(w, status, false, err.Error(), map[string]string{
			"custom_url": custom_url,
		})
		return
	}

	writeJSON(w, http.StatusCreated, true, "Success!", map[string]string{
		"short_url": url.Short_url,
	})
}

func (controller *CreateShortUrlController) Execute(w http.ResponseWriter, req *http.Request) {
	req.ParseForm()
	long_url := req.PostFormValue("long_url")

	url, newUrlError := controller.newUrl(long_url, "", false)
	if newUrlError != nil {
		writeJSON(w, http.StatusBadRequest, false, newUrlError.Error(), map[string]any{
			"long_url": long_url,
		})
		return
	}

	if err := controller.urlService.CreateRandomShortUrl(&url, randomShortUrlLength); err != nil {
		writeJSON(w, http.StatusInternalServerError, false, "Something went wrong while saving the url", nil)
		return
	}

	writeJSON(w, http.StatusCreated, true, "Success!", map[string]string{
		"short_url": url.Short_url,
	})
}
