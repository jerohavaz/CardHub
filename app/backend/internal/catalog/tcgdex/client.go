package tcgdex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cardwise/backend/internal/httpclient"
)

type Brief struct {
	ID string `json:"id"`
}

type Set struct {
	ID    string  `json:"id"`
	Serie Brief   `json:"serie"`
	Cards []Brief `json:"cards"`
}

type Client struct {
	http *httpclient.Client
	base string
	pace <-chan time.Time
}

func New(client *httpclient.Client, base string, pace <-chan time.Time) *Client {
	return &Client{http: client, base: strings.TrimRight(base, "/"), pace: pace}
}

func (c *Client) Get(
	ctx context.Context,
	locale, resource, id string,
	out any,
) (json.RawMessage, error) {
	endpoint := c.base + "/" + url.PathEscape(locale) + "/" + resource
	if id != "" {
		endpoint += "/" + url.PathEscape(id)
	}
	var last error
	for attempt := 0; attempt < 4; attempt++ {
		if c.pace != nil {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-c.pace:
			}
		}
		body, err := c.http.Read(ctx, http.MethodGet, endpoint, "", nil, 32<<20)
		if err == nil {
			if err := json.Unmarshal(body, out); err != nil {
				return nil, fmt.Errorf("decode %s: %w", endpoint, err)
			}
			return body, nil
		}
		last = err
		var status *httpclient.StatusError
		wait := time.Duration(1<<attempt) * time.Second
		if errors.As(err, &status) {
			if status.Code != 429 && status.Code < 500 {
				break
			}
			if seconds, err := strconv.Atoi(status.RetryAfter); err == nil && seconds > 0 {
				if seconds > 300 {
					seconds = 300
				}
				wait = time.Duration(seconds) * time.Second
			}
		}
		if attempt == 3 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	return nil, fmt.Errorf("TCGdex %s: %w", endpoint, last)
}
