package repository

import "gorm.io/gorm"

// BaseRepository 基础仓库
type BaseRepository struct {
	DB *gorm.DB
}

// NewBaseRepository 创建基础仓库
func NewBaseRepository(db *gorm.DB) *BaseRepository {
	return &BaseRepository{DB: db}
}

// PageQuery 接收已经由列表请求校验并补齐默认值的分页参数。
type PageQuery struct {
	page, pageSize int
	filters        []pageFilter
}

type pageFilter struct {
	query string
	args  []any
}

func NewPageQuery(page, pageSize int) *PageQuery {
	return &PageQuery{page: page, pageSize: pageSize}
}

func (q *PageQuery) Where(query string, args ...any) *PageQuery {
	q.filters = append(q.filters, pageFilter{query, args})
	return q
}

func listPage[T any](db *gorm.DB, q *PageQuery) ([]T, int64, error) {
	for _, filter := range q.filters {
		db = db.Where(filter.query, filter.args...)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	// 先比较页码，避免超大页码在计算偏移量时溢出。
	if total == 0 || q.pageSize == 0 || int64(q.page-1) > (total-1)/int64(q.pageSize) {
		return []T{}, total, nil
	}
	db = db.Offset((q.page - 1) * q.pageSize).Limit(q.pageSize)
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
