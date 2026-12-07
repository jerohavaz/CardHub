package httpclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rate":
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			_, _ = w.Write([]byte("hello"))
		}
	}))
	defer server.Close()
	c := New()
	ctx := context.Background()
	body, err := c.Read(ctx, "GET", server.URL+"/ok", "", nil, 5)
	if err != nil || string(body) != "hello" {
		t.Fatalf("body=%q err=%v", body, err)
	}
	if _, err := c.Read(ctx, "GET", server.URL+"/ok", "", nil, 4); err == nil {
		t.Fatal("oversized response accepted")
	}
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/rate", 429}, {"/redirect", 302},
	} {
		_, err := c.Read(ctx, "GET", server.URL+tc.path, "", nil, 100)
		var status *StatusError
		if !errors.As(err, &status) || status.Code != tc.code {
			t.Fatalf("expected HTTP %d, got %v", tc.code, err)
		}
	}
}
