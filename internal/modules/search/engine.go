package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
)

type SearchParams struct {
	Keyword    string
	CategoryID int64
	Region     string
	Year       int
	Page       int
	PageSize   int
}

type SearchHits struct {
	IDs   []int64
	Total int64
}

type Engine interface {
	Name() string
	IndexVideo(ctx context.Context, v domain.Video) error
	DeleteVideo(ctx context.Context, videoID int64) error
	Search(ctx context.Context, params SearchParams) (*SearchHits, error)
}

func NewEngine(cfg config.SearchConfig) Engine {
	if strings.EqualFold(cfg.Driver, "meilisearch") && cfg.MeiliHost != "" {
		return NewMeilisearchEngine(cfg.MeiliHost, cfg.MeiliAPIKey, cfg.MeiliIndex)
	}
	return &DBEngine{}
}

// DBEngine signals catalog.Service to execute dialect-native SQL queries directly.
type DBEngine struct{}

func (d *DBEngine) Name() string                                          { return "db" }
func (d *DBEngine) IndexVideo(_ context.Context, _ domain.Video) error    { return nil }
func (d *DBEngine) DeleteVideo(_ context.Context, _ int64) error          { return nil }
func (d *DBEngine) Search(_ context.Context, _ SearchParams) (*SearchHits, error) {
	return nil, nil
}

// MeilisearchEngine connects to a Meilisearch instance for sub-10ms typo-tolerant CJK/Pinyin search.
type MeilisearchEngine struct {
	host       string
	apiKey     string
	indexName  string
	httpClient *http.Client
}

func NewMeilisearchEngine(host, apiKey, indexName string) *MeilisearchEngine {
	if indexName == "" {
		indexName = "openvod_videos"
	}
	return &MeilisearchEngine{
		host:       strings.TrimRight(host, "/"),
		apiKey:     apiKey,
		indexName:  indexName,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func (m *MeilisearchEngine) Name() string { return "meilisearch" }

type meiliDoc struct {
	ID          int64    `json:"id"`
	CategoryID  int64    `json:"category_id"`
	Title       string   `json:"title"`
	SubTitle    string   `json:"sub_title"`
	Actors      []string `json:"actors"`
	Directors   []string `json:"directors"`
	Genres      []string `json:"genres"`
	Region      string   `json:"region"`
	ReleaseYear int16    `json:"release_year"`
	Rating      float64  `json:"rating"`
	HitsTotal   int64    `json:"hits_total"`
	Status      int16    `json:"status"`
}

func (m *MeilisearchEngine) IndexVideo(ctx context.Context, v domain.Video) error {
	doc := meiliDoc{
		ID:          v.ID,
		CategoryID:  v.CategoryID,
		Title:       v.Title,
		SubTitle:    v.SubTitle,
		Actors:      v.Actors,
		Directors:   v.Directors,
		Genres:      v.Genres,
		Region:      v.Region,
		ReleaseYear: v.ReleaseYear,
		Rating:      v.Rating,
		HitsTotal:   v.HitsTotal,
		Status:      v.Status,
	}
	payload, _ := json.Marshal([]meiliDoc{doc})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/indexes/%s/documents?primaryKey=id", m.host, m.indexName),
		bytes.NewReader(payload))
	if err != nil {
		return err
	}
	m.applyHeaders(req)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("meilisearch index error (%d): %s", resp.StatusCode, string(b))
	}
	return nil
}

func (m *MeilisearchEngine) DeleteVideo(ctx context.Context, videoID int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		fmt.Sprintf("%s/indexes/%s/documents/%d", m.host, m.indexName, videoID), nil)
	if err != nil {
		return err
	}
	m.applyHeaders(req)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (m *MeilisearchEngine) Search(ctx context.Context, p SearchParams) (*SearchHits, error) {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PageSize <= 0 {
		p.PageSize = 24
	}
	filters := []string{"status = 1"}
	if p.CategoryID > 0 {
		filters = append(filters, fmt.Sprintf("category_id = %d", p.CategoryID))
	}
	if p.Year > 0 {
		filters = append(filters, fmt.Sprintf("release_year = %d", p.Year))
	}
	if p.Region != "" {
		filters = append(filters, fmt.Sprintf("region = %q", p.Region))
	}

	body, _ := json.Marshal(map[string]any{
		"q":                   p.Keyword,
		"filter":              strings.Join(filters, " AND "),
		"limit":               p.PageSize,
		"offset":              (p.Page - 1) * p.PageSize,
		"attributesToRetrieve": []string{"id"},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/indexes/%s/search", m.host, m.indexName), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	m.applyHeaders(req)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("meilisearch search status %d", resp.StatusCode)
	}

	var parsed struct {
		Hits               []struct{ ID int64 `json:"id"` } `json:"hits"`
		EstimatedTotalHits int64                            `json:"estimatedTotalHits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(parsed.Hits))
	for _, h := range parsed.Hits {
		ids = append(ids, h.ID)
	}
	return &SearchHits{IDs: ids, Total: parsed.EstimatedTotalHits}, nil
}

func (m *MeilisearchEngine) applyHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	if m.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+m.apiKey)
	}
}
