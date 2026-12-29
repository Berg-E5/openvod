package catalog

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- Independent Actor Profile Entity + Credit Fallback (MacCMS mac_actor Design) ---

type ActorQuery struct {
	Keyword    string
	Region     string
	Profession string
	Letter     string
	Limit      int
}

type ActorCard struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Profession string `json:"profession"`
	Region     string `json:"region"`
	Letter     string `json:"letter"`
	AvatarURL  string `json:"avatar_url"`
	VideoCount int    `json:"video_count"`
	SampleWork string `json:"sample_work"`
	HasProfile bool   `json:"has_profile"`
}

type RichActorDetailView struct {
	Name          string         `json:"name"`
	Profile       *domain.Actor  `json:"profile,omitempty"`
	DirectedWorks []domain.Video `json:"directed_works"`
	StarredWorks  []domain.Video `json:"starred_works"`
	TotalWorks    int            `json:"total_works"`
}

func (s *Service) AdminListActors(ctx context.Context, kw string, limit int) ([]domain.Actor, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	tx := s.db.WithContext(ctx).Model(&domain.Actor{})
	if q := strings.TrimSpace(kw); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("name LIKE ? OR english_name LIKE ? OR region LIKE ?", like, like, like)
	}
	var items []domain.Actor
	err := tx.Order("hits DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) UpsertActor(ctx context.Context, a *domain.Actor) (*domain.Actor, error) {
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		return nil, errors.New("明星姓名不能为空")
	}
	if strings.TrimSpace(a.Profession) == "" {
		a.Profession = "演员"
	}
	if strings.TrimSpace(a.Letter) == "" {
		a.Letter = ComputeLetter(a.Name)
	} else {
		a.Letter = strings.ToUpper(strings.TrimSpace(a.Letter))
	}

	var existing domain.Actor
	if err := s.db.WithContext(ctx).Where("name = ?", a.Name).First(&existing).Error; err == nil {
		if a.EnglishName != "" {
			existing.EnglishName = a.EnglishName
		}
		if a.Letter != "" {
			existing.Letter = a.Letter
		}
		if a.Gender != "" {
			existing.Gender = a.Gender
		}
		if a.Region != "" {
			existing.Region = a.Region
		}
		if a.Profession != "" {
			existing.Profession = a.Profession
		}
		if a.AvatarURL != "" {
			existing.AvatarURL = a.AvatarURL
		}
		if a.Birthday != "" {
			existing.Birthday = a.Birthday
		}
		if a.Biography != "" {
			existing.Biography = a.Biography
		}
		if a.TMDBPersonID > 0 {
			existing.TMDBPersonID = a.TMDBPersonID
		}
		if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
			return nil, err
		}
		return &existing, nil
	}
	if err := s.db.WithContext(ctx).Create(a).Error; err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Service) DeleteActor(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.Actor{}, id).Error
}

func (s *Service) FavoriteActor(ctx context.Context, name string) (int64, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return 0, errors.New("actor name required")
	}
	var a domain.Actor
	if err := s.db.WithContext(ctx).Where("name = ?", n).First(&a).Error; err == gorm.ErrRecordNotFound {
		a = domain.Actor{Name: n, Letter: ComputeLetter(n), Profession: "演员", FavoritesCount: 1}
		if err := s.db.WithContext(ctx).Create(&a).Error; err != nil {
			return 0, err
		}
		return a.FavoritesCount, nil
	}
	_ = s.db.WithContext(ctx).Model(&a).Update("favorites_count", gorm.Expr("favorites_count + 1")).Error
	return a.FavoritesCount + 1, nil
}

// QueryActorCards merges curated Actor profiles with auto-discovered video credits, supporting region/profession/letter/keyword filters.
func (s *Service) QueryActorCards(ctx context.Context, q ActorQuery) ([]ActorCard, error) {
	if q.Limit <= 0 || q.Limit > 120 {
		q.Limit = 60
	}
	var profiles []domain.Actor
	_ = s.db.WithContext(ctx).Order("hits DESC, id DESC").Limit(500).Find(&profiles).Error
	profMap := make(map[string]domain.Actor, len(profiles))
	for _, p := range profiles {
		profMap[p.Name] = p
	}

	summaries, _ := s.ListActors(ctx, "", 300)
	cardMap := map[string]*ActorCard{}

	for _, p := range profiles {
		cardMap[p.Name] = &ActorCard{
			ID:         p.ID,
			Name:       p.Name,
			Profession: p.Profession,
			Region:     p.Region,
			Letter:     p.Letter,
			AvatarURL:  p.AvatarURL,
			HasProfile: true,
		}
	}
	for _, sm := range summaries {
		if existing, ok := cardMap[sm.Name]; ok {
			existing.VideoCount = sm.VideoCount
			existing.SampleWork = sm.SampleWork
			if existing.AvatarURL == "" {
				existing.AvatarURL = sm.CoverURL
			}
		} else {
			cardMap[sm.Name] = &ActorCard{
				Name:       sm.Name,
				Profession: sm.Role,
				Letter:     ComputeLetter(sm.Name),
				AvatarURL:  sm.CoverURL,
				VideoCount: sm.VideoCount,
				SampleWork: sm.SampleWork,
			}
		}
	}

	kw := strings.ToLower(strings.TrimSpace(q.Keyword))
	reg := strings.TrimSpace(q.Region)
	prof := strings.TrimSpace(q.Profession)
	let := strings.ToUpper(strings.TrimSpace(q.Letter))

	out := make([]ActorCard, 0, len(cardMap))
	for _, c := range cardMap {
		if kw != "" && !strings.Contains(strings.ToLower(c.Name), kw) {
			continue
		}
		if reg != "" && !strings.Contains(c.Region, reg) {
			continue
		}
		if prof != "" && !strings.Contains(c.Profession, prof) {
			continue
		}
		if let != "" && strings.ToUpper(c.Letter) != let {
			continue
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HasProfile != out[j].HasProfile {
			return out[i].HasProfile
		}
		if out[i].VideoCount != out[j].VideoCount {
			return out[i].VideoCount > out[j].VideoCount
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

// GetRichActorDetail returns full Actor profile (if curated) + directed & starred filmography.
func (s *Service) GetRichActorDetail(ctx context.Context, rawName string) (*RichActorDetailView, error) {
	base, err := s.GetActorDetail(ctx, rawName)
	if err != nil {
		return nil, err
	}
	var prof domain.Actor
	var profPtr *domain.Actor
	if err := s.db.WithContext(ctx).Where("name = ?", base.Name).First(&prof).Error; err == nil {
		_ = s.db.WithContext(ctx).Model(&prof).Update("hits", gorm.Expr("hits + 1")).Error
		prof.Hits++
		profPtr = &prof
	}
	return &RichActorDetailView{
		Name:          base.Name,
		Profile:       profPtr,
		DirectedWorks: base.DirectedWorks,
		StarredWorks:  base.StarredWorks,
		TotalWorks:    base.TotalWorks,
	}, nil
}
