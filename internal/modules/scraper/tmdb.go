package scraper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"gorm.io/gorm"
)

const (
	defaultTMDBBase = "https://api.themoviedb.org/3"
	tmdbPosterBase  = "https://image.tmdb.org/t/p/w780"
	tmdbBackBase    = "https://image.tmdb.org/t/p/original"
)

type TMDBService struct {
	db         *gorm.DB
	apiBase    string
	httpClient *http.Client
}

func NewTMDBService(db *gorm.DB) *TMDBService {
	return &TMDBService{
		db:         db,
		apiBase:    defaultTMDBBase,
		httpClient: security.NewSSRFSafeHTTPClient(15 * time.Second),
	}
}

func (s *TMDBService) SetTestClient(apiBase string, c *http.Client) {
	if apiBase != "" {
		s.apiBase = strings.TrimRight(apiBase, "/")
	}
	if c != nil {
		s.httpClient = c
	}
}

type ScrapeRequest struct {
	APIKey    string `json:"api_key"`
	Query     string `json:"query"`
	Year      int    `json:"year"`
	MediaType string `json:"media_type"` // auto | movie | tv
	LockAll   bool   `json:"lock_all"`
}

type tmdbSearchResp struct {
	Results []struct {
		ID           int64   `json:"id"`
		MediaType    string  `json:"media_type"`
		Title        string  `json:"title"`
		Name         string  `json:"name"`
		Overview     string  `json:"overview"`
		PosterPath   string  `json:"poster_path"`
		BackdropPath string  `json:"backdrop_path"`
		ReleaseDate  string  `json:"release_date"`
		FirstAirDate string  `json:"first_air_date"`
		VoteAverage  float64 `json:"vote_average"`
	} `json:"results"`
}

type tmdbDetailResp struct {
	ID           int64   `json:"id"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	Tagline      string  `json:"tagline"`
	Overview     string  `json:"overview"`
	PosterPath   string  `json:"poster_path"`
	BackdropPath string  `json:"backdrop_path"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	VoteAverage  float64 `json:"vote_average"`
	Genres       []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Credits struct {
		Cast []struct {
			Name string `json:"name"`
		} `json:"cast"`
		Crew []struct {
			Job  string `json:"job"`
			Name string `json:"name"`
		} `json:"crew"`
	} `json:"credits"`
}

// ScrapeVideo fetches localized zh-CN metadata from TMDB and enriches the video record.
func (s *TMDBService) ScrapeVideo(ctx context.Context, videoID int64, req ScrapeRequest) (*domain.Video, error) {
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		// Fallback to stored system setting
		var setting domain.SystemSetting
		if err := s.db.WithContext(ctx).Where("group_name = ? AND key_name = ?", "scraper", "tmdb_api_key").First(&setting).Error; err == nil {
			if v, ok := setting.ValueJSON["value"].(string); ok {
				apiKey = strings.TrimSpace(v)
			}
		}
	}
	if apiKey == "" {
		return nil, errors.New("请提供 TMDB API Key（或在系统设置中配置 scraper.tmdb_api_key）")
	}

	var video domain.Video
	if err := s.db.WithContext(ctx).First(&video, videoID).Error; err != nil {
		return nil, err
	}

	query := strings.TrimSpace(req.Query)
	if query == "" {
		query = video.Title
	}
	searchEndpoint := "/search/multi"
	if req.MediaType == "movie" {
		searchEndpoint = "/search/movie"
	} else if req.MediaType == "tv" {
		searchEndpoint = "/search/tv"
	}

	u := fmt.Sprintf("%s%s?api_key=%s&language=zh-CN&query=%s",
		s.apiBase, searchEndpoint, url.QueryEscape(apiKey), url.QueryEscape(query))
	if req.Year > 0 && req.MediaType == "movie" {
		u += "&year=" + strconv.Itoa(req.Year)
	}

	var searchRes tmdbSearchResp
	if err := s.getJSON(ctx, u, &searchRes); err != nil {
		return nil, err
	}
	if len(searchRes.Results) == 0 {
		return nil, fmt.Errorf("TMDB 未检索到匹配影片: %s", query)
	}

	hit := searchRes.Results[0]
	mType := hit.MediaType
	if mType != "movie" && mType != "tv" {
		if req.MediaType == "tv" {
			mType = "tv"
		} else {
			mType = "movie"
		}
	}

	detailURL := fmt.Sprintf("%s/%s/%d?api_key=%s&language=zh-CN&append_to_response=credits",
		s.apiBase, mType, hit.ID, url.QueryEscape(apiKey))
	var detail tmdbDetailResp
	if err := s.getJSON(ctx, detailURL, &detail); err != nil {
		return nil, err
	}

	if detail.PosterPath != "" {
		video.PosterURL = tmdbPosterBase + detail.PosterPath
	}
	if detail.BackdropPath != "" {
		video.BackdropURL = tmdbBackBase + detail.BackdropPath
	}
	if detail.Overview != "" {
		video.Synopsis = detail.Overview
	}
	if detail.Tagline != "" && video.SubTitle == "" {
		video.SubTitle = detail.Tagline
	}
	if detail.VoteAverage > 0 {
		video.Rating = math.Round(detail.VoteAverage*10) / 10
	}
	dateStr := detail.ReleaseDate
	if dateStr == "" {
		dateStr = detail.FirstAirDate
	}
	if len(dateStr) >= 4 {
		if y, err := strconv.Atoi(dateStr[:4]); err == nil && y > 1900 {
			video.ReleaseYear = int16(y)
		}
	}
	if len(detail.Genres) > 0 {
		genres := make(domain.StringSlice, 0, len(detail.Genres))
		for _, g := range detail.Genres {
			genres = append(genres, g.Name)
		}
		video.Genres = genres
	}
	var directors, actors domain.StringSlice
	for _, c := range detail.Credits.Crew {
		if c.Job == "Director" && len(directors) < 5 {
			directors = append(directors, c.Name)
		}
	}
	for _, c := range detail.Credits.Cast {
		if len(actors) < 10 {
			actors = append(actors, c.Name)
		}
	}
	if len(directors) > 0 {
		video.Directors = directors
	}
	if len(actors) > 0 {
		video.Actors = actors
	}
	video.TMDBID = fmt.Sprintf("%s:%d", mType, detail.ID)

	if req.LockAll {
		locked := map[string]struct{}{}
		for _, f := range video.LockedFields {
			locked[f] = struct{}{}
		}
		for _, f := range []string{"poster_url", "backdrop_url", "synopsis", "genres", "actors", "directors"} {
			locked[f] = struct{}{}
		}
		out := make(domain.StringSlice, 0, len(locked))
		for k := range locked {
			out = append(out, k)
		}
		video.LockedFields = out
	}

	if err := s.db.WithContext(ctx).Save(&video).Error; err != nil {
		return nil, err
	}
	return &video, nil
}

func (s *TMDBService) getJSON(ctx context.Context, rawURL string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("tmdb api status %d: %s", resp.StatusCode, string(b))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(target)
}
