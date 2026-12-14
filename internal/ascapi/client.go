package ascapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the App Store Connect API endpoint.
const DefaultBaseURL = "https://api.appstoreconnect.apple.com"

// Client sends authenticated requests to the App Store Connect API.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Tokens  *TokenSource
}

// New returns a Client that signs its tokens with tokens.
func New(tokens *TokenSource) *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Tokens:  tokens,
	}
}

// Status is the result of CheckAuth.
type Status struct {
	KeyID       string
	AppsVisible int
}

// CheckAuth makes the cheapest call a Developer key can make (one app, only
// its name) to prove the key works, and reports how many apps it can see.
func (c *Client) CheckAuth(ctx context.Context) (Status, error) {
	var resp struct {
		Meta struct {
			Paging struct {
				Total int `json:"total"`
			} `json:"paging"`
		} `json:"meta"`
	}
	query := url.Values{"limit": {"1"}, "fields[apps]": {"name"}}
	if err := c.Get(ctx, "/v1/apps", query, &resp); err != nil {
		return Status{}, err
	}
	return Status{KeyID: c.Tokens.KeyID(), AppsVisible: resp.Meta.Paging.Total}, nil
}

// APIError is a non-2xx response from the API.
type APIError struct {
	Status int
	Detail string
}

func (e *APIError) Error() string {
	if e.Detail == "" {
		return fmt.Sprintf("App Store Connect API: %d %s", e.Status, http.StatusText(e.Status))
	}
	return fmt.Sprintf("App Store Connect API: %d %s: %s", e.Status, http.StatusText(e.Status), e.Detail)
}

// Get sends GET path?query and decodes the JSON response into out. On 401 it
// reloads the credentials, signs a fresh token and tries once more, in case
// the cached token or key ID was rejected (a clock jump, a rotated key).
func (c *Client) Get(ctx context.Context, path string, query url.Values, out any) error {
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return c.getURL(ctx, u, out)
}

// getNext follows a links.next URL from an earlier response. It only goes
// to BaseURL, so the token is never sent to another host.
func (c *Client) getNext(ctx context.Context, next string, out any) error {
	if !strings.HasPrefix(next, c.BaseURL+"/") {
		return fmt.Errorf("refusing to follow a next link outside %s: %q", c.BaseURL, next)
	}
	return c.getURL(ctx, next, out)
}

func (c *Client) getURL(ctx context.Context, u string, out any) error {
	err := c.get(ctx, u, out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
		c.Tokens.Invalidate()
		err = c.get(ctx, u, out)
	}
	return err
}

func (c *Client) get(ctx context.Context, u string, out any) error {
	token, err := c.Tokens.Token(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Status: resp.StatusCode, Detail: errorDetail(resp.Body)}
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// errorDetail pulls the first human-readable message out of Apple's error body.
func errorDetail(body io.Reader) string {
	var e struct {
		Errors []struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&e); err != nil || len(e.Errors) == 0 {
		return ""
	}
	if e.Errors[0].Detail != "" {
		return e.Errors[0].Detail
	}
	return e.Errors[0].Title
}
