package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cardwise/backend/internal/catalog/store"
	"cardwise/backend/internal/catalog/tcgdex"
	"cardwise/backend/internal/httpclient"
	"cardwise/backend/internal/storage/seaweedfs"

	"go.uber.org/zap"
)

type Service struct {
	Store  *store.Store
	Assets *seaweedfs.Client
	Logger *zap.Logger
	client *httpclient.Client
}

func New(
	s *store.Store,
	assets *seaweedfs.Client,
	logger *zap.Logger,
	client *httpclient.Client,
) *Service {
	return &Service{Store: s, Assets: assets, Logger: logger, client: client}
}

// Run schedules a full refresh without blocking HTTP requests.
func (s *Service) Run(ctx context.Context, locales []string, rate int, interval time.Duration) {
	if interval <= 0 {
		return
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := s.Sync(ctx, locales, rate, true); err != nil && ctx.Err() == nil {
				if !errors.Is(err, store.ErrSyncRunning) {
					s.Logger.Error("catalog synchronization failed", zap.Error(err))
				}
			}
			timer.Reset(interval)
		}
	}
}

func (s *Service) Sync(ctx context.Context, locales []string, rate int, force bool) error {
	if rate < 1 || rate > 50 {
		return fmt.Errorf("invalid request rate %d", rate)
	}
	unlock, err := s.Store.Lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	ticker := time.NewTicker(time.Second / time.Duration(rate))
	defer ticker.Stop()
	client := tcgdex.New(s.client, "https://api.tcgdex.net/v2", ticker.C)
	for _, locale := range locales {
		complete, err := s.Store.BootstrapComplete(ctx, locale)
		if err != nil {
			return err
		}
		if !complete || force {
			if !complete {
				if err := s.Store.StartBootstrap(ctx, locale); err != nil {
					return err
				}
			}
			if err := s.importLocale(ctx, client, locale); err != nil {
				return fmt.Errorf("import locale %s: %w", locale, err)
			}
			if err := s.Store.CompleteBootstrap(ctx, locale); err != nil {
				return err
			}
		}
		if err := s.syncAssets(ctx, locale, ticker.C); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) importLocale(ctx context.Context, client *tcgdex.Client, locale string) error {
	var series []tcgdex.Brief
	if _, err := client.Get(ctx, locale, "series", "", &series); err != nil {
		return err
	}
	if len(series) == 0 {
		return fmt.Errorf("empty series list")
	}
	for _, b := range series {
		var detail tcgdex.Brief
		payload, err := client.Get(ctx, locale, "series", b.ID, &detail)
		if err != nil {
			return err
		}
		if b.ID == "" || detail.ID != b.ID {
			return fmt.Errorf("unexpected series ID")
		}
		if err := s.Store.Series(ctx, locale, payload); err != nil {
			return fmt.Errorf("series %s: %w", b.ID, err)
		}
	}
	var sets []tcgdex.Brief
	if _, err := client.Get(ctx, locale, "sets", "", &sets); err != nil {
		return err
	}
	if len(sets) == 0 {
		return fmt.Errorf("empty sets list")
	}
	for _, b := range sets {
		var detail tcgdex.Set
		payload, err := client.Get(ctx, locale, "sets", b.ID, &detail)
		if err != nil {
			return err
		}
		if b.ID == "" || detail.ID != b.ID || detail.Cards == nil {
			return fmt.Errorf("invalid set detail for %s", b.ID)
		}
		if err := s.Store.Set(ctx, locale, payload); err != nil {
			return fmt.Errorf("set %s: %w", b.ID, err)
		}
		for _, card := range detail.Cards {
			var full tcgdex.Brief
			payload, err := client.Get(ctx, locale, "cards", card.ID, &full)
			if err != nil {
				return err
			}
			if card.ID == "" || full.ID != card.ID {
				return fmt.Errorf("unexpected card ID")
			}
			if err := s.Store.Card(ctx, locale, payload); err != nil {
				return fmt.Errorf("card %s: %w", card.ID, err)
			}
		}
		s.Logger.Info(
			"catalog set imported",
			zap.String("locale", locale),
			zap.String("set", b.ID),
			zap.Int("cards", len(detail.Cards)),
		)
	}
	return nil
}

func (s *Service) syncAssets(ctx context.Context, locale string, pace <-chan time.Time) error {
	if s.Assets == nil {
		return nil
	}
	pending, err := s.Store.PendingAssets(ctx, locale)
	if err != nil {
		return err
	}
	for _, asset := range pending {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-pace:
		}
		parts := strings.SplitN(asset.Kind, "/", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid asset kind %q", asset.Kind)
		}
		key := "catalog/" + parts[0] + "/" + locale + "/" + asset.ID.String() + "/" + parts[1] + ".webp"
		if err := s.Assets.Copy(ctx, asset.Source+asset.Suffix, key); err != nil {
			s.Logger.Warn(
				"catalog asset unavailable",
				zap.String("id", asset.ID.String()),
				zap.Error(err),
			)
			continue
		}
		if err := s.Store.SaveAsset(ctx, asset, key); err != nil {
			return err
		}
	}
	return s.Store.CompleteImages(ctx, locale)
}
