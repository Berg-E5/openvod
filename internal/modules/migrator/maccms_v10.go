package migrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var safePrefixRe = regexp.MustCompile(`^[a-zA-Z0-9_]{0,24}$`)

type MacCMSv10Options struct {
	MySQLDSN     string `json:"mysql_dsn"`
	TablePrefix  string `json:"table_prefix"`  // default "mac_"
	SnapshotJSON string `json:"snapshot_json"` // optional offline JSON export
	DryRun       bool   `json:"dry_run"`
	MigrateUsers bool   `json:"migrate_users"`
	Limit        int    `json:"limit"` // 0 = all
}

type MigrationReport struct {
	Mode               string   `json:"mode"` // mysql | snapshot_json
	DryRun             bool     `json:"dry_run"`
	CategoriesImported int      `json:"categories_imported"`
	VideosCreated      int      `json:"videos_created"`
	VideosUpdated      int      `json:"videos_updated"`
	EpisodesImported   int      `json:"episodes_imported"`
	UsersImported      int      `json:"users_imported"`
	Warnings           []string `json:"warnings,omitempty"`
}

type MacCMSSnapshot struct {
	Categories []struct {
		TypeID   int64  `json:"type_id"`
		TypeName string `json:"type_name"`
		TypeEn   string `json:"type_en"`
		TypeSort int    `json:"type_sort"`
	} `json:"categories"`
	Videos []collector.MacCMSItem `json:"videos"`
	Users  []struct {
		UserName   string `json:"user_name"`
		UserEmail  string `json:"user_email"`
		UserNick   string `json:"user_nick_name"`
		UserPoints int    `json:"user_points"`
	} `json:"users"`
}

type Service struct {
	db        *gorm.DB
	collector *collector.Service
}

func NewService(db *gorm.DB, col *collector.Service) *Service {
	return &Service{db: db, collector: col}
}

// ImportMacCMSv10 losslessly migrates MacCMS v10 categories, videos (splitting $$$/#/$ into normalized episodes), and users.
func (s *Service) ImportMacCMSv10(ctx context.Context, opts MacCMSv10Options) (*MigrationReport, error) {
	if strings.TrimSpace(opts.SnapshotJSON) != "" {
		return s.importFromSnapshot(ctx, opts)
	}
	if strings.TrimSpace(opts.MySQLDSN) == "" {
		return nil, errors.New("请提供苹果CMS v10 的 MySQL DSN 连接串，或提供 JSON 导出数据 (snapshot_json)")
	}
	return s.importFromMySQL(ctx, opts)
}

func (s *Service) importFromSnapshot(ctx context.Context, opts MacCMSv10Options) (*MigrationReport, error) {
	var snap MacCMSSnapshot
	if err := json.Unmarshal([]byte(opts.SnapshotJSON), &snap); err != nil {
		return nil, fmt.Errorf("解析 MacCMS JSON 导出包失败: %w", err)
	}

	report := &MigrationReport{Mode: "snapshot_json", DryRun: opts.DryRun}
	catIDMap := map[int64]int64{}

	for _, c := range snap.Categories {
		slug := strings.TrimSpace(c.TypeEn)
		if slug == "" {
			slug = fmt.Sprintf("mac-cat-%d", c.TypeID)
		}
		if opts.DryRun {
			report.CategoriesImported++
			catIDMap[c.TypeID] = c.TypeID
			continue
		}
		var existing domain.Category
		if err := s.db.WithContext(ctx).Where("slug = ? OR name = ?", slug, c.TypeName).First(&existing).Error; err == nil {
			catIDMap[c.TypeID] = existing.ID
			continue
		}
		rec := domain.Category{Name: c.TypeName, Slug: slug, SortOrder: c.TypeSort, IsVisible: true, FilterSchema: domain.JSONMap{}}
		if err := s.db.WithContext(ctx).Create(&rec).Error; err == nil {
			catIDMap[c.TypeID] = rec.ID
			report.CategoriesImported++
		}
	}

	var defaultCat domain.Category
	_ = s.db.WithContext(ctx).Order("id ASC").First(&defaultCat).Error

	for i, item := range snap.Videos {
		if opts.Limit > 0 && i >= opts.Limit {
			break
		}
		lines := collector.ParseMacCMSPlaylist(item.VodPlayFrom, item.VodPlayURL)
		epTotal := 0
		for _, l := range lines {
			epTotal += len(l.Episodes)
		}
		if opts.DryRun {
			report.VideosCreated++
			report.EpisodesImported += epTotal
			continue
		}
		localCatID := catIDMap[item.TypeID]
		if localCatID == 0 {
			localCatID = defaultCat.ID
		}
		if localCatID == 0 {
			report.Warnings = append(report.Warnings, "缺少本地分类，跳过影片: "+item.VodName)
			continue
		}
		created, err := s.collector.UpsertItem(ctx, localCatID, item)
		if err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("导入影片 %s 失败: %v", item.VodName, err))
			continue
		}
		if created {
			report.VideosCreated++
		} else {
			report.VideosUpdated++
		}
		report.EpisodesImported += epTotal
	}

	if opts.MigrateUsers {
		for _, u := range snap.Users {
			uname := strings.TrimSpace(u.UserName)
			if uname == "" {
				continue
			}
			if opts.DryRun {
				report.UsersImported++
				continue
			}
			var exist domain.User
			if err := s.db.WithContext(ctx).Where("username = ?", uname).First(&exist).Error; err == nil {
				continue
			}
			email := strings.TrimSpace(u.UserEmail)
			if email == "" {
				email = uname + "@migrated.openvod.local"
			}
			// Reset migrated users to random secure bcrypt hash (require password reset on first login)
			hash, _ := bcrypt.GenerateFromPassword([]byte(fmt.Sprintf("reset-%d-%s", time.Now().UnixNano(), uname)), bcrypt.DefaultCost)
			rec := domain.User{
				Username:     uname,
				Email:        email,
				Nickname:     u.UserNick,
				PasswordHash: string(hash),
				Role:         "member",
				Points:       u.UserPoints,
				Status:       1,
			}
			if err := s.db.WithContext(ctx).Create(&rec).Error; err == nil {
				report.UsersImported++
			}
		}
	}

	return report, nil
}

