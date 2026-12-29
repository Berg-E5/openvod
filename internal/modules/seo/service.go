package seo

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"gorm.io/gorm"
)

const SitemapShardSize = 5000

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) RobotsTxt(baseURL, adminPath string) string {
	base := strings.TrimRight(baseURL, "/")
	adm := "/" + strings.Trim(adminPath, "/")
	return fmt.Sprintf("User-agent: *\nDisallow: %s/\nDisallow: /api/\nSitemap: %s/sitemap.xml\n", adm, base)
}

type sitemapIndex struct {
	XMLName  xml.Name       `xml:"sitemapindex"`
	Xmlns    string         `xml:"xmlns,attr"`
	Sitemaps []sitemapEntry `xml:"sitemap"`
}

type sitemapEntry struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type urlSet struct {
	XMLName xml.Name   `xml:"urlset"`
	Xmlns   string     `xml:"xmlns,attr"`
	URLs    []urlEntry `xml:"url"`
}

type urlEntry struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

func (s *Service) SitemapIndexXML(ctx context.Context, baseURL string) ([]byte, error) {
	base := strings.TrimRight(baseURL, "/")
	var totalVideos int64
	_ = s.db.WithContext(ctx).Model(&domain.Video{}).Where("status = ?", domain.VideoStatusPublished).Count(&totalVideos).Error

	shards := int((totalVideos + SitemapShardSize - 1) / SitemapShardSize)
	if shards < 1 {
		shards = 1
	}

	nowStr := time.Now().Format("2006-01-02")
	entries := []sitemapEntry{
		{Loc: base + "/sitemap-pages.xml", LastMod: nowStr},
	}
	for p := 1; p <= shards; p++ {
		entries = append(entries, sitemapEntry{
			Loc:     fmt.Sprintf("%s/sitemap-videos-%d.xml", base, p),
			LastMod: nowStr,
		})
	}

	out, err := xml.MarshalIndent(sitemapIndex{
		Xmlns:    "http://www.sitemaps.org/schemas/sitemap/0.9",
		Sitemaps: entries,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

func (s *Service) SitemapPagesXML(ctx context.Context, baseURL string) ([]byte, error) {
	base := strings.TrimRight(baseURL, "/")
	nowStr := time.Now().Format("2006-01-02")
	urls := []urlEntry{
		{Loc: base + "/", LastMod: nowStr, ChangeFreq: "hourly", Priority: "1.0"},
		{Loc: base + "/rank", LastMod: nowStr, ChangeFreq: "daily", Priority: "0.9"},
		{Loc: base + "/schedule", LastMod: nowStr, ChangeFreq: "daily", Priority: "0.8"},
		{Loc: base + "/topics", LastMod: nowStr, ChangeFreq: "daily", Priority: "0.8"},
		{Loc: base + "/news", LastMod: nowStr, ChangeFreq: "daily", Priority: "0.8"},
		{Loc: base + "/actors", LastMod: nowStr, ChangeFreq: "weekly", Priority: "0.7"},
		{Loc: base + "/gbook", LastMod: nowStr, ChangeFreq: "daily", Priority: "0.6"},
	}

	var cats []domain.Category
	_ = s.db.WithContext(ctx).Where("is_visible = ?", true).Find(&cats).Error
	for _, c := range cats {
		urls = append(urls, urlEntry{Loc: base + "/category/" + c.Slug, ChangeFreq: "daily", Priority: "0.8"})
	}

	var topics []domain.Topic
	_ = s.db.WithContext(ctx).Where("is_visible = ?", true).Find(&topics).Error
	for _, t := range topics {
		urls = append(urls, urlEntry{Loc: base + "/topic/" + t.Slug, LastMod: t.UpdatedAt.Format("2006-01-02"), ChangeFreq: "weekly", Priority: "0.7"})
	}

	var articles []domain.Article
	_ = s.db.WithContext(ctx).Where("status = 1").Order("published_at DESC").Limit(500).Find(&articles).Error
	for _, a := range articles {
		urls = append(urls, urlEntry{Loc: base + "/news/" + a.Slug, LastMod: a.UpdatedAt.Format("2006-01-02"), ChangeFreq: "weekly", Priority: "0.7"})
	}

	out, err := xml.MarshalIndent(urlSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

func (s *Service) SitemapVideosXML(ctx context.Context, baseURL string, page int) ([]byte, error) {
	if page <= 0 {
		page = 1
	}
	base := strings.TrimRight(baseURL, "/")
	var vids []domain.Video
	_ = s.db.WithContext(ctx).
		Select("slug", "updated_at").
		Where("status = ?", domain.VideoStatusPublished).
		Order("id ASC").
		Offset((page - 1) * SitemapShardSize).
		Limit(SitemapShardSize).
		Find(&vids).Error

	urls := make([]urlEntry, 0, len(vids))
	for _, v := range vids {
		urls = append(urls, urlEntry{
			Loc:        base + "/video/" + v.Slug,
			LastMod:    v.UpdatedAt.Format("2006-01-02"),
			ChangeFreq: "weekly",
			Priority:   "0.7",
		})
	}
	out, err := xml.MarshalIndent(urlSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

// VideoJSONLD builds Schema.org Movie/TVSeries JSON-LD structured data for rich search snippets.
func VideoJSONLD(baseURL string, detail *catalog.VideoDetailView) string {
	if detail == nil {
		return ""
	}
	v := detail.Video
	schemaType := "Movie"
	if len(detail.PlayLines) > 0 && len(detail.PlayLines[0].Episodes) > 1 {
		schemaType = "TVSeries"
	}
	doc := map[string]any{
		"@context":    "https://schema.org",
		"@type":       schemaType,
		"name":        v.Title,
		"url":         strings.TrimRight(baseURL, "/") + "/video/" + v.Slug,
		"image":       v.PosterURL,
		"description": v.Synopsis,
		"genre":       v.Genres,
	}
	if v.ReleaseYear > 0 {
		doc["datePublished"] = fmt.Sprintf("%04d-01-01", v.ReleaseYear)
	}
	if v.Rating > 0 {
		doc["aggregateRating"] = map[string]any{
			"@type":       "AggregateRating",
			"ratingValue": v.Rating,
			"bestRating":  10,
			"ratingCount": maxInt(v.RatingCount, 1),
		}
	}
	if len(v.Directors) > 0 {
		dirs := make([]map[string]string, 0, len(v.Directors))
		for _, d := range v.Directors {
			dirs = append(dirs, map[string]string{"@type": "Person", "name": d})
		}
		doc["director"] = dirs
	}
	if len(v.Actors) > 0 {
		acts := make([]map[string]string, 0, len(v.Actors))
		for _, a := range v.Actors {
			acts = append(acts, map[string]string{"@type": "Person", "name": a})
		}
		doc["actor"] = acts
	}
	b, _ := json.Marshal(doc)
	return string(b)
}

// ArticleJSONLD builds Schema.org NewsArticle JSON-LD for movie news/review SEO articles.
func ArticleJSONLD(baseURL string, art *domain.Article) string {
	if art == nil {
		return ""
	}
	doc := map[string]any{
		"@context":      "https://schema.org",
		"@type":         "NewsArticle",
		"headline":      art.Title,
		"description":   art.Summary,
		"url":           strings.TrimRight(baseURL, "/") + "/news/" + art.Slug,
		"image":         art.CoverURL,
		"datePublished": art.PublishedAt.Format(time.RFC3339),
		"dateModified":  art.UpdatedAt.Format(time.RFC3339),
		"author":        map[string]string{"@type": "Person", "name": art.Author},
	}
	b, _ := json.Marshal(doc)
	return string(b)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
