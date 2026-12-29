package seo

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

// SEOTemplates powers MacCMS-style variable SEO templates across all SSR pages.
// Supported variables: {site_name}, {title}, {remarks}, {year}, {region}, {category}, {actors}, {directors}, {synopsis}, {episode}
type SEOTemplates struct {
	HomeTitle           string `json:"home_title"`
	HomeKeywords        string `json:"home_keywords"`
	HomeDescription     string `json:"home_description"`
	CategoryTitle       string `json:"category_title"`
	CategoryKeywords    string `json:"category_keywords"`
	CategoryDescription string `json:"category_description"`
	DetailTitle         string `json:"detail_title"`
	DetailKeywords      string `json:"detail_keywords"`
	DetailDescription   string `json:"detail_description"`
	PlayTitle           string `json:"play_title"`
	PlayKeywords        string `json:"play_keywords"`
	PlayDescription     string `json:"play_description"`
	NewsTitle           string `json:"news_title"`
	ActorTitle          string `json:"actor_title"`
}

type PageMeta struct {
	Title       string `json:"title"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Image       string `json:"image"`
}

func DefaultSEOTemplates() SEOTemplates {
	return SEOTemplates{
		HomeTitle:           "{site_name} - 最新高清电影、电视剧、动漫免费在线观看",
		HomeKeywords:        "{site_name},高清电影,最新电视剧,热门动漫,免费在线观看",
		HomeDescription:     "{site_name}每日实时更新最新高清电影、热播电视剧、日漫国漫与高分综艺，支持多线路高速流畅播放。",
		CategoryTitle:       "最新{category}大全_高分{category}推荐 - {site_name}",
		CategoryKeywords:    "{category},最新{category},高分{category},{site_name}",
		CategoryDescription: "{site_name}为您精选最新热门{category}片单，支持按类型、地区、年份与评分多维筛选。",
		DetailTitle:         "{title}在线观看_{remarks}_{year}_{region} - {site_name}",
		DetailKeywords:      "{title},{title}在线观看,{actors},{category},{site_name}",
		DetailDescription:   "《{title}》({year}·{region})，主演：{actors}，导演：{directors}。{synopsis}",
		PlayTitle:           "正在播放 {title} {episode} - 高清流畅播放 - {site_name}",
		PlayKeywords:        "{title},{episode},{title}高清播放,{site_name}",
		PlayDescription:     "正在免费高清在线播放《{title}》{episode}，支持倍速、弹幕、多线路与备用解析切换。",
		NewsTitle:           "{title} - 影视资讯与深度影评 - {site_name}",
		ActorTitle:          "{title}参演与执导作品全集 - 明星档案库 - {site_name}",
	}
}

func (s *Service) LoadTemplates(ctx context.Context) SEOTemplates {
	tpl := DefaultSEOTemplates()
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "seo", "templates").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		_ = json.Unmarshal(raw, &tpl)
	}
	return tpl
}

func (s *Service) SaveTemplates(ctx context.Context, tpl SEOTemplates) error {
	raw, err := json.Marshal(tpl)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "seo",
		KeyName:   "templates",
		ValueJSON: m,
		IsSecret:  false,
		UpdatedAt: time.Now(),
	}).Error
}

// RenderVars substitutes {var} placeholders and cleans redundant separators when optional fields are empty.
func RenderVars(pattern string, vars map[string]string) string {
	out := pattern
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{"+k+"}", strings.TrimSpace(v))
	}
	// Clean empty separator sequences like "__", "()", "··"
	replacer := strings.NewReplacer("__", "_", ",,", ",", "()", "", "(·)", "", "··", "·")
	out = replacer.Replace(out)
	out = strings.Trim(out, " _,·-")
	if len([]rune(out)) > 200 {
		out = string([]rune(out)[:200])
	}
	return out
}

func BuildPageMeta(titleTpl, kwTpl, descTpl, image string, vars map[string]string) PageMeta {
	return PageMeta{
		Title:       RenderVars(titleTpl, vars),
		Keywords:    RenderVars(kwTpl, vars),
		Description: RenderVars(descTpl, vars),
		Image:       image,
	}
}
