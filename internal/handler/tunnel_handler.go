package handler

import (
	"yagp/internal/dto"
	"yagp/internal/errors"
	"yagp/internal/service"
	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
)

// TunnelHandler 隧道控制器
// 处理多跳隧道相关的 HTTP 请求
type TunnelHandler struct {
	tunnelService *service.TunnelService
}

// NewTunnelHandler 创建隧道控制器
func NewTunnelHandler(tunnelService *service.TunnelService) *TunnelHandler {
	return &TunnelHandler{tunnelService: tunnelService}
}

// Create 创建隧道
func (h *TunnelHandler) Create(c *gin.Context) {
	var req dto.CreateTunnelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	ctx := GetRequestContext(c)

	tunnel, err := h.tunnelService.CreateGroup(&req, ctx.Username, ctx.ClientIP, ctx.UserAgent)
	if err != nil {
		response.HandleError(c, err)
		return
	}

	response.Success(c, tunnel)
}

// Update 更新隧道
func (h *TunnelHandler) Update(c *gin.Context) {
	id, ok := resourceID(c, "隧道", 0)
	if !ok {
		return
	}

	var req dto.UpdateTunnelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	ctx := GetRequestContext(c)

	tunnel, err := h.tunnelService.UpdateGroup(id, &req, ctx.Username, ctx.ClientIP, ctx.UserAgent)
	if err != nil {
		response.HandleError(c, err)
		return
	}

	response.Success(c, tunnel)
}

// UpdateAllowlist 保存隧道出口 Relay 的来源 IP 白名单。
func (h *TunnelHandler) UpdateAllowlist(c *gin.Context) {
	id, ok := resourceID(c, "隧道", 1)
	if !ok {
		return
	}

	var req dto.UpdateTunnelAllowlistReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请提供白名单节点 ID 列表")
		return
	}

	ctx := GetRequestContext(c)
	tunnel, err := h.tunnelService.UpdateGroupAllowlist(c.Request.Context(), id, req.AllowlistNodeIDs, ctx.Username, ctx.ClientIP, ctx.UserAgent)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, tunnel)
}

// Delete 删除隧道
func (h *TunnelHandler) Delete(c *gin.Context) {
	runResourceAction(c, "隧道", "删除成功", h.tunnelService.DeleteGroup)
}

// GetByID 获取隧道详情
func (h *TunnelHandler) GetByID(c *gin.Context) {
	id, ok := resourceID(c, "隧道", 0)
	if !ok {
		return
	}

	tunnel, err := h.tunnelService.GetGroup(id)
	if err != nil {
		response.HandleError(c, err)
		return
	}

	response.Success(c, tunnel)
}

func (h *TunnelHandler) Metrics(c *gin.Context) {
	id, ok := resourceID(c, "隧道", 1)
	if !ok {
		return
	}
	metrics, err := h.tunnelService.Metrics(c.Request.Context(), id, c.Query("range"))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, metrics)
}

// List 获取隧道列表
func (h *TunnelHandler) List(c *gin.Context) {
	var req dto.TunnelListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	tunnels, total, err := h.tunnelService.ListGroups(&req)
	if err != nil {
		response.HandleError(c, err)
		return
	}

	response.SuccessPage(c, tunnels, total, req.Page, req.PageSize)
}

// Start 启动隧道
func (h *TunnelHandler) Start(c *gin.Context) {
	runResourceAction(c, "隧道", "启动成功", h.tunnelService.StartGroup)
}

// Stop 停止隧道
func (h *TunnelHandler) Stop(c *gin.Context) {
	runResourceAction(c, "隧道", "停止成功", h.tunnelService.StopGroup)
}

func (h *TunnelHandler) Test(c *gin.Context) {
	id, ok := resourceID(c, "隧道", 1)
	if !ok {
		return
	}
	result, err := h.tunnelService.Test(c.Request.Context(), id)
	if err != nil {
		if businessErr, ok := err.(*errors.BizError); ok && result != nil {
			c.JSON(businessErr.HTTPCode, response.Response{Code: businessErr.Code, Message: businessErr.Message, Data: result})
			return
		}
		response.HandleError(c, err)
		return
	}
	response.Success(c, result)
}
