package handler

import (
	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
)

func (h *NodeHandler) GetUpgrade(c *gin.Context) {
	id, ok := resourceID(c, "节点", 1)
	if !ok {
		return
	}
	state, err := h.upgradeService.Get(c.Request.Context(), id)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, state)
}

func (h *NodeHandler) StartUpgrade(c *gin.Context) {
	id, ok := resourceID(c, "节点", 1)
	if !ok {
		return
	}
	state, err := h.upgradeService.Upgrade(c.Request.Context(), id, c.Param("component"))
	if err != nil {
		nodeOperationError(c, err)
		return
	}
	h.recordOperation(c, id, "请求升级 "+state.GetComponent()+" 到 "+state.GetTargetVersion())
	response.Success(c, state)
}
