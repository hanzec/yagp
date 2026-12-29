package handler

import (
	"yagp/internal/dto"
	"yagp/internal/service"
	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
)

// LogHandler 日志控制器
// 处理操作日志相关的 HTTP 请求
type LogHandler struct {
	logService *service.LogService
}

// NewLogHandler 创建日志控制器
func NewLogHandler(logService *service.LogService) *LogHandler {
	return &LogHandler{logService: logService}
}

// List 获取日志列表
func (h *LogHandler) List(c *gin.Context) {
	var req dto.LogListReq
	if rows, total, ok := loadPage(c, &req, h.logService.List); ok {
		response.SuccessPage(c, rows, total, req.Page, req.PageSize)
	}
}
