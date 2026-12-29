package collector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/security"
)

type M3U8Proxy struct {
	httpClient *http.Client
	cache      cache.Store
}

func NewM3U8Proxy(store cache.Store) *M3U8Proxy {
	return &M3U8Proxy{
		httpClient: security.NewSSRFSafeHTTPClient(12 * time.Second),
		cache:      store,
	}
}

func (p *M3U8Proxy) FetchAndClean(ctx context.Context, targetURL string) (string, error) {
	if p.cache != nil {
		if cached, ok := p.cache.Get(ctx, "m3u8:"+targetURL); ok {
			return cached, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 OpenVOD-HLS-Cleaner/1.0")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("upstream m3u8 status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}

	cleaned := CleanM3U8(string(body), targetURL)
	if p.cache != nil {
		_ = p.cache.Set(ctx, "m3u8:"+targetURL, cleaned, 60*time.Second)
	}
	return cleaned, nil
}

// CleanM3U8 resolves relative segment URIs to absolute URLs and strips injected ad blocks
// enclosed by #EXT-X-DISCONTINUITY markers whose segment path prefix deviates from the main stream.
func CleanM3U8(raw, baseURL string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return raw
	}

	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")

	// Split stream into blocks separated by #EXT-X-DISCONTINUITY
	type block struct {
		lines      []string
		prefixes   map[string]int
		segCount   int
		hasContent bool
	}

	var header []string
	var blocks []block
	cur := block{prefixes: map[string]int{}}
	inBody := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !inBody && (strings.HasPrefix(trimmed, "#EXTM3U") ||
			strings.HasPrefix(trimmed, "#EXT-X-VERSION") ||
			strings.HasPrefix(trimmed, "#EXT-X-TARGETDURATION") ||
			strings.HasPrefix(trimmed, "#EXT-X-MEDIA-SEQUENCE") ||
			strings.HasPrefix(trimmed, "#EXT-X-PLAYLIST-TYPE")) {
			header = append(header, trimmed)
			continue
		}
		if trimmed == "#EXT-X-DISCONTINUITY" {
			if cur.hasContent {
				blocks = append(blocks, cur)
				cur = block{prefixes: map[string]int{}}
			}
			inBody = true
			continue
		}
		inBody = true
		cur.hasContent = true
		if !strings.HasPrefix(trimmed, "#") {
			abs := resolveAbsURL(base, trimmed)
			cur.lines = append(cur.lines, abs)
			cur.segCount++
			cur.prefixes[segmentPrefix(abs)]++
		} else {
			cur.lines = append(cur.lines, trimmed)
		}
	}
	if cur.hasContent {
		blocks = append(blocks, cur)
	}

	// Determine dominant path prefix across all segments (the real movie stream)
	prefixTotals := map[string]int{}
	for _, b := range blocks {
		for pref, cnt := range b.prefixes {
			prefixTotals[pref] += cnt
		}
	}
	var mainPrefix string
	maxCnt := 0
	for pref, cnt := range prefixTotals {
		if cnt > maxCnt {
			maxCnt = cnt
			mainPrefix = pref
		}
	}

	var out []string
	out = append(out, header...)
	for idx, b := range blocks {
		// Drop injected short discontinuity ad blocks whose prefix differs from dominant stream
		if len(blocks) > 1 && b.segCount > 0 && b.segCount <= 15 && mainPrefix != "" && b.prefixes[mainPrefix] == 0 {
			continue
		}
		if idx > 0 && len(out) > len(header) {
			out = append(out, "#EXT-X-DISCONTINUITY")
		}
		out = append(out, b.lines...)
	}

	if len(out) == 0 || out[len(out)-1] != "#EXT-X-ENDLIST" {
		if strings.Contains(raw, "#EXT-X-ENDLIST") {
			out = append(out, "#EXT-X-ENDLIST")
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func resolveAbsURL(base *url.URL, ref string) string {
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(u).String()
}

func segmentPrefix(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Host + path.Dir(u.Path)
}
