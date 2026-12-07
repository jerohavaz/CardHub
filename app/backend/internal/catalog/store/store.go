package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"cardwise/backend/internal/database"
	db "cardwise/backend/internal/database/generated"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrSyncRunning = errors.New("catalog synchronization already running")

type Store struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, q: db.New(pool)}
}

func (s *Store) Series(ctx context.Context, locale string, payload json.RawMessage) error {
	return s.q.UpsertCatalogSeries(
		ctx,
		db.UpsertCatalogSeriesParams{Locale: locale, Payload: payload},
	)
}

func (s *Store) Set(ctx context.Context, locale string, payload json.RawMessage) error {
	return s.q.UpsertCatalogSet(ctx, db.UpsertCatalogSetParams{Locale: locale, Payload: payload})
}

func (s *Store) Card(ctx context.Context, locale string, payload json.RawMessage) error {
	return database.WithinTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		id, err := q.UpsertCatalogCard(
			ctx,
			db.UpsertCatalogCardParams{Locale: locale, Payload: payload},
		)
		if err != nil {
			return err
		}
		return q.InsertCatalogPriceSnapshots(
			ctx,
			db.InsertCatalogPriceSnapshotsParams{CardID: id, Payload: payload},
		)
	})
}

type Card struct {
	ID        string         `json:"id"`
	Locale    string         `json:"locale"`
	Data      map[string]any `json:"data"`
	Prices    map[string]any `json:"pricing"`
	ImageLow  *string        `json:"imageLow"`
	ImageHigh *string        `json:"imageHigh"`
}

func (s *Store) Get(ctx context.Context, id string) (Card, error) {
	var card Card
	uid, err := uuid.Parse(id)
	if err != nil {
		return card, err
	}
	raw, err := s.q.GetCatalogCard(ctx, uid)
	if err != nil {
		return card, err
	}
	err = json.Unmarshal(raw, &card)
	return card, err
}

func (s *Store) Search(
	ctx context.Context,
	locale, search string,
	limit, offset int,
) ([]Card, error) {
	rows, err := s.q.SearchCatalogCards(ctx, db.SearchCatalogCardsParams{
		Locale: locale, Search: search, PageLimit: int32(limit), PageOffset: int32(offset),
	})
	if err != nil {
		return nil, err
	}
	cards := make([]Card, 0, len(rows))
	for _, raw := range rows {
		var card Card
		if err := json.Unmarshal(raw, &card); err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, nil
}

// PriceHistory returns the provider-specific snapshots, newest first.
func (s *Store) PriceHistory(
	ctx context.Context,
	id string,
	provider string,
	limit, offset int,
) ([]map[string]any, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.GetCatalogCardPriceHistory(ctx, db.GetCatalogCardPriceHistoryParams{
		CardID: uid, Provider: provider, PageLimit: int32(limit), PageOffset: int32(offset),
	})
	if err != nil {
		return nil, err
	}
	snapshots := make([]map[string]any, 0, len(rows))
	for _, raw := range rows {
		var snapshot map[string]any
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, nil
}

func (s *Store) BootstrapComplete(ctx context.Context, locale string) (bool, error) {
	return s.q.CatalogBootstrapComplete(ctx, locale)
}

func (s *Store) StartBootstrap(ctx context.Context, locale string) error {
	return s.q.StartCatalogBootstrap(ctx, locale)
}

func (s *Store) CompleteBootstrap(ctx context.Context, locale string) error {
	return s.q.CompleteCatalogBootstrap(ctx, locale)
}

type Asset struct {
	ID     uuid.UUID `json:"id"`
	Source string    `json:"source"`
	Kind   string    `json:"kind"`
	Suffix string    `json:"suffix"`
}

func (s *Store) PendingAssets(ctx context.Context, locale string) ([]Asset, error) {
	rows, err := s.q.ListPendingCatalogAssets(ctx, locale)
	if err != nil {
		return nil, err
	}
	assets := make([]Asset, 0, len(rows))
	for _, raw := range rows {
		var a Asset
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		assets = append(assets, a)
	}
	return assets, nil
}

func (s *Store) SaveAsset(ctx context.Context, a Asset, key string) error {
	switch a.Kind {
	case "series/logo":
		return s.q.SetCatalogSeriesLogo(
			ctx,
			db.SetCatalogSeriesLogoParams{ID: a.ID, ObjectKey: key, SourceUrl: a.Source},
		)
	case "sets/logo":
		return s.q.SetCatalogSetLogo(
			ctx,
			db.SetCatalogSetLogoParams{ID: a.ID, ObjectKey: key, SourceUrl: a.Source},
		)
	case "sets/symbol":
		return s.q.SetCatalogSetSymbol(
			ctx,
			db.SetCatalogSetSymbolParams{ID: a.ID, ObjectKey: key, SourceUrl: a.Source},
		)
	case "cards/low":
		return s.q.SetCatalogCardLow(
			ctx,
			db.SetCatalogCardLowParams{ID: a.ID, ObjectKey: key, SourceUrl: a.Source},
		)
	case "cards/high":
		return s.q.SetCatalogCardHigh(
			ctx,
			db.SetCatalogCardHighParams{ID: a.ID, ObjectKey: key, SourceUrl: a.Source},
		)
	default:
		return fmt.Errorf("unknown catalog asset kind %q", a.Kind)
	}
}

func (s *Store) CompleteImages(ctx context.Context, locale string) error {
	return s.q.CompleteCatalogCardImages(ctx, locale)
}

// Session locks must use the same dedicated connection until unlocked.
func (s *Store) Lock(ctx context.Context) (func(), error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	q := db.New(conn)
	locked, err := q.TryCatalogLock(ctx)
	if err != nil {
		// The server may have acquired the lock despite a canceled query.
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Hijack().Close(cleanup)
		return nil, err
	}
	if !locked {
		conn.Release()
		return nil, ErrSyncRunning
	}
	return func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ok, err := q.ReleaseCatalogLock(cleanup)
		if err != nil || !ok {
			_ = conn.Hijack().Close(cleanup)
			return
		}
		conn.Release()
	}, nil
}
