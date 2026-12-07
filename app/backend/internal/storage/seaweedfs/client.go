package seaweedfs

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"

	"cardwise/backend/internal/httpclient"
)

type Client struct {
	base string
	http *httpclient.Client
}

func New(client *httpclient.Client, base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: client}
}

func (c *Client) endpoint(key string) (string, error) {
	if key == "" || strings.HasPrefix(key, "/") || path.Clean(key) != key {
		return "", fmt.Errorf("invalid storage key")
	}
	parts := strings.Split(key, "/")
	for i := range parts {
		if parts[i] == ".." || parts[i] == "." {
			return "", fmt.Errorf("invalid storage key")
		}
		parts[i] = url.PathEscape(parts[i])
	}
	return c.base + "/" + strings.Join(parts, "/"), nil
}

func (c *Client) Copy(ctx context.Context, source, key string) error {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.Host != "assets.tcgdex.net" || u.User != nil {
		return fmt.Errorf("invalid upstream asset URL")
	}
	endpoint, err := c.endpoint(key)
	if err != nil {
		return err
	}
	data, err := c.http.Read(ctx, http.MethodGet, source, "", nil, 16<<20)
	if err != nil {
		return err
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return fmt.Errorf("invalid webp asset")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", path.Base(key))
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	_, err = c.http.Read(ctx, http.MethodPost, endpoint, writer.FormDataContentType(), &body, 1<<20)
	return err
}

func (c *Client) Get(ctx context.Context, key string) (*http.Response, error) {
	endpoint, err := c.endpoint(key)
	if err != nil {
		return nil, err
	}
	return c.http.Do(ctx, http.MethodGet, endpoint, "", nil)
}
