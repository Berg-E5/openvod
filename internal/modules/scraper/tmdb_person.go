package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

type tmdbPersonSearchResp struct {
	Results []struct {
		ID                 int64  `json:"id"`
		Name               string `json:"name"`
		ProfilePath        string `json:"profile_path"`
		KnownForDepartment string `json:"known_for_department"`
	} `json:"results"`
}

type tmdbPersonDetailResp struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	ProfilePath        string `json:"profile_path"`
	Biography          string `json:"biography"`
	Birthday           string `json:"birthday"`
	Gender             int    `json:"gender"` // 1=female, 2=male
	PlaceOfBirth       string `json:"place_of_birth"`
	KnownForDepartment string `json:"known_for_department"`
}

// ScrapeActor enriches an Actor profile from TMDB (/search/person + /person/{id}) with zh-CN portrait & biography.
func (s *TMDBService) ScrapeActor(ctx context.Context, name, apiKey string) (*domain.Actor, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("请提供明星姓名")
	}
	key := strings.TrimSpace(apiKey)
	if key == "" {
		var setting domain.SystemSetting
		if err := s.db.WithContext(ctx).Where("group_name = ? AND key_name = ?", "scraper", "tmdb_api_key").First(&setting).Error; err == nil {
			if v, ok := setting.ValueJSON["value"].(string); ok {
				key = strings.TrimSpace(v)
			}
		}
	}
	if key == "" {
		return nil, errors.New("请提供 TMDB API Key（或在系统运营配置中保存）")
	}

	searchURL := fmt.Sprintf("%s/search/person?api_key=%s&language=zh-CN&query=%s",
		s.apiBase, url.QueryEscape(key), url.QueryEscape(name))
	var sr tmdbPersonSearchResp
	if err := s.getJSON(ctx, searchURL, &sr); err != nil {
		return nil, err
	}
	if len(sr.Results) == 0 {
		return nil, fmt.Errorf("TMDB 未找到明星档案: %s", name)
	}
	hit := sr.Results[0]

	detURL := fmt.Sprintf("%s/person/%d?api_key=%s&language=zh-CN", s.apiBase, hit.ID, url.QueryEscape(key))
	var det tmdbPersonDetailResp
	if err := s.getJSON(ctx, detURL, &det); err != nil {
		return nil, err
	}

	gender := ""
	if det.Gender == 1 {
		gender = "女"
	} else if det.Gender == 2 {
		gender = "男"
	}
	profession := "演员"
	if strings.EqualFold(det.KnownForDepartment, "Directing") {
		profession = "导演"
	}
	avatar := ""
	if det.ProfilePath != "" {
		avatar = "https://image.tmdb.org/t/p/w500" + det.ProfilePath
	}

	var rec domain.Actor
	err := s.db.WithContext(ctx).Where("name = ?", name).First(&rec).Error
	if err == gorm.ErrRecordNotFound {
		rec = domain.Actor{
			Name:         name,
			EnglishName:  det.Name,
			Letter:       personLetter(det.Name, name),
			Gender:       gender,
			Region:       det.PlaceOfBirth,
			Profession:   profession,
			AvatarURL:    avatar,
			Birthday:     det.Birthday,
			Biography:    det.Biography,
			TMDBPersonID: det.ID,
		}
		if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
			return nil, err
		}
		return &rec, nil
	}
	if err != nil {
		return nil, err
	}
	if det.Name != "" {
		rec.EnglishName = det.Name
	}
	if avatar != "" {
		rec.AvatarURL = avatar
	}
	if det.Biography != "" {
		rec.Biography = det.Biography
	}
	if det.Birthday != "" {
		rec.Birthday = det.Birthday
	}
	if det.PlaceOfBirth != "" {
		rec.Region = det.PlaceOfBirth
	}
	if gender != "" {
		rec.Gender = gender
	}
	rec.Profession = profession
	rec.TMDBPersonID = det.ID
	if err := s.db.WithContext(ctx).Save(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func personLetter(en, cn string) string {
	for _, s := range []string{en, cn} {
		for _, r := range strings.TrimSpace(s) {
			if r >= 'a' && r <= 'z' {
				return string(unicode.ToUpper(r))
			}
			if r >= 'A' && r <= 'Z' {
				return string(r)
			}
			break
		}
	}
	return ""
}
