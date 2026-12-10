package links

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// client is a small HTTP client for Shlink's REST API v3
// (https://shlink.io). It authenticates with an "X-Api-Key" header.
type client struct {
	http    *http.Client
	baseURL string // e.g. "https://link.dsek.se/rest/v3"
	apiKey  string
}

func newClient(endpoint, apiKey string) *client {
	return &client{
		http:    http.DefaultClient,
		baseURL: strings.TrimRight(endpoint, "/") + "/rest/v3",
		apiKey:  apiKey,
	}
}

// problemDetails is Shlink's RFC 7807 error body: {type, title, detail,
// status}.
type problemDetails struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Status int    `json:"status"`
}

func (c *client) do(
	ctx context.Context,
	method, path string,
	query url.Values,
	body any,
) (json.RawMessage, error) {
	reqURL := c.baseURL + path
	if len(query) > 0 {
		reqURL += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("links: marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	request, err := http.NewRequestWithContext(ctx, method, reqURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("links: build request: %w", err)
	}
	request.Header.Set("X-Api-Key", c.apiKey)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")

	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("links: request %s %s: %w", method, path, err)
	}
	defer response.Body.Close()

	respBody, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("links: read response: %w", err)
	}

	if response.StatusCode >= 400 {
		var problem problemDetails
		_ = json.Unmarshal(respBody, &problem)
		reason := problem.Detail
		if reason == "" {
			reason = problem.Title
		}
		if reason == "" {
			reason = fmt.Sprintf("status %d", response.StatusCode)
		}
		// Keep what kind of failure it was: a missing link is a 404, Shlink
		// failing is a server error, the rest is the caller's input.
		switch {
		case response.StatusCode == http.StatusNotFound:
			return nil, fmt.Errorf("%w: shlink: %s", ErrNotFound, reason)
		case response.StatusCode >= 500:
			return nil, fmt.Errorf("links: shlink %s %s: %s", method, path, reason)
		default:
			return nil, invalidf("shlink error: %s", reason)
		}
	}

	if len(respBody) == 0 {
		return nil, nil
	}
	return json.RawMessage(respBody), nil
}

func (c *client) get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, path, query, nil)
}

func (c *client) post(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPost, path, nil, body)
}

func (c *client) patch(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPatch, path, nil, body)
}

func (c *client) delete(ctx context.Context, path string, query url.Values) error {
	_, err := c.do(ctx, http.MethodDelete, path, query, nil)
	return err
}
