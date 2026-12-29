package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
)

func TestDBAndMeilisearchEngine(t *testing.T) {
	ctx := context.Background()

	// 1. Default DB fallback engine
	dbEng := NewEngine(config.SearchConfig{Driver: "db"})
	if dbEng.Name() != "db" {
		t.Fatalf("expected db engine, got %s", dbEng.Name())
	}
	if err := dbEng.IndexVideo(ctx, domain.Video{ID: 1}); err != nil {
		t.Fatalf("db index should be no-op: %v", err)
	}
	if hits, err := dbEng.Search(ctx, SearchParams{Keyword: "test"}); err != nil || hits != nil {
		t.Fatalf("db search should return nil,nil: hits=%+v err=%v", hits, err)
	}

	// 2. Meilisearch HTTP client against mock server
	var indexed bool
	var deleted bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/indexes/vod_idx/documents":
			indexed = true
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodDelete && r.URL.Path == "/indexes/vod_idx/documents/9":
			deleted = true
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodPost && r.URL.Path == "/indexes/vod_idx/search":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"hits":               []map[string]any{{"id": 9}, {"id": 12}},
				"estimatedTotalHits": 2,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	meili := NewEngine(config.SearchConfig{
		Driver:      "meilisearch",
		MeiliHost:   ts.URL,
		MeiliAPIKey: "test-key",
		MeiliIndex:  "vod_idx",
	})
	if meili.Name() != "meilisearch" {
		t.Fatalf("expected meilisearch engine, got %s", meili.Name())
	}
	if err := meili.IndexVideo(ctx, domain.Video{ID: 9, Title: "流浪地球", Status: 1}); err != nil || !indexed {
		t.Fatalf("meili index failed: err=%v indexed=%v", err, indexed)
	}
	hits, err := meili.Search(ctx, SearchParams{Keyword: "流浪", CategoryID: 1, Year: 2023, Page: 1, PageSize: 10})
	if err != nil || hits == nil || hits.Total != 2 || len(hits.IDs) != 2 || hits.IDs[0] != 9 {
		t.Fatalf("meili search failed: hits=%+v err=%v", hits, err)
	}
	if err := meili.DeleteVideo(ctx, 9); err != nil || !deleted {
		t.Fatalf("meili delete failed: err=%v deleted=%v", err, deleted)
	}
}
