package domain

import (
	"strings"
	"unicode"
)

// knownPlaySourceNames maps common MacCMS / resource-site play codes to viewer-friendly Chinese names.
var knownPlaySourceNames = map[string]string{
	"rym3u8":       "如意极速",
	"ruyim3u8":     "如意极速",
	"ruyi":         "如意内嵌",
	"ryplayer":     "如意内嵌",
	"ryyun":        "如意内嵌",
	"jlm3u8":       "金龙极速",
	"jinlongm3u8":  "金龙极速",
	"jlplayer":     "金龙内嵌",
	"jinlong":      "金龙内嵌",
	"jlyun":        "金龙内嵌",
	"ffm3u8":       "非凡极速",
	"feifanm3u8":   "非凡极速",
	"feifan":       "非凡内嵌",
	"ffyun":        "非凡内嵌",
	"ffplayer":     "非凡内嵌",
	"lzm3u8":       "量子极速",
	"liangzim3u8":  "量子极速",
	"liangzi":      "量子内嵌",
	"lzyun":        "量子内嵌",
	"lzplayer":     "量子内嵌",
	"wlm3u8":       "卧龙极速",
	"wolongm3u8":   "卧龙极速",
	"wolong":       "卧龙内嵌",
	"wlyun":        "卧龙内嵌",
	"wlplayer":     "卧龙内嵌",
	"bfzym3u8":     "暴风极速",
	"bfm3u8":       "暴风极速",
	"bfyun":        "暴风内嵌",
	"bfplayer":     "暴风内嵌",
	"hnm3u8":       "红牛极速",
	"hongnium3u8":  "红牛极速",
	"hnyun":        "红牛内嵌",
	"hnplayer":     "红牛内嵌",
	"snm3u8":       "索尼极速",
	"suonim3u8":    "索尼极速",
	"snyun":        "索尼内嵌",
	"snplayer":     "索尼内嵌",
	"kcm3u8":       "快车极速",
	"kuaichem3u8":  "快车极速",
	"kcyun":        "快车内嵌",
	"kcplayer":     "快车内嵌",
	"ukm3u8":       "U酷极速",
	"ukum3u8":      "U酷极速",
	"ukyun":        "U酷内嵌",
	"ikm3u8":       "爱坤极速",
	"ikunm3u8":     "爱坤极速",
	"ikyun":        "爱坤内嵌",
	"subm3u8":      "速播极速",
	"subom3u8":     "速播极速",
	"subyun":       "速播内嵌",
	"gsm3u8":       "光速极速",
	"guangsum3u8":  "光速极速",
	"gsyun":        "光速内嵌",
	"kdm3u8":       "酷点极速",
	"kudianm3u8":   "酷点极速",
	"xlm3u8":       "新浪极速",
	"xinlangm3u8":  "新浪极速",
	"wjm3u8":       "无尽极速",
	"wujinm3u8":    "无尽极速",
	"wjyun":        "无尽内嵌",
	"dbm3u8":       "百度极速",
	"zuidam3u8":    "最大极速",
	"zdm3u8":       "最大极速",
	"zuidall":      "最大内嵌",
	"zdyun":        "最大内嵌",
	"m3u8":         "极速直连",
	"hls":          "极速直连",
	"hosted_hls":   "自建高清",
	"local_hls":    "自建高清",
	"self_hls":     "自建高清",
	"openvod_hls":  "自建高清",
	"direct_mp4":   "直连超清",
}

// FriendlyPlaySourceName converts raw collector play-source codes (e.g. "rym3u8", "jlplayer")
// into clean viewer-facing Chinese display names while respecting sourceType.
func FriendlyPlaySourceName(code, sourceType string) string {
	low := strings.ToLower(strings.TrimSpace(code))
	if low == "" {
		if sourceType == SourceTypeParserIframe {
			return "兼容线路"
		}
		return "极速线路"
	}
	if low == "jl" {
		if sourceType == SourceTypeExternalM3U8 {
			return "金龙极速"
		}
		return "金龙内嵌"
	}
	if mapped, ok := knownPlaySourceNames[low]; ok {
		return mapped
	}

	prefix := low
	for _, suf := range []string{"_m3u8", "-m3u8", "m3u8", "_player", "-player", "player", "_yun", "-yun", "yun", "zy"} {
		if strings.HasSuffix(prefix, suf) && len(prefix) > len(suf) {
			prefix = strings.TrimSuffix(prefix, suf)
			break
		}
	}
	prefix = strings.Trim(prefix, "_- ")
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	prefix = strings.ToUpper(prefix)

	switch sourceType {
	case SourceTypeHostedHLS:
		if prefix != "" && prefix != "HLS" {
			return "自建高清 · " + prefix
		}
		return "自建高清"
	case SourceTypeExternalM3U8:
		if prefix != "" && prefix != "M3U8" && prefix != "HLS" {
			return "极速线路 · " + prefix
		}
		return "极速线路"
	default:
		if prefix != "" {
			return "兼容线路 · " + prefix
		}
		return "兼容线路"
	}
}

// IsRawPlaySourceName returns true when a play source's display name is still an un-prettified
// raw collector code (e.g. "rym3u8", "jlplayer", "jl") rather than a human-curated label.
func IsRawPlaySourceName(name, code string) bool {
	n := strings.TrimSpace(name)
	c := strings.TrimSpace(code)
	if n == "" {
		return true
	}
	if hasHanRune(n) {
		return false
	}
	if c != "" && strings.EqualFold(n, c) {
		return true
	}
	low := strings.ToLower(n)
	if _, ok := knownPlaySourceNames[low]; ok {
		return true
	}
	if low == "jl" {
		return true
	}
	if !strings.Contains(n, " ") && len(n) <= 16 {
		for _, suf := range []string{"m3u8", "player", "yun", "zy"} {
			if strings.HasSuffix(low, suf) {
				return true
			}
		}
	}
	return false
}

func hasHanRune(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
