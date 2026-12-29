package handler

import (
	"net/http"

	"yagp/internal/dto"
	"yagp/internal/errors"
	"yagp/internal/model"
	"yagp/internal/service"
	"yagp/internal/utils"
	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RuleHandler 规则控制器
// 处理规则相关的 HTTP 请求
type RuleHandler struct {
	ruleService *service.RuleService
}

// NewRuleHandler 创建规则控制器
func NewRuleHandler(ruleService *service.RuleService) *RuleHandler {
	return &RuleHandler{ruleService: ruleService}
}

// Create 创建规则
func (h *RuleHandler) Create(c *gin.Context) {
	if rule, ok := saveResource(c, h.ruleService.Create); ok {
		response.Success(c, rule)
	}
}

// Update 更新规则
func (h *RuleHandler) Update(c *gin.Context) {
	if rule, ok := updateResource(c, "规则", h.ruleService.Update); ok {
		response.Success(c, rule)
	}
}

// Delete 删除规则
func (h *RuleHandler) Delete(c *gin.Context) {
	runResourceAction(c, "规则", "删除成功", h.ruleService.Delete)
}

// GetByID 获取规则详情
func (h *RuleHandler) GetByID(c *gin.Context) {
	if rule, ok := loadResource(c, "规则", h.ruleService.GetByID); ok {
		response.Success(c, rule)
	}
}

// List 获取规则列表
func (h *RuleHandler) List(c *gin.Context) {
	var req dto.RuleListReq
	if rows, total, ok := loadPage(c, &req, h.ruleService.List); ok {
		response.SuccessPage(c, rows, total, req.Page, req.PageSize)
	}
}

// Start 启动规则
func (h *RuleHandler) Start(c *gin.Context) {
	runResourceAction(c, "规则", "启动成功", h.ruleService.Start)
}

// Stop 停止规则
func (h *RuleHandler) Stop(c *gin.Context) {
	runResourceAction(c, "规则", "停止成功", h.ruleService.Stop)
}

type listenerCheckResult struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// CheckListener probes the binding saved for this entrance on its node.
func (h *RuleHandler) CheckListener(c *gin.Context) {
	id, ok := resourceID(c, "入口", 1)
	if !ok {
		return
	}
	rule, err := h.ruleService.GetByID(id)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	if rule.Node == nil {
		response.BadRequest(c, "入口没有独立的监听节点")
		return
	}
	if rule.Status == model.RuleStatusRunning {
		response.Error(c, http.StatusConflict, response.CodeBadRequest, "入口已在运行，请停止后再检查监听地址")
		return
	}
	if rule.Node.Status == model.NodeStatusOffline {
		response.HandleError(c, errors.ErrNodeOffline)
		return
	}

	reply, err := utils.GetGostClient(rule.Node).CheckListener(c.Request.Context(), rule.Protocol.ListenerNetwork(), rule.ListenIP, uint32(rule.ListenPort))
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			response.Error(c, http.StatusNotImplemented, response.CodeInternalError, "请升级节点的 yagp-daemon 后再检查监听地址")
			return
		}
		nodeOperationError(c, err)
		return
	}
	response.Success(c, listenerCheckResult{Available: reply.GetAvailable(), Reason: reply.GetReason()})
}
