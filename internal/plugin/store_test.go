package plugin

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
)

func TestStoreInstallTVBoxAndUninstall(t *testing.T) {
	pluginsDir := t.TempDir()
	storeDir := filepath.Join("..", "..", "store")

	mgr := NewManager(pluginsDir, nil, nil)
	mgr.SetStoreDir(storeDir)
	mgr.SetHostBridges(HostBridges{
		ListCategories: func(_ context.Context) ([]map[string]any, error) {
			return []map[string]any{{"id": int64(1), "name": "电影"}}, nil
		},
		ListVideos: func(_ context.Context, _ map[string]any) (map[string]any, error) {
			return map[string]any{
				"items": []map[string]any{
					{"id": int64(42), "title": "星际穿越", "category_id": int64(1), "category_name": "电影", "slug": "interstellar", "remarks": "4K HDR"},
				},
				"total":       int64(1),
				"total_pages": int64(1),
			}, nil
		},
		GetVideoDetail: func(_ context.Context, id int64) (map[string]any, error) {
			return map[string]any{
				"video": map[string]any{"id": id, "title": "星际穿越", "category_id": int64(1), "category_name": "电影", "slug": "interstellar", "synopsis": "穿越虫洞"},
				"play_lines": []map[string]any{
					{
						"source":   map[string]any{"code": "self_hls", "name": "自建高速"},
						"episodes": []map[string]any{{"title": "正片", "play_url": "https://cdn.example.com/1/master.m3u8"}},
					},
				},
			}, nil
		},
	})

	apps, err := mgr.ListStoreApps()
	if err != nil {
		t.Fatalf("ListStoreApps failed: %v", err)
	}
	if len(apps) < 4 {
		t.Fatalf("expected >=4 official store apps, got %d", len(apps))
	}

	manifest, err := mgr.InstallFromStore(context.Background(), "tvbox-source")
	if err != nil {
		t.Fatalf("InstallFromStore tvbox-source failed: %v", err)
	}
	if manifest.ID != "tvbox-source" {
		t.Fatalf("unexpected manifest id: %s", manifest.ID)
	}

	resp, err := mgr.InvokeRoute(context.Background(), "tvbox-source", true, RouteRequest{
		Method: http.MethodGet,
		Path:   "/vod",
		Query:  map[string]string{"ac": "detail", "ids": "42"},
	})
	if err != nil {
		t.Fatalf("InvokeRoute tvbox detail failed: %v", err)
	}
	bodyMap, ok := resp.Body.(map[string]any)
	if !ok {
		t.Fatalf("expected map response, got %T", resp.Body)
	}
	listAny, _ := bodyMap["list"].([]any)
	if len(listAny) != 1 {
		t.Fatalf("expected 1 vod item, got %d", len(listAny))
	}
	item := listAny[0].(map[string]any)
	if item["vod_play_from"] != "self_hls" {
		t.Fatalf("expected vod_play_from=self_hls, got %v", item["vod_play_from"])
	}
	if item["vod_play_url"] != "正片$https://cdn.example.com/1/master.m3u8" {
		t.Fatalf("unexpected vod_play_url: %v", item["vod_play_url"])
	}

	cfgResp, err := mgr.InvokeRoute(context.Background(), "tvbox-source", true, RouteRequest{
		Method:   http.MethodGet,
		Path:     "/config.json",
		BaseURL:  "https://lumavod.com",
		SiteName: "光影点播",
		Query:    map[string]string{},
	})
	if err != nil {
		t.Fatalf("InvokeRoute tvbox config.json failed: %v", err)
	}
	cfgMap, ok := cfgResp.Body.(map[string]any)
	if !ok {
		t.Fatalf("expected config map, got %T", cfgResp.Body)
	}
	sites, _ := cfgMap["sites"].([]any)
	if len(sites) != 1 {
		t.Fatalf("expected 1 site in tvbox config.json, got %d", len(sites))
	}
	site0 := sites[0].(map[string]any)
	if site0["api"] != "https://lumavod.com/ext/tvbox-source/vod" || site0["name"] != "光影点播" {
		t.Fatalf("unexpected tvbox config site: %+v", site0)
	}

	depotResp, err := mgr.InvokeRoute(context.Background(), "tvbox-source", true, RouteRequest{
		Method:   http.MethodGet,
		Path:     "/depot.json",
		BaseURL:  "https://lumavod.com",
		SiteName: "光影点播",
		Query:    map[string]string{},
	})
	if err != nil {
		t.Fatalf("InvokeRoute tvbox depot.json failed: %v", err)
	}
	depotMap := depotResp.Body.(map[string]any)
	urls, _ := depotMap["urls"].([]any)
	if len(urls) != 1 || urls[0].(map[string]any)["url"] != "https://lumavod.com/ext/tvbox-source/config.json" {
		t.Fatalf("unexpected depot.json output: %+v", depotMap)
	}

	if err := mgr.UninstallPlugin(context.Background(), "tvbox-source"); err != nil {
		t.Fatalf("UninstallPlugin failed: %v", err)
	}
	if _, err := mgr.InvokeRoute(context.Background(), "tvbox-source", true, RouteRequest{Method: "GET", Path: "/vod"}); err == nil {
		t.Fatal("expected error invoking uninstalled plugin")
	}
}
