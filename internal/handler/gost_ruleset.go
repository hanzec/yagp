package handler

import (
	"errors"

	"yagp/internal/model"
	"yagp/internal/service"
	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GostRulesetHandler struct {
	service *service.GostRulesetService
}

func NewGostRulesetHandler(service *service.GostRulesetService) *GostRulesetHandler {
	return &GostRulesetHandler{service: service}
}

func (h *GostRulesetHandler) Get(c *gin.Context) {
	ruleset, err := h.service.Get(c.Request.Context())
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, ruleset)
}

func (h *GostRulesetHandler) Update(c *gin.Context) {
	var req struct {
		URL     *string `json:"url" binding:"required,max=4096"`
		NodeIDs []uint  `json:"node_ids" binding:"required,max=500"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "规则集配置无效")
		return
	}
	ruleset, err := h.service.Update(c.Request.Context(), *req.URL, req.NodeIDs)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, ruleset)
}

func (h *GostRulesetHandler) List(c *gin.Context) {
	rulesets, err := h.service.List(c.Request.Context())
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, rulesets)
}

func (h *GostRulesetHandler) Create(c *gin.Context) {
	h.saveSubscription(c, 0)
}

func (h *GostRulesetHandler) UpdateByID(c *gin.Context) {
	if id, ok := resourceID(c, "规则集", 1); ok {
		h.saveSubscription(c, id)
	}
}

func (h *GostRulesetHandler) saveSubscription(c *gin.Context, id uint) {
	var req struct {
		Name string `json:"name" binding:"required,max=100"`
		URL  string `json:"url" binding:"required,max=4096"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请填写规则集名称和 HTTPS 订阅链接")
		return
	}
	ctx := c.Request.Context()
	var ruleset *model.GostRuleset
	var err error
	if id == 0 {
		ruleset, err = h.service.Create(ctx, req.Name, req.URL)
	} else {
		ruleset, err = h.service.UpdateByID(ctx, id, req.Name, req.URL)
	}
	if err != nil {
		subscriptionError(c, err)
		return
	}
	response.Success(c, ruleset.Summary())
}

func (h *GostRulesetHandler) Delete(c *gin.Context) {
	id, ok := resourceID(c, "规则集", 1)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		subscriptionError(c, err)
		return
	}
	response.Success(c, nil)
}

func subscriptionError(c *gin.Context, err error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.NotFound(c, "规则集不存在")
		return
	}
	response.BadRequest(c, err.Error())
}
