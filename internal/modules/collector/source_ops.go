package collector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TestSourceResult models MacCMS collect/info.html live connectivity test + protocol auto-detection.
type TestSourceResult struct {
	OK             bool   `json:"ok"`
	Protocol       string `json:"protocol"` // maccms_json | maccms_xml
	LatencyMS      int64  `json:"latency_ms"`
	CategoryCount  int    `json:"category_count"`
	Message        string `json:"message"`
}

func (s *Service) TestSourceConnectivity(ctx context.Context, rawAPIURL, attachParam string) (*TestSourceResult, error) {
	u, err := url.Parse(strings.TrimSpace(rawAPIURL))
	if err != nil {
		return nil, fmt.Errorf("无效接口地址: %w", err)
	}
	q := u.Query()
	q.Set("ac", "list")
	if ap := strings.TrimPrefix(strings.TrimSpace(attachParam), "&"); ap != "" {
		if extra, err := url.ParseQuery(ap); err == nil {
			for k, vals := range extra {
				if len(vals) > 0 {
					q.Set(k, vals[0])
				}
			}
		}
	}
	u.RawQuery = q.Encode()

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenVOD-Collector/1.4")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求资源站失败: %w", err)
	}
	defer resp.Body.Close()
	latency := time.Since(start).Milliseconds()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("上游返回 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "<") {
		cats, err := ParseMacCMSXMLCategories(body)
		if err != nil {
			return nil, err
		}
		return &TestSourceResult{
			OK:            true,
			Protocol:      "maccms_xml",
			LatencyMS:     latency,
			CategoryCount: len(cats),
			Message:       fmt.Sprintf("连接成功！自动识别为 XML 协议，发现 %d 个远端分类 (%dms)", len(cats), latency),
		}, nil
	}
	cats, err := s.FetchRemoteCategories(ctx, u.String())
	if err != nil {
		return nil, err
	}
	return &TestSourceResult{
		OK:            true,
		Protocol:      "maccms_json",
		LatencyMS:     latency,
		CategoryCount: len(cats),
		Message:       fmt.Sprintf("连接成功！自动识别为 JSON 协议，发现 %d 个远端分类 (%dms)", len(cats), latency),
	}, nil
}

// filterPlaySourcesByCode strips lines not in allowedCodes (mirrors MacCMS collect_filter_from).
func filterPlaySourcesByCode(item *MacCMSItem, allowedCSV string) {
	csv := strings.TrimSpace(allowedCSV)
	if csv == "" || item.VodPlayFrom == "" {
		return
	}
	allowed := map[string]bool{}
	for _, p := range strings.Split(strings.ReplaceAll(csv, "，", ","), ",") {
		if k := strings.ToLower(strings.TrimSpace(p)); k != "" {
			allowed[k] = true
		}
	}
	if len(allowed) == 0 {
		return
	}
	froms := strings.Split(item.VodPlayFrom, "$$$")
	urls := strings.Split(item.VodPlayURL, "$$$")
	var keptFrom, keptURL []string
	for i, f := range froms {
		if i >= len(urls) {
			break
		}
		if allowed[strings.ToLower(strings.TrimSpace(f))] {
			keptFrom = append(keptFrom, f)
			keptURL = append(keptURL, urls[i])
		}
	}
	item.VodPlayFrom = strings.Join(keptFrom, "$$$")
	item.VodPlayURL = strings.Join(keptURL, "$$$")
}
