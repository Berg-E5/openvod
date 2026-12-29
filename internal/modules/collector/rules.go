package collector

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

// CollectRules mirrors and improves MacCMS v10 collection governance:
// keyword blacklist, ad-text replacement, secondary-update field allowlist, random initial hits,
// minimum year filter, default publish/review status, download link sync, and Locoy push secret.
type CollectRules struct {
	FilterKeywords []string `json:"filter_keywords"` // skip video if title/remarks contains any keyword
	ReplaceRules   []string `json:"replace_rules"`   // each entry: "old=new" (or "old=" to strip)
	UpdateFields   []string `json:"update_fields"`   // episodes | remarks | poster_url | synopsis | downloads
	MinYear        int      `json:"min_year"`        // 0 = disabled
	RandomHitsMin  int      `json:"random_hits_min"` // 0 = disabled
	RandomHitsMax  int      `json:"random_hits_max"`
	DefaultStatus      int16    `json:"default_status"` // 1=published, 0=draft
	SyncDownloads      bool     `json:"sync_downloads"`
	PushSecret         string   `json:"push_secret"` // Locoy / Python crawler push API token
	DataOpt            int      `json:"data_opt,omitempty"`             // 0=add+update, 1=add only, 2=update only
	SkipPosterLocalize bool     `json:"skip_poster_localize,omitempty"` // per-source sync_pic_opt="disable"
}

func DefaultCollectRules() CollectRules {
	return CollectRules{
		FilterKeywords: []string{},
		ReplaceRules:   []string{},
		UpdateFields:   []string{"episodes", "remarks", "downloads"},
		MinYear:        0,
		RandomHitsMin:  0,
		RandomHitsMax:  0,
		DefaultStatus:  domain.VideoStatusPublished,
		SyncDownloads:  true,
		PushSecret:     "",
	}
}

func (r CollectRules) AllowsUpdate(field string) bool {
	if len(r.UpdateFields) == 0 {
		return field == "episodes" || field == "remarks" || field == "downloads"
	}
	for _, f := range r.UpdateFields {
		if strings.EqualFold(strings.TrimSpace(f), field) {
			return true
		}
	}
	return false
}

// ShouldSkip evaluates filter_keywords and min_year before database insertion.
func (r CollectRules) ShouldSkip(item MacCMSItem, year int) (bool, string) {
	if r.MinYear > 0 && year > 0 && year < r.MinYear {
		return true, "below min_year"
	}
	haystack := strings.ToLower(item.VodName + " " + item.VodRemarks + " " + item.VodClass)
	for _, kw := range r.FilterKeywords {
		k := strings.ToLower(strings.TrimSpace(kw))
		if k != "" && strings.Contains(haystack, k) {
			return true, "matched filter keyword: " + kw
		}
	}
	return false, ""
}

// ApplyReplacements cleans resource-station ads/watermarks from title, synopsis, and remarks.
func (r CollectRules) ApplyReplacements(item *MacCMSItem) {
	if len(r.ReplaceRules) == 0 {
		return
	}
	for _, raw := range r.ReplaceRules {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parts := strings.SplitN(raw, "=", 2)
		oldStr := parts[0]
		newStr := ""
		if len(parts) == 2 {
			newStr = parts[1]
		}
		if oldStr == "" {
			continue
		}
		item.VodName = strings.ReplaceAll(item.VodName, oldStr, newStr)
		item.VodSub = strings.ReplaceAll(item.VodSub, oldStr, newStr)
		item.VodRemarks = strings.ReplaceAll(item.VodRemarks, oldStr, newStr)
		item.VodContent = strings.ReplaceAll(item.VodContent, oldStr, newStr)
	}
}

func (r CollectRules) RandomInitialHits() int64 {
	if r.RandomHitsMax <= 0 || r.RandomHitsMax < r.RandomHitsMin {
		return 0
	}
	minVal := r.RandomHitsMin
	if minVal < 0 {
		minVal = 0
	}
	span := r.RandomHitsMax - minVal + 1
	if span <= 1 {
		return int64(minVal)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(span)))
	if err != nil {
		return int64(minVal)
	}
	return int64(minVal) + n.Int64()
}

func (s *Service) LoadGlobalRules(ctx context.Context) CollectRules {
	rules := DefaultCollectRules()
	if s.db == nil {
		return rules
	}
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "collector", "global_rules").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		_ = json.Unmarshal(raw, &rules)
	}
	return rules
}

func (s *Service) SaveGlobalRules(ctx context.Context, rules CollectRules) error {
	raw, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "collector",
		KeyName:   "global_rules",
		ValueJSON: m,
		IsSecret:  false,
		UpdatedAt: time.Now(),
	}).Error
}

var extractCodeRe = regexp.MustCompile(`(?i)(?:pwd=|提取码[：:\s]*)([a-zA-Z0-9]{4,8})`)

// ParseMacCMSDownloads parses MacCMS vod_down_from / vod_down_url into normalized VideoDownload entries.
func ParseMacCMSDownloads(downFrom, downURL string) []domain.VideoDownload {
	if strings.TrimSpace(downURL) == "" {
		return nil
	}
	sources := strings.Split(downFrom, "$$$")
	groups := strings.Split(downURL, "$$$")
	var out []domain.VideoDownload
	order := 1
	for i, grp := range groups {
		providerRaw := "direct"
		if i < len(sources) && strings.TrimSpace(sources[i]) != "" {
			providerRaw = strings.ToLower(strings.TrimSpace(sources[i]))
		}
		for _, item := range strings.Split(grp, "#") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			title := "高清资源下载"
			rawURL := item
			if parts := strings.SplitN(item, "$", 2); len(parts) == 2 {
				if t := strings.TrimSpace(parts[0]); t != "" {
					title = t
				}
				rawURL = strings.TrimSpace(parts[1])
			}
			if rawURL == "" {
				continue
			}
			provider := detectDownloadProvider(providerRaw, rawURL)
			code := ""
			if m := extractCodeRe.FindStringSubmatch(rawURL + " " + title); len(m) == 2 {
				code = m[1]
			}
			out = append(out, domain.VideoDownload{
				Provider:    provider,
				Title:       title,
				DownloadURL: rawURL,
				ExtractCode: code,
				SortOrder:   order,
			})
			order++
		}
	}
	return out
}

func detectDownloadProvider(hint, rawURL string) string {
	low := strings.ToLower(hint + " " + rawURL)
	switch {
	case strings.Contains(low, "quark") || strings.Contains(low, "夸克"):
		return "quark"
	case strings.Contains(low, "baidu") || strings.Contains(low, "百度"):
		return "baidu"
	case strings.Contains(low, "alipan") || strings.Contains(low, "aliyundrive") || strings.Contains(low, "阿里"):
		return "aliyun"
	case strings.HasPrefix(strings.ToLower(rawURL), "magnet:") || strings.Contains(low, "bt") || strings.Contains(low, "xunlei"):
		return "magnet"
	default:
		return "direct"
	}
}
