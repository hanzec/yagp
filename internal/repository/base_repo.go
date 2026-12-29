package repository

import (
	"gorm.io/gorm"
)

// BaseRepository 基础仓库
type BaseRepository struct {
	DB *gorm.DB
}

// NewBaseRepository 创建基础仓库
func NewBaseRepository(db *gorm.DB) *BaseRepository {
	return &BaseRepository{DB: db}
}

// Pagination 分页参数
type Pagination struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// GetOffset 获取偏移量
func (p *Pagination) GetOffset() int {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PageSize <= 0 {
		p.PageSize = 10
	}
	if p.PageSize > 100 {
		p.PageSize = 100
	}
	return (p.Page - 1) * p.PageSize
}

// QueryOption 查询选项
type QueryOption struct {
	Conditions map[string]any // 条件过滤
	Pagination *Pagination    // 分页
}

func NewPageQuery(page, pageSize int) *QueryOption {
	return &QueryOption{
		Conditions: make(map[string]any),
		Pagination: &Pagination{Page: page, PageSize: pageSize},
	}
}

func listPage[T any](db *gorm.DB, opt *QueryOption) ([]T, int64, error) {
	if opt != nil {
		for key, value := range opt.Conditions {
			if args, ok := value.([]any); ok {
				db = db.Where(key, args...)
			} else {
				db = db.Where(key, value)
			}
		}
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if opt != nil && opt.Pagination != nil {
		p := opt.Pagination
		db = db.Offset(p.GetOffset()).Limit(p.PageSize)
	}
	// Batch inserts can give rows on different pages the same creation time.
	var rows []T
	if err := db.Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// UpdateField 更新单个字段
func (r *BaseRepository) UpdateField(model any, id uint, column string, value any) error {
	return r.DB.Model(model).Where("id = ?", id).Update(column, value).Error
}

// UpdateFields 更新多个字段
func (r *BaseRepository) UpdateFields(model any, id uint, values map[string]any) error {
	return r.DB.Model(model).Where("id = ?", id).Updates(values).Error
}
