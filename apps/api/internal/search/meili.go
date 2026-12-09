package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// meiliClient is a small client for the few Meilisearch endpoints search
// needs, instead of an SDK dependency.
type meiliClient struct {
	host   string
	apiKey string
	http   *http.Client
}

func newMeiliClient(host, apiKey string) *meiliClient {
	return &meiliClient{
		host:   strings.TrimSuffix(host, "/"),
		apiKey: apiKey,
		http:   &http.Client{Timeout: 30 * time.Second},
	}
}

type meiliError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *meiliError) Error() string {
	return fmt.Sprintf("meilisearch: %d %s: %s", e.Status, e.Code, e.Message)
}

func (c *meiliClient) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode meilisearch request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.host+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("meilisearch %s %s: %w", method, path, err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		merr := &meiliError{Status: response.StatusCode}
		_ = json.NewDecoder(response.Body).Decode(merr)
		return merr
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(out)
}

type enqueuedTask struct {
	TaskUID int64 `json:"taskUid"`
}

type task struct {
	Status string      `json:"status"`
	Error  *meiliError `json:"error"`
}

// enqueue runs a request that answers with an enqueued task and waits (up
// to 60 seconds) for that task to finish.
func (c *meiliClient) enqueue(ctx context.Context, method, path string, body any) error {
	var enq enqueuedTask
	if err := c.do(ctx, method, path, body, &enq); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		var result task
		if err := c.do(
			ctx,
			http.MethodGet,
			fmt.Sprintf("/tasks/%d", enq.TaskUID),
			nil,
			&result,
		); err != nil {
			return err
		}
		switch result.Status {
		case "succeeded":
			return nil
		case "failed", "canceled":
			if result.Error != nil {
				return result.Error
			}
			return fmt.Errorf("meilisearch task %d %s", enq.TaskUID, result.Status)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("meilisearch task %d: %w", enq.TaskUID, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// ensureIndex creates the index if it doesn't exist yet.
func (c *meiliClient) ensureIndex(ctx context.Context, index string) error {
	err := c.enqueue(ctx, http.MethodPost, "/indexes", map[string]string{
		"uid":        index,
		"primaryKey": "id",
	})
	if merr, ok := err.(*meiliError); ok && merr.Code == "index_already_exists" {
		return nil
	}
	return err
}

// deleteIndex deletes the index, if it exists.
func (c *meiliClient) deleteIndex(ctx context.Context, index string) error {
	err := c.enqueue(ctx, http.MethodDelete, "/indexes/"+url.PathEscape(index), nil)
	if merr, ok := err.(*meiliError); ok && merr.Code == "index_not_found" {
		return nil
	}
	return err
}

// swapIndexes swaps two indexes' documents and settings in one step, so a
// search sees either all of the old index or all of the new one.
func (c *meiliClient) swapIndexes(ctx context.Context, first, second string) error {
	return c.enqueue(ctx, http.MethodPost, "/swap-indexes", []map[string][]string{
		{"indexes": {first, second}},
	})
}

func (c *meiliClient) updateSettings(
	ctx context.Context,
	index string,
	settings indexSettings,
) error {
	return c.enqueue(
		ctx,
		http.MethodPatch,
		"/indexes/"+url.PathEscape(index)+"/settings",
		settings,
	)
}

func (c *meiliClient) addDocuments(ctx context.Context, index string, docs any) error {
	return c.enqueue(
		ctx,
		http.MethodPost,
		"/indexes/"+url.PathEscape(index)+"/documents?primaryKey=id",
		docs,
	)
}

type federatedQuery struct {
	IndexUID             string            `json:"indexUid"`
	Q                    string            `json:"q"`
	AttributesToSearchOn []string          `json:"attributesToSearchOn"`
	FederationOptions    federationOptions `json:"federationOptions"`
}

type federationOptions struct {
	Weight float64 `json:"weight"`
}

type multiSearchRequest struct {
	Federation struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	} `json:"federation"`
	Queries []federatedQuery `json:"queries"`
}

type multiSearchResponse struct {
	Hits []map[string]any `json:"hits"`
}

// perIndexRequest is a multi-search without federation: each query answers
// on its own, with its own limit, offset and total.
type perIndexRequest struct {
	Queries []indexQuery `json:"queries"`
}

type indexQuery struct {
	IndexUID             string   `json:"indexUid"`
	Q                    string   `json:"q"`
	AttributesToSearchOn []string `json:"attributesToSearchOn,omitempty"`
	Limit                int      `json:"limit"`
	Offset               int      `json:"offset"`
}

type perIndexResponse struct {
	Results []struct {
		IndexUID           string           `json:"indexUid"`
		Hits               []map[string]any `json:"hits"`
		EstimatedTotalHits int              `json:"estimatedTotalHits"`
	} `json:"results"`
}

func (c *meiliClient) perIndexSearch(
	ctx context.Context,
	request perIndexRequest,
) (*perIndexResponse, error) {
	var response perIndexResponse
	if err := c.do(ctx, http.MethodPost, "/multi-search", request, &response); err != nil {
		return nil, err
	}
	return &response, nil
}

func (c *meiliClient) multiSearch(
	ctx context.Context,
	request multiSearchRequest,
) (*multiSearchResponse, error) {
	var response multiSearchResponse
	if err := c.do(ctx, http.MethodPost, "/multi-search", request, &response); err != nil {
		return nil, err
	}
	return &response, nil
}