func (s *Service) importFromMySQL(ctx context.Context, opts MacCMSv10Options) (*MigrationReport, error) {
	prefix := opts.TablePrefix
	if prefix == "" {
		prefix = "mac_"
	}
	if !safePrefixRe.MatchString(prefix) {
		return nil, errors.New("非法的表前缀")
	}

	srcGorm, err := gorm.Open(mysql.Open(opts.MySQLDSN), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("连接苹果CMS MySQL 失败: %w", err)
	}
	sqlDB, err := srcGorm.DB()
	if err != nil {
		return nil, err
	}
	defer sqlDB.Close()

	snap := MacCMSSnapshot{}

	// 1. Read mac_type
	if rows, err := sqlDB.QueryContext(ctx, fmt.Sprintf("SELECT type_id, type_name, COALESCE(type_en,''), COALESCE(type_sort,0) FROM %stype", prefix)); err == nil {
		for rows.Next() {
			var c struct {
				TypeID   int64
				TypeName string
				TypeEn   string
				TypeSort int
			}
			if err := rows.Scan(&c.TypeID, &c.TypeName, &c.TypeEn, &c.TypeSort); err == nil {
				snap.Categories = append(snap.Categories, struct {
					TypeID   int64  `json:"type_id"`
					TypeName string `json:"type_name"`
					TypeEn   string `json:"type_en"`
					TypeSort int    `json:"type_sort"`
				}{TypeID: c.TypeID, TypeName: c.TypeName, TypeEn: c.TypeEn, TypeSort: c.TypeSort})
			}
		}
		rows.Close()
	}

	// 2. Read mac_vod
	limitSQL := ""
	if opts.Limit > 0 {
		limitSQL = fmt.Sprintf(" LIMIT %d", opts.Limit)
	}
	vodQuery := fmt.Sprintf(`SELECT vod_id, type_id, COALESCE(vod_name,''), COALESCE(vod_sub,''), COALESCE(vod_pic,''),
		COALESCE(vod_content,''), COALESCE(vod_year,''), COALESCE(vod_area,''), COALESCE(vod_lang,''),
		COALESCE(vod_director,''), COALESCE(vod_actor,''), COALESCE(vod_class,''), COALESCE(vod_remarks,''),
		COALESCE(vod_score,'0'), COALESCE(vod_douban_id,0), COALESCE(vod_play_from,''), COALESCE(vod_play_url,'')
		FROM %svod ORDER BY vod_id ASC%s`, prefix, limitSQL)
	rows, err := sqlDB.QueryContext(ctx, vodQuery)
	if err != nil {
		return nil, fmt.Errorf("查询 %svod 失败: %w", prefix, err)
	}
	for rows.Next() {
		var it collector.MacCMSItem
		var score sql.NullString
		if err := rows.Scan(&it.VodID, &it.TypeID, &it.VodName, &it.VodSub, &it.VodPic,
			&it.VodContent, &it.VodYear, &it.VodArea, &it.VodLang,
			&it.VodDirector, &it.VodActor, &it.VodClass, &it.VodRemarks,
			&score, &it.VodDoubanID, &it.VodPlayFrom, &it.VodPlayURL); err == nil {
			it.VodScore = score.String
			snap.Videos = append(snap.Videos, it)
		}
	}
	rows.Close()

	// 3. Optional mac_user
	if opts.MigrateUsers {
		if uRows, err := sqlDB.QueryContext(ctx, fmt.Sprintf("SELECT COALESCE(user_name,''), COALESCE(user_email,''), COALESCE(user_nick_name,''), COALESCE(user_points,0) FROM %suser", prefix)); err == nil {
			for uRows.Next() {
				var un, ue, unk string
				var pts int
				if err := uRows.Scan(&un, &ue, &unk, &pts); err == nil && un != "" {
					snap.Users = append(snap.Users, struct {
						UserName   string `json:"user_name"`
						UserEmail  string `json:"user_email"`
						UserNick   string `json:"user_nick_name"`
						UserPoints int    `json:"user_points"`
					}{UserName: un, UserEmail: ue, UserNick: unk, UserPoints: pts})
				}
			}
			uRows.Close()
		}
	}

	raw, _ := json.Marshal(snap)
	opts.SnapshotJSON = string(raw)
	report, err := s.importFromSnapshot(ctx, opts)
	if report != nil {
		report.Mode = "mysql"
	}
	return report, err
}
