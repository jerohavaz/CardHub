package config

import (
	"testing"
	"time"
)

func TestCatalogConfig(t *testing.T) {
	t.Setenv("CATALOG_LOCALES", "en,de,en")
	t.Setenv("CATALOG_SYNC_INTERVAL", "12h")
	t.Setenv("CATALOG_REQUESTS_PER_SECOND", "5")
	t.Setenv("SEAWEEDFS_FILER_URL", "http://seaweedfs:8888")
	cfg, err := LoadCatalog()
	if err != nil || len(cfg.Locales) != 2 || cfg.Interval != 12*time.Hour ||
		cfg.RequestsPerSecond != 5 {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	t.Setenv("CATALOG_SYNC_INTERVAL", "0s")
	if cfg, err := LoadCatalog(); err != nil || cfg.Interval != 0 {
		t.Fatalf("disabled interval: cfg=%+v err=%v", cfg, err)
	}
	t.Setenv("CATALOG_REQUESTS_PER_SECOND", "0")
	if _, err := LoadCatalog(); err == nil {
		t.Fatal("expected invalid request rate")
	}
}
