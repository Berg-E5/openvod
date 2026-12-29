package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSourceOpsFilterFromConnectivityAndDataOpt(t *testing.T) {
	// 1. filterPlaySourcesByCode
	item := MacCMSItem{
		VodName:     "沙丘2",
		VodYear:     "2024",
		VodPlayFrom: "feifanm3u8$$$wolongm3u8$$$badline",
		VodPlayURL:  "HD$https://a.com/1.m3u8$$$HD$https://b.com/1.m3u8$$$HD$https://c.com/1.m3u8",
	}
	filterPlaySourcesByCode(&item, "feifanm3u8, wolongm3u8")
	if item.VodPlayFrom != "feifanm3u8$$$wolongm3u8" {
		t.Fatalf("expected filtered play_from, got %q", item.VodPlayFrom)
	}

	// 2. TestSourceConnectivity with JSON & XML mock endpoints
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fmt") == "xml" {
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><rss><class><ty id="1">电影</ty><ty id="2">连续剧</ty></class></rss>`))
			return
		}
		_, _ = w.Write([]byte(`{"code":1,"class":[{"type_id":1,"type_name":"动作片"},{"type_id":2,"type_name":"科幻片"}]}`))
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_ = db.AutoMigrate(&domain.Category{}, &domain.Video{}, &domain.PlaySource{}, &domain.VideoEpisode{}, &domain.VideoDownload{}, &domain.SystemSetting{})

	svc := NewService(db)
	svc.SetHTTPClient(srv.Client())
	ctx := context.Background()

	resJSON, err := svc.TestSourceConnectivity(ctx, srv.URL, "")
	if err != nil || !resJSON.OK || resJSON.Protocol != "maccms_json" || resJSON.CategoryCount != 2 {
		t.Fatalf("json connectivity failed: %+v err=%v", resJSON, err)
	}
	resXML, err := svc.TestSourceConnectivity(ctx, srv.URL, "fmt=xml")
	if err != nil || !resXML.OK || resXML.Protocol != "maccms_xml" || resXML.CategoryCount != 2 {
		t.Fatalf("xml connectivity failed: %+v err=%v", resXML, err)
	}

	// 3. DataOpt=2 (update only) skips new item; DataOpt=1 (add only) skips existing item
	rUpdateOnly := DefaultCollectRules()
	rUpdateOnly.DataOpt = 2
	created, skipped, err := svc.UpsertItemWithRules(ctx, 1, item, rUpdateOnly)
	if err != nil || created || !skipped {
		t.Fatalf("expected DataOpt=2 to skip new video, got created=%v skipped=%v err=%v", created, skipped, err)
	}

	rAddOnly := DefaultCollectRules()
	rAddOnly.DataOpt = 1
	created, skipped, err = svc.UpsertItemWithRules(ctx, 1, item, rAddOnly)
	if err != nil || !created || skipped {
		t.Fatalf("expected DataOpt=1 to create new video, got created=%v skipped=%v err=%v", created, skipped, err)
	}
	created2, skipped2, err := svc.UpsertItemWithRules(ctx, 1, item, rAddOnly)
	if err != nil || created2 || !skipped2 {
		t.Fatalf("expected DataOpt=1 to skip existing video on second pass, got created=%v skipped=%v err=%v", created2, skipped2, err)
	}
}
