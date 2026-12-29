package seo

import (
	"strings"
	"testing"
)

func TestRenderSEOTemplateVariables(t *testing.T) {
	tpl := DefaultSEOTemplates()
	meta := BuildPageMeta(tpl.DetailTitle, tpl.DetailKeywords, tpl.DetailDescription, "https://img.test/p.jpg", map[string]string{
		"site_name": "OpenVOD 影院",
		"title":     "星际穿越",
		"remarks":   "4K HDR",
		"year":      "2014",
		"region":    "美国",
		"category":  "电影",
		"actors":    "马修·麦康纳,安妮·海瑟薇",
		"directors": "克里斯托弗·诺兰",
		"synopsis":  "穿越虫洞寻找人类新家园。",
	})
	if !strings.Contains(meta.Title, "星际穿越在线观看_4K HDR_2014_美国 - OpenVOD 影院") {
		t.Fatalf("unexpected title: %q", meta.Title)
	}
	if !strings.Contains(meta.Keywords, "马修·麦康纳") {
		t.Fatalf("unexpected keywords: %q", meta.Keywords)
	}
	if !strings.Contains(meta.Description, "克里斯托弗·诺兰") {
		t.Fatalf("unexpected desc: %q", meta.Description)
	}
}
