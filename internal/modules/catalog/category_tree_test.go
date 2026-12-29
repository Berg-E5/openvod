package catalog

import (
	"context"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupCategoryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.Category{}, &domain.Video{}, &domain.PlaySource{}, &domain.VideoEpisode{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestCategoryTreeBatchEditTransferAndParentListing(t *testing.T) {
	db := setupCategoryTestDB(t)
	svc := NewService(db)
	ctx := context.Background()

	parent := &domain.Category{Name: "电影", Slug: "movie", ModelType: "video", SortOrder: 1, IsVisible: true}
	if err := svc.CreateCategory(ctx, parent); err != nil {
		t.Fatalf("create parent: %v", err)
	}
	child1 := &domain.Category{ParentID: parent.ID, Name: "科幻片", Slug: "scifi", ModelType: "video", SortOrder: 1, IsVisible: true}
	child2 := &domain.Category{ParentID: parent.ID, Name: "动作片", Slug: "action", ModelType: "video", SortOrder: 2, IsVisible: true}
	if err := svc.CreateCategory(ctx, child1); err != nil {
		t.Fatalf("create child1: %v", err)
	}
	if err := svc.CreateCategory(ctx, child2); err != nil {
		t.Fatalf("create child2: %v", err)
	}

	// Deleting parent while children exist must fail
	if err := svc.DeleteCategory(ctx, parent.ID); err == nil {
		t.Fatalf("expected error deleting parent with children")
	}

	// Seed 1 video in child1 and 1 in parent
	v1 := &domain.Video{CategoryID: child1.ID, Slug: "dune-2", Title: "沙丘2", Status: domain.VideoStatusPublished}
	v2 := &domain.Video{CategoryID: parent.ID, Slug: "oppenheimer", Title: "奥本海默", Status: domain.VideoStatusPublished}
	_ = svc.CreateVideo(ctx, v1)
	_ = svc.CreateVideo(ctx, v2)

	// Tree count should aggregate child counts into parent
	tree, err := svc.ListCategoryTree(ctx, "video")
	if err != nil || len(tree) != 1 {
		t.Fatalf("expected 1 root node, got %d err=%v", len(tree), err)
	}
	if tree[0].ItemCount != 2 || len(tree[0].Children) != 2 || tree[0].Children[0].ItemCount != 1 {
		t.Fatalf("unexpected tree counts: parent=%d kids=%d child1=%d", tree[0].ItemCount, len(tree[0].Children), tree[0].Children[0].ItemCount)
	}

	// Querying parent category slug must include child category videos
	res, err := svc.ListVideos(ctx, VideoQuery{CategorySlug: "movie", Page: 1, PageSize: 20})
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("expected parent category query to return 2 videos, got %d err=%v", len(res.Items), err)
	}

	// Batch inline update
	updatedCnt, err := svc.BatchUpdateCategories(ctx, []CategoryInlinePatch{
		{ID: child1.ID, SortOrder: 10, Name: "科幻大片", Slug: "scifi", IsVisible: true, TplList: "pages/category.html"},
	})
	if err != nil || updatedCnt != 1 {
		t.Fatalf("batch update failed: cnt=%d err=%v", updatedCnt, err)
	}
	var refreshed domain.Category
	_ = db.First(&refreshed, child1.ID).Error
	if refreshed.Name != "科幻大片" || refreshed.SortOrder != 10 || refreshed.TplList != "pages/category.html" {
		t.Fatalf("inline patch not persisted: %+v", refreshed)
	}

	// Transfer videos from child1 -> child2
	moved, err := svc.TransferCategoryData(ctx, []int64{child1.ID}, child2.ID)
	if err != nil || moved != 1 {
		t.Fatalf("transfer failed: moved=%d err=%v", moved, err)
	}
	var v1After domain.Video
	_ = db.First(&v1After, v1.ID).Error
	if v1After.CategoryID != child2.ID {
		t.Fatalf("expected v1 moved to child2 (%d), got %d", child2.ID, v1After.CategoryID)
	}

	// Batch visibility toggle
	affected, err := svc.SetCategoriesStatus(ctx, []int64{child1.ID}, false)
	if err != nil || affected != 1 {
		t.Fatalf("set status failed: affected=%d err=%v", affected, err)
	}
	kids, _ := svc.ListChildCategories(ctx, parent.ID)
	if len(kids) != 1 || kids[0].ID != child2.ID {
		t.Fatalf("expected only 1 visible child (child2), got %+v", kids)
	}
}
