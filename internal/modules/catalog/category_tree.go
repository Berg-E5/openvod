package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// CategoryNode represents a MacCMS-style 2-level category tree node enriched with live item counts.
type CategoryNode struct {
	domain.Category
	ItemCount int64          `json:"item_count"`
	Children  []CategoryNode `json:"children"`
}

// ListCategoryTree returns a 2-level parent -> children hierarchy with accurate item counts per category.
func (s *Service) ListCategoryTree(ctx context.Context, modelType string) ([]CategoryNode, error) {
	tx := s.db.WithContext(ctx).Model(&domain.Category{})
	if mt := strings.TrimSpace(modelType); mt != "" {
		tx = tx.Where("model_type = ?", mt)
	}
	var all []domain.Category
	if err := tx.Order("parent_id ASC, sort_order ASC, id ASC").Find(&all).Error; err != nil {
		return nil, err
	}

	// Count videos grouped by category_id in a single SQL query
	type countRow struct {
		CategoryID int64
		Cnt        int64
	}
	var rows []countRow
	_ = s.db.WithContext(ctx).Model(&domain.Video{}).
		Select("category_id, COUNT(*) as cnt").
		Group("category_id").
		Scan(&rows).Error
	vidCounts := make(map[int64]int64, len(rows))
	for _, r := range rows {
		vidCounts[r.CategoryID] = r.Cnt
	}

	childrenByParent := map[int64][]CategoryNode{}
	var roots []CategoryNode
	for _, c := range all {
		if c.ModelType == "" {
			c.ModelType = "video"
		}
		node := CategoryNode{
			Category:  c,
			ItemCount: vidCounts[c.ID],
			Children:  []CategoryNode{},
		}
		if c.ParentID == 0 {
			roots = append(roots, node)
		} else {
			childrenByParent[c.ParentID] = append(childrenByParent[c.ParentID], node)
		}
	}

	for i := range roots {
		kids := childrenByParent[roots[i].ID]
		if kids != nil {
			roots[i].Children = kids
			for _, k := range kids {
				roots[i].ItemCount += k.ItemCount
			}
		}
	}
	return roots, nil
}

// ListChildCategories returns visible child categories under a parent category (for SSR sub-category filter row).
func (s *Service) ListChildCategories(ctx context.Context, parentID int64) ([]domain.Category, error) {
	var kids []domain.Category
	err := s.db.WithContext(ctx).
		Where("parent_id = ? AND is_visible = ?", parentID, true).
		Order("sort_order ASC, id ASC").
		Find(&kids).Error
	return kids, err
}

// CategoryInlinePatch supports MacCMS-style table inline batch editing (sort, name, slug, visible, templates).
type CategoryInlinePatch struct {
	ID        int64  `json:"id"`
	SortOrder int    `json:"sort_order"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	IsVisible bool   `json:"is_visible"`
	TplList   string `json:"tpl_list"`
	TplDetail string `json:"tpl_detail"`
	TplPlay   string `json:"tpl_play"`
}

func (s *Service) BatchUpdateCategories(ctx context.Context, items []CategoryInlinePatch) (int, error) {
	if len(items) == 0 {
		return 0, errors.New("没有需要保存的分类变更")
	}
	updated := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			if it.ID <= 0 || strings.TrimSpace(it.Name) == "" {
				continue
			}
			updates := map[string]any{
				"sort_order": it.SortOrder,
				"name":       strings.TrimSpace(it.Name),
				"is_visible": it.IsVisible,
				"tpl_list":   strings.TrimSpace(it.TplList),
				"tpl_detail": strings.TrimSpace(it.TplDetail),
				"tpl_play":   strings.TrimSpace(it.TplPlay),
			}
			if sl := strings.TrimSpace(it.Slug); sl != "" {
				updates["slug"] = sl
			}
			if err := tx.Model(&domain.Category{}).Where("id = ?", it.ID).Updates(updates).Error; err != nil {
				return err
			}
			updated++
		}
		return nil
	})
	return updated, err
}

// TransferCategoryData moves all videos from fromIDs into targetID (MacCMS type/move).
func (s *Service) TransferCategoryData(ctx context.Context, fromIDs []int64, targetID int64) (int64, error) {
	if len(fromIDs) == 0 || targetID <= 0 {
		return 0, errors.New("请选择来源分类与目标分类")
	}
	var target domain.Category
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return 0, errors.New("目标分类不存在")
	}
	cleanFrom := make([]int64, 0, len(fromIDs))
	for _, id := range fromIDs {
		if id > 0 && id != targetID {
			cleanFrom = append(cleanFrom, id)
		}
	}
	if len(cleanFrom) == 0 {
		return 0, errors.New("来源分类不能与目标分类相同")
	}
	res := s.db.WithContext(ctx).Model(&domain.Video{}).
		Where("category_id IN ?", cleanFrom).
		Update("category_id", targetID)
	return res.RowsAffected, res.Error
}

func (s *Service) SetCategoriesStatus(ctx context.Context, ids []int64, visible bool) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("请选择要操作的分类")
	}
	res := s.db.WithContext(ctx).Model(&domain.Category{}).Where("id IN ?", ids).Update("is_visible", visible)
	return res.RowsAffected, res.Error
}

// expandCategoryIDs returns [catID, child1, child2...] so browsing a parent category shows all child videos too.
func (s *Service) expandCategoryIDs(ctx context.Context, catID int64) []int64 {
	ids := []int64{catID}
	var kids []domain.Category
	if err := s.db.WithContext(ctx).Select("id").Where("parent_id = ?", catID).Find(&kids).Error; err == nil {
		for _, k := range kids {
			ids = append(ids, k.ID)
		}
	}
	return ids
}

func (s *Service) ensureNoChildrenBeforeDelete(ctx context.Context, id int64) error {
	var childCount int64
	if err := s.db.WithContext(ctx).Model(&domain.Category{}).Where("parent_id = ?", id).Count(&childCount).Error; err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("该分类下仍有 %d 个子分类，请先删除或移动子分类", childCount)
	}
	return nil
}
