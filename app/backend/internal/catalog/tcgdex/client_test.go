package tcgdex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"cardwise/backend/internal/httpclient"
)

func TestGetFullCard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/de/cards/swsh3-136" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"swsh3-136","name":"Furret","additionalField":true}`))
	}))
	defer server.Close()
	client := New(httpclient.New(), server.URL, nil)
	var card Brief
	raw, err := client.Get(context.Background(), "de", "cards", "swsh3-136", &card)
	if err != nil || card.ID != "swsh3-136" || len(raw) == 0 {
		t.Fatalf("card=%+v raw=%s err=%v", card, raw, err)
	}
}

func TestNotFound(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	var card Brief
	if _, err := New(
		httpclient.New(),
		server.URL,
		nil,
	).Get(context.Background(), "de", "cards", "missing", &card); err == nil {
		t.Fatal("expected error")
	}
}
