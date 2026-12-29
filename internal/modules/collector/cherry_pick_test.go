package collector

import (
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
)

func TestAutoMapCategories(t *testing.T) {
	local := []domain.Category{
		{ID: 1, Name: "电影", Slug: "movie"},
		{ID: 2, Name: "电视剧", Slug: "series"},
		{ID: 3, Name: "动漫", Slug: "anime"},
		{ID: 4, Name: "综艺", Slug: "variety"},
	}
	remote := []RemoteCategory{
		{TypeID: "6", TypeName: "动作片"},
		{TypeID: "13", TypeName: "国产剧"},
		{TypeID: "20", TypeName: "日韩动漫"},
		{TypeID: "25", TypeName: "大陆综艺"},
		{TypeID: "30", TypeName: "伦理片"},
	}
	mapped := AutoMapCategories(remote, local)
	if len(mapped) != 4 {
		t.Fatalf("expected 4 mapped (skipping 伦理片), got %d: %+v", len(mapped), mapped)
	}
	byTID := map[string]int64{}
	for _, m := range mapped {
		byTID[m.RemoteTypeID] = m.LocalCategoryID
	}
	if byTID["6"] != 1 || byTID["13"] != 2 || byTID["20"] != 3 || byTID["25"] != 4 {
		t.Fatalf("unexpected auto-map result: %+v", byTID)
	}
}
