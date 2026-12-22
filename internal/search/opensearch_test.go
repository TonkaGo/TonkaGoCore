package search_test

// Unit tests for the OpenSearch client: request building (multi_match,
// filters, pagination) and response parsing against a fake HTTP
// server — no real OpenSearch needed.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/search"
)

// fakeOpenSearch wraps the handler: index creation (PUT /<index>) is
// answered generically so the test handlers only see search/docs.
func fakeOpenSearch(t *testing.T, handler http.HandlerFunc) *search.OpenSearch {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && !strings.Contains(r.URL.Path, "/_doc/") {
			_, _ = w.Write([]byte(`{"acknowledged":true}`))
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	return search.NewOpenSearch(server.URL)
}

func TestSearchBuildsMultiMatchAndFilters(t *testing.T) {
	var captured map[string]any
	client := fakeOpenSearch(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tonkago-elements/_search" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		_, _ = w.Write([]byte(`{"hits":{"total":{"value":1},"hits":[{"_score":2.5,"_source":{"kind":"document","element_id":7,"path":"/start","title":"Startseite","published":true}}]}}`))
	})

	result, err := client.Search(context.Background(), search.Query{
		Term:          "start",
		Kinds:         []string{"document", "asset"},
		PublishedOnly: true,
		Limit:         10,
		Offset:        10,
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	// Request structure: multi_match + kind/published filters + paging.
	query := captured["query"].(map[string]any)["bool"].(map[string]any)
	must := query["must"].([]any)[0].(map[string]any)["multi_match"].(map[string]any)
	if must["query"] != "start" {
		t.Fatalf("multi_match query = %v", must["query"])
	}
	filters := query["filter"].([]any)
	if len(filters) != 2 {
		t.Fatalf("filters = %v", filters)
	}
	if captured["from"].(float64) != 10 || captured["size"].(float64) != 10 {
		t.Fatalf("paging = from %v, size %v", captured["from"], captured["size"])
	}

	// Response parsing.
	if result.Total != 1 || len(result.Hits) != 1 {
		t.Fatalf("result = %+v", result)
	}
	hit := result.Hits[0]
	if hit.Kind != "document" || hit.ID != 7 || hit.Path != "/start" || hit.Title != "Startseite" || hit.Score != 2.5 {
		t.Fatalf("hit = %+v", hit)
	}
}

func TestSearchEmptyTermMeansMatchAll(t *testing.T) {
	var captured map[string]any
	client := fakeOpenSearch(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &captured)
		_, _ = w.Write([]byte(`{"hits":{"total":{"value":0},"hits":[]}}`))
	})
	if _, err := client.Search(context.Background(), search.Query{Term: ""}); err != nil {
		t.Fatalf("search: %v", err)
	}
	query := captured["query"].(map[string]any)["bool"].(map[string]any)
	must := query["must"].([]any)[0].(map[string]any)
	if _, ok := must["match_all"]; !ok {
		t.Fatalf("empty term must use match_all, got %v", must)
	}
}

func TestIndexStoresDocumentAndRemoveIsIdempotent(t *testing.T) {
	indexed := map[string]map[string]any{}
	client := fakeOpenSearch(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			var document map[string]any
			_ = json.Unmarshal(body, &document)
			indexed[r.URL.Path] = document
			_, _ = w.Write([]byte(`{"result":"created"}`))
		case http.MethodDelete:
			delete(indexed, r.URL.Path)
			_, _ = w.Write([]byte(`{"result":"deleted"}`))
		default:
			_, _ = w.Write([]byte(`{"acknowledged":true}`))
		}
	})
	ctx := context.Background()
	if err := client.Index(ctx, search.Element{
		Kind: "asset", ID: 3, Path: "/logo.png", Title: "logo.png",
		Published: true, UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatalf("index: %v", err)
	}
	if len(indexed) != 1 {
		t.Fatalf("indexed = %v", indexed)
	}
	document := indexed["/tonkago-elements/_doc/asset-3"]
	if document == nil || document["kind"] != "asset" || document["title"] != "logo.png" {
		t.Fatalf("stored document = %v", document)
	}
	// Remove twice: the second (missing document) is still fine.
	if err := client.Remove(ctx, "asset", 3); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := client.Remove(ctx, "asset", 3); err != nil {
		t.Fatalf("remove again: %v", err)
	}
}
