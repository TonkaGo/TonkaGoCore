package search

// OpenSearch backend of the search package: a minimal REST client over
// net/http (no external dependency) against one element index
// ("tonkago-elements"), documents keyed by "<kind>:<id>".

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle/outbound"
)

// OpenSearch talks to an OpenSearch/Elasticsearch-compatible REST API.
type OpenSearch struct {
	baseURL string
	index   string
	client  *http.Client
}

// NewOpenSearch creates the client; the index mapping is created
// lazily on first use.
func NewOpenSearch(baseURL string) *OpenSearch {
	return &OpenSearch{
		baseURL: strings.TrimRight(baseURL, "/"),
		index:   "tonkago-elements",
		client:  &http.Client{CheckRedirect: outbound.SameOriginRedirect, Timeout: 10 * time.Second},
	}
}

// Ping reports whether the backend is reachable.
func (o *OpenSearch) Ping(ctx context.Context) error {
	_, _, err := o.do(ctx, http.MethodGet, "/", nil)
	return err
}

// EnsureIndex creates the element index with its mapping when missing.
func (o *OpenSearch) EnsureIndex(ctx context.Context) error {
	status, body, err := o.do(ctx, http.MethodPut, "/"+o.index, map[string]any{
		"mappings": map[string]any{
			"properties": map[string]any{
				"kind":       map[string]any{"type": "keyword"},
				"element_id": map[string]any{"type": "long"},
				"path":       map[string]any{"type": "text", "fields": map[string]any{"keyword": map[string]any{"type": "keyword"}}},
				"title":      map[string]any{"type": "text"},
				"language":   map[string]any{"type": "keyword"},
				"published":  map[string]any{"type": "boolean"},
				"content":    map[string]any{"type": "text"},
				"updated_at": map[string]any{"type": "date"},
			},
		},
	})
	if err != nil {
		return err
	}
	// 200 created / 400 already exists — both fine.
	if status >= 300 && !strings.Contains(string(body), "already_exists") && !strings.Contains(string(body), "resource_already_exists") {
		return fmt.Errorf("ensure index: status %d: %s", status, truncate(body))
	}
	return nil
}

// Index stores one element projection.
func (o *OpenSearch) Index(ctx context.Context, element Element) error {
	if err := o.EnsureIndex(ctx); err != nil {
		return err
	}
	document := map[string]any{
		"kind":       element.Kind,
		"element_id": element.ID,
		"path":       element.Path,
		"title":      element.Title,
		"language":   element.Language,
		"published":  element.Published,
		"content":    element.Content,
		"updated_at": element.UpdatedAt.UTC().Format(time.RFC3339),
	}
	status, body, err := o.do(ctx, http.MethodPut,
		"/"+o.index+"/_doc/"+docID(element.Kind, element.ID)+"?refresh=wait_for", document)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("index element %s: status %d: %s", docID(element.Kind, element.ID), status, truncate(body))
	}
	return nil
}

// Remove deletes one element from the index (404 is fine).
func (o *OpenSearch) Remove(ctx context.Context, kind string, id int64) error {
	status, body, err := o.do(ctx, http.MethodDelete, "/"+o.index+"/_doc/"+docID(kind, id), nil)
	if err != nil {
		return err
	}
	if status >= 300 && status != http.StatusNotFound {
		return fmt.Errorf("remove element %s: status %d: %s", docID(kind, id), status, truncate(body))
	}
	return nil
}

// Clear drops and recreates the index (a missing index is fine).
func (o *OpenSearch) Clear(ctx context.Context) error {
	status, body, err := o.do(ctx, http.MethodDelete, "/"+o.index, nil)
	if err != nil {
		return err
	}
	if status >= 300 && status != http.StatusNotFound {
		return fmt.Errorf("clear index: status %d: %s", status, truncate(body))
	}
	return o.EnsureIndex(ctx)
}

