package repository

import (
	"yagp/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// SystemConfigRepository 系统配置仓库
type SystemConfigRepository struct {
	db *gorm.DB
}

// NewSystemConfigRepository 创建系统配置仓库
func NewSystemConfigRepository(db *gorm.DB) *SystemConfigRepository {
	return &SystemConfigRepository{db: db}
}

const systemConfigID = 1

// Get reads the requested columns, seeding the same singleton on startup and first use.
func (r *SystemConfigRepository) Get(columns ...string) (*model.SystemConfig, error) {
	query := r.db
	if len(columns) > 0 {
		query = query.Select(columns)
	}
	var cfg model.SystemConfig
	result := query.Find(&cfg, systemConfigID)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		cfg = model.SystemConfig{ID: systemConfigID, Copyright: "https://github.com/code-gopher/gostPanel"}
		if err := r.db.Create(&cfg).Error; err != nil {
			return nil, err
		}
	}
	return &cfg, nil
}

// Update 更新系统配置
func (r *SystemConfigRepository) Update(config *model.SystemConfig, omitFields ...string) error {
	config.ID = systemConfigID
	// 保存语句包含通知凭据，不记录 SQL 参数。
	return r.db.Session(&gorm.Session{Logger: logger.Discard}).Omit(omitFields...).Save(config).Error
}
