package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
)

// RemotePreviewItem is returned when live-browsing an upstream MacCMS resource station for cherry-picking.
type RemotePreviewItem struct {
	VodID      int64  `json:"vod_id"`
	TypeID     int64  `json:"type_id"`
	TypeName   string `json:"type_name"`
	VodName    string `json:"vod_name"`
	VodRemarks string `json:"vod_remarks"`
	VodYear    string `json:"vod_year"`
	VodPic     string `json:"vod_pic"`
	VodTime    string `json:"vod_time"`
}

type RemoteBrowseResult struct {
	Page      int                 `json:"page"`
	PageCount int                 `json:"pagecount"`
	Total     int                 `json:"total"`
	Items     []RemotePreviewItem `json:"items"`
}

// BrowseRemote queries an upstream MacCMS API with optional search keyword (?wd=) and remote category (?t=)
// so webmasters can preview and cherry-pick individual movies (ideal for fulfilling /gbook movie requests).
func (s *Service) BrowseRemote(ctx context.Context, apiURL, keyword, remoteTypeID string, page int) (*RemoteBrowseResult, error) {
	if page <= 0 {
		page = 1
	}
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, fmt.Errorf("invalid api_url: %w", err)
	}
	q := u.Query()
	q.Set("ac", "detail")
	q.Set("pg", strconv.Itoa(page))
	if kw := strings.TrimSpace(keyword); kw != "" {
		q.Set("wd", kw)
	}
	if tid := strings.TrimSpace(remoteTypeID); tid != "" {
		q.Set("t", tid)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenVOD-Collector/1.3")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}

	var parsed *MacCMSResponse
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		parsed, err = ParseMacCMSXMLDetail(body)
	} else {
		var tmp MacCMSResponse
		err = json.Unmarshal(body, &tmp)
		parsed = &tmp
	}
	if err != nil {
		return nil, err
	}

	items := make([]RemotePreviewItem, 0, len(parsed.List))
	for _, it := range parsed.List {
		items = append(items, RemotePreviewItem{
			VodID:      it.VodID,
			TypeID:     it.TypeID,
			TypeName:   it.TypeName,
			VodName:    it.VodName,
			VodRemarks: it.VodRemarks,
			VodYear:    it.VodYear,
			VodPic:     it.VodPic,
		})
	}
	return &RemoteBrowseResult{
		Page:      page,
		PageCount: parsed.PageCount,
		Total:     parsed.Total,
		Items:     items,
	}, nil
}

type CherryPickReport struct {
	Requested int      `json:"requested"`
	Created   int      `json:"created"`
	Updated   int      `json:"updated"`
	Skipped   int      `json:"skipped"`
	Titles    []string `json:"titles"`
}

// CherryPickIDs fetches exact upstream video IDs (?ac=detail&ids=...) and imports them into localCategoryID.
func (s *Service) CherryPickIDs(ctx context.Context, apiURL string, ids []int64, localCategoryID int64) (*CherryPickReport, error) {
	if len(ids) == 0 {
		return nil, errors.New("请先勾选至少一部影片")
	}
	if localCategoryID <= 0 {
		var firstCat domain.Category
		if err := s.db.WithContext(ctx).Order("id ASC").First(&firstCat).Error; err != nil {
			return nil, errors.New("请先创建本地分类")
		}
		localCategoryID = firstCat.ID
	}

	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			idStrs = append(idStrs, strconv.FormatInt(id, 10))
		}
	}
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("ac", "detail")
	q.Set("ids", strings.Join(idStrs, ","))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenVOD-Collector/1.3")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}

	var parsed *MacCMSResponse
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		parsed, err = ParseMacCMSXMLDetail(body)
	} else {
		var tmp MacCMSResponse
		err = json.Unmarshal(body, &tmp)
		parsed = &tmp
	}
	if err != nil {
		return nil, err
	}

	rules := s.LoadGlobalRules(ctx)
	rep := &CherryPickReport{Requested: len(ids)}
	for _, item := range parsed.List {
		created, skipped, err := s.UpsertItemWithRules(ctx, localCategoryID, item, rules)
		if err != nil {
			continue
		}
		if skipped {
			rep.Skipped++
		} else if created {
			rep.Created++
			rep.Titles = append(rep.Titles, item.VodName)
		} else {
			rep.Updated++
			rep.Titles = append(rep.Titles, item.VodName)
		}
	}
	return rep, nil
}

// AutoMapCategories intelligently maps MacCMS remote categories (动作片/国产剧/日漫/大陆综艺...) to local categories.
func AutoMapCategories(remote []RemoteCategory, local []domain.Category) []MappingInput {
	findLocal := func(slugHints, nameHints []string) int64 {
		for _, c := range local {
			lowSlug := strings.ToLower(c.Slug)
			for _, sh := range slugHints {
				if strings.Contains(lowSlug, sh) {
					return c.ID
				}
			}
			for _, nh := range nameHints {
				if strings.Contains(c.Name, nh) {
					return c.ID
				}
			}
		}
		return 0
	}

	movieID := findLocal([]string{"movie", "film"}, []string{"电影"})
	seriesID := findLocal([]string{"series", "tv", "drama"}, []string{"电视", "连续剧", "剧集"})
	animeID := findLocal([]string{"anime", "cartoon"}, []string{"动漫", "动画"})
	varietyID := findLocal([]string{"variety", "show"}, []string{"综艺"})

	var out []MappingInput
	for _, rc := range remote {
		name := strings.TrimSpace(rc.TypeName)
		if name == "" {
			continue
		}
		var targetID int64
		// 1. Exact local name match first
		for _, lc := range local {
			if lc.Name == name {
				targetID = lc.ID
				break
			}
		}
		// 2. Semantic MacCMS category heuristic
		if targetID == 0 {
			switch {
			case strings.Contains(name, "动漫") || strings.Contains(name, "动画") || strings.Contains(name, "番剧") || strings.Contains(name, "里番"):
				targetID = animeID
			case strings.Contains(name, "综艺") || strings.Contains(name, "脱口秀") || strings.Contains(name, "晚会") || strings.Contains(name, "真人秀"):
				targetID = varietyID
			case strings.Contains(name, "剧") && !strings.Contains(name, "剧情片"):
				targetID = seriesID
			case strings.Contains(name, "片") || strings.Contains(name, "电影") || strings.Contains(name, "纪录"):
				if !strings.Contains(name, "伦理") && !strings.Contains(name, "福利") {
					targetID = movieID
				}
			}
		}
		if targetID > 0 {
			out = append(out, MappingInput{
				RemoteTypeID:    rc.TypeID,
				RemoteTypeName:  name,
				LocalCategoryID: targetID,
			})
		}
	}
	return out
}
