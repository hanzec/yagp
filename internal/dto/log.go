package dto

// ==================== 操作日志相关 ====================

// LogListReq 日志列表请求
type LogListReq struct {
	PageQuery
	Username     string `form:"username"`      // 用户名筛选
	Action       string `form:"action"`        // 操作类型筛选
	ResourceType string `form:"resource_type"` // 资源类型筛选
}

// SetDefaults 设置默认值
func (r *LogListReq) SetDefaults() {
	if r.PageSize == 0 {
		r.PageSize = 20
	}
	r.PageQuery.SetDefaults()
}