// Search queries the index.
func (o *OpenSearch) Search(ctx context.Context, query Query) (Result, error) {
	start := time.Now()
	if err := o.EnsureIndex(ctx); err != nil {
		return Result{}, err
	}
	limit, offset := perPage(query.Limit, query.Offset)
	body := map[string]any{
		"from": offset,
		"size": limit,
		"query": map[string]any{
			"bool": map[string]any{
				"must":   mustClauses(query),
				"filter": filterClauses(query),
			},
		},
	}
	status, raw, err := o.do(ctx, http.MethodPost, "/"+o.index+"/_search", body)
	if err != nil {
		return Result{}, err
	}
	if status >= 300 {
		return Result{}, fmt.Errorf("search: status %d: %s", status, truncate(raw))
	}
	result, err := parseResponse(raw)
	if err != nil {
		return Result{}, err
	}
	result.Limit = limit
	result.Offset = offset
	result.TookMillis = time.Since(start).Milliseconds()
	return result, nil
}

// searchResponse mirrors the relevant part of an OpenSearch response.
type searchResponse struct {
	Hits struct {
		Total struct {
			Value int `json:"value"`
		} `json:"total"`
		Hits []struct {
			Score  float64 `json:"_score"`
			Source struct {
				Kind      string `json:"kind"`
				ElementID int64  `json:"element_id"`
				Path      string `json:"path"`
				Title     string `json:"title"`
				Published bool   `json:"published"`
			} `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

// parseResponse converts an OpenSearch response into Result.
func parseResponse(raw []byte) (Result, error) {
	var response searchResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return Result{}, fmt.Errorf("decode search response: %w", err)
	}
	result := Result{Total: response.Hits.Total.Value, Hits: make([]Hit, 0, len(response.Hits.Hits))}
	for _, hit := range response.Hits.Hits {
		result.Hits = append(result.Hits, Hit{
			Kind:      hit.Source.Kind,
			ID:        hit.Source.ElementID,
			Path:      hit.Source.Path,
			Title:     hit.Source.Title,
			Published: hit.Source.Published,
			Score:     hit.Score,
		})
	}
	return result, nil
}

// mustClauses builds the full-text part: multi_match over
// title/key-as-title/path/content, or match_all without a term.
func mustClauses(query Query) []map[string]any {
	term := strings.TrimSpace(query.Term)
	if term == "" {
		return []map[string]any{{"match_all": map[string]any{}}}
	}
	return []map[string]any{{
		"multi_match": map[string]any{
			"query":     term,
			"fields":    []string{"title^3", "path^2", "path.keyword", "content"},
			"type":      "best_fields",
			"fuzziness": "AUTO",
		},
	}}
}

// filterClauses builds the kind/published filters.
func filterClauses(query Query) []map[string]any {
	filters := []map[string]any{}
	if len(query.Kinds) > 0 {
		filters = append(filters, map[string]any{
			"terms": map[string]any{"kind": query.Kinds},
		})
	}
	if query.PublishedOnly {
		filters = append(filters, map[string]any{
			"term": map[string]any{"published": true},
		})
	}
	return filters
}

// docID is the stable document id of an element.
func docID(kind string, id int64) string {
	return fmt.Sprintf("%s-%d", kind, id)
}

// do performs one API call; transport errors are reported (wrapped in
// ErrSearchUnavailable), HTTP status codes are returned for the caller
// to decide (e.g. EnsureIndex tolerates "already exists").
func (o *OpenSearch) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, o.baseURL+path, reader)
	if err != nil {
		return 0, nil, fmt.Errorf("opensearch request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := o.client.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrSearchUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return response.StatusCode, nil, fmt.Errorf("opensearch read: %w", err)
	}
	return response.StatusCode, raw, nil
}

// truncate limits the error body length.
func truncate(raw []byte) string {
	const max = 200
	if len(raw) > max {
		return string(raw[:max]) + "…"
	}
	return string(raw)
}
