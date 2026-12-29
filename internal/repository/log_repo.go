package repository

import (
	"yagp/internal/model"

	"gorm.io/gorm"
)

// OperationLogRepository 操作日志仓库
type OperationLogRepository struct {
	*BaseRepository
}

// NewOperationLogRepository 创建操作日志仓库
func NewOperationLogRepository(db *gorm.DB) *OperationLogRepository {
	return &OperationLogRepository{
		BaseRepository: NewBaseRepository(db),
	}
}

// Create 创建操作日志
func (r *OperationLogRepository) Create(log *model.OperationLog) error {
	return r.DB.Create(log).Error
}

// List 查询操作日志列表
func (r *OperationLogRepository) List(opt *QueryOption) ([]model.OperationLog, int64, error) {
	return listPage[model.OperationLog](r.DB.Model(&model.OperationLog{}), opt)
}
