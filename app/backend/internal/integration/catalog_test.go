package integration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"cardwise/backend/internal/catalog/store"
	db "cardwise/backend/internal/database/generated"
)

func TestCatalogPersistence(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	s := store.New(pool)
	if err := s.Series(
		ctx,
		"de",
		json.RawMessage(`{"id":"swsh","name":"Sword & Shield"}`),
	); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(
		ctx,
		"de",
		json.RawMessage(
			`{"id":"swsh3","name":"Darkness Ablaze","serie":{"id":"swsh"},"cardCount":{"total":201},"releaseDate":"2020-08-14","boosters":null}`,
		),
	); err != nil {
		t.Fatal(err)
	}
	first := json.RawMessage(
		`{"id":"swsh3-136","localId":"136","name":"Furret","category":"Pokemon","set":{"id":"swsh3"},"variants":{"normal":true},"image":"https://assets.tcgdex.net/de/swsh/swsh3/136","pricing":{"cardmarket":{"updated":"2026-01-01T00:00:00Z","unit":"EUR","avg":1.25}}}`,
	)
	second := json.RawMessage(
		`{"id":"swsh3-136","localId":"136","name":"Furret","category":"Pokemon","set":{"id":"swsh3"},"variants":{"normal":true},"image":"https://assets.tcgdex.net/de/swsh/swsh3/136","pricing":{"cardmarket":{"updated":"2026-01-02T00:00:00Z","unit":"EUR","avg":1.75}}}`,
	)
	for _, p := range []json.RawMessage{first, first, second} {
		if err := s.Card(ctx, "de", p); err != nil {
			t.Fatal(err)
		}
	}
	cards, err := s.Search(ctx, "de", "FUR", 10, 0)
	if err != nil || len(cards) != 1 {
		t.Fatalf("cards=%v err=%v", cards, err)
	}
	id := uuid.MustParse(cards[0].ID)
	q := db.New(pool)
	prices, err := q.GetCatalogCardPriceHistory(ctx, db.GetCatalogCardPriceHistoryParams{
		CardID: id, Provider: "cardmarket", PageLimit: 10,
	})
	if err != nil || len(prices) != 2 {
		t.Fatalf("prices=%v err=%v", prices, err)
	}
	got, err := s.Get(ctx, id.String())
	if err != nil || got.Data["name"] != "Furret" {
		t.Fatalf("card=%v err=%v", got, err)
	}
	assets, err := s.PendingAssets(ctx, "de")
	if err != nil || len(assets) != 2 {
		t.Fatalf("assets=%v err=%v", assets, err)
	}
	for _, asset := range assets {
		if err := s.SaveAsset(ctx, asset, "catalog/"+asset.Kind+".webp"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CompleteImages(ctx, "de"); err != nil {
		t.Fatal(err)
	}
	assets, err = s.PendingAssets(ctx, "de")
	if err != nil || len(assets) != 0 {
		t.Fatalf("assets=%v err=%v", assets, err)
	}
	if err := s.StartBootstrap(ctx, "de"); err != nil {
		t.Fatal(err)
	}
	if done, err := s.BootstrapComplete(ctx, "de"); err != nil || done {
		t.Fatalf("done=%v err=%v", done, err)
	}
	if err := s.CompleteBootstrap(ctx, "de"); err != nil {
		t.Fatal(err)
	}
	if done, err := s.BootstrapComplete(ctx, "de"); err != nil || !done {
		t.Fatalf("done=%v err=%v", done, err)
	}
}

func TestCatalogHTTP(t *testing.T) {
	f := setup(t)
	s := store.New(f.pool)
	if err := s.Series(f.ctx, "de", json.RawMessage(`{"id":"base","name":"Base"}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(
		f.ctx,
		"de",
		json.RawMessage(`{"id":"base1","name":"Base Set","serie":{"id":"base"}}`),
	); err != nil {
		t.Fatal(err)
	}
	if err := s.Card(
		f.ctx,
		"de",
		json.RawMessage(
			`{"id":"base1-58","localId":"58","name":"Pikachu","category":"Pokemon","set":{"id":"base1"},"variants":{"normal":true}}`,
		),
	); err != nil {
		t.Fatal(err)
	}
	f.http("GET", "/v1/catalog/cards?q=pikachu", nil, "", 401)
	_, auth := f.signIn(testEmail)
	cards := decode[[]store.Card](
		t,
		f.http("GET", "/v1/catalog/cards?q=pikachu", nil, auth.AccessToken, 200),
	)
	if len(cards) != 1 || cards[0].Data["name"] != "Pikachu" {
		t.Fatalf("unexpected search results: %v", cards)
	}
	path := "/v1/catalog/cards/" + cards[0].ID
	f.http("GET", path, nil, auth.AccessToken, 200)
	f.http("GET", path+"/prices", nil, auth.AccessToken, 200)
	f.http("GET", path+"/image/low", nil, auth.AccessToken, 404)
}
