package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type CatalogConfig struct {
	Locales           []string
	Interval          time.Duration
	RequestsPerSecond int
	FilerURL          string
}

func LoadCatalog() (CatalogConfig, error) {
	interval, err := time.ParseDuration(Env("CATALOG_SYNC_INTERVAL", "24h"))
	if err != nil || interval < 0 {
		return CatalogConfig{}, fmt.Errorf("invalid CATALOG_SYNC_INTERVAL")
	}
	rate, err := strconv.Atoi(Env("CATALOG_REQUESTS_PER_SECOND", "5"))
	if err != nil || rate < 1 || rate > 50 {
		return CatalogConfig{}, fmt.Errorf("CATALOG_REQUESTS_PER_SECOND must be 1-50")
	}
	var locales []string
	seen := map[string]bool{}
	for _, locale := range strings.Split(Env("CATALOG_LOCALES", "de"), ",") {
		locale = strings.TrimSpace(locale)
		if locale == "" || len(locale) > 20 ||
			strings.Trim(locale, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" ||
			locale == "-" {
			return CatalogConfig{}, fmt.Errorf("invalid catalog locale")
		}
		if !seen[locale] {
			locales = append(locales, locale)
			seen[locale] = true
		}
	}
	filer := Env("SEAWEEDFS_FILER_URL", "http://seaweedfs:8888")
	u, err := url.Parse(filer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" ||
		u.Fragment != "" {
		return CatalogConfig{}, fmt.Errorf("invalid SEAWEEDFS_FILER_URL")
	}
	return CatalogConfig{
		Locales:           locales,
		Interval:          interval,
		RequestsPerSecond: rate,
		FilerURL:          filer,
	}, nil
}
