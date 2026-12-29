package handler

import (
	"strconv"

	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
)

// RequestContext 请求上下文信息
// 封装从 Gin Context 中提取的用户信息和请求元数据
type RequestContext struct {
	Username  string // 用户名
	ClientIP  string // 客户端 IP
	UserAgent string // User-Agent
}

// GetRequestContext 从 Gin Context 中提取请求上下文信息
// 用于审计日志记录和操作追踪
func GetRequestContext(c *gin.Context) *RequestContext {
	return &RequestContext{
		Username:  c.GetString("username"),
		ClientIP:  c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	}
}

// 旧接口将 0 交给业务层查找，要求正整数的接口在这里直接返回 400。
func resourceID(c *gin.Context, resource string, minID uint64) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id < minID {
		response.BadRequest(c, "无效的"+resource+" ID")
		return 0, false
	}
	return uint(id), true
}

func loadResource[T any](c *gin.Context, resource string, load func(uint) (*T, error)) (*T, bool) {
	id, ok := resourceID(c, resource, 0)
	if !ok {
		return nil, false
	}
	result, err := load(id)
	if err != nil {
		response.HandleError(c, err)
		return nil, false
	}
	return result, true
}

func saveResource[Req, T any](c *gin.Context, save func(*Req, string, string, string) (*T, error)) (*T, bool) {
	var req Req
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return nil, false
	}
	ctx := GetRequestContext(c)
	result, err := save(&req, ctx.Username, ctx.ClientIP, ctx.UserAgent)
	if err != nil {
		response.HandleError(c, err)
		return nil, false
	}
	return result, true
}

func updateResource[Req, T any](c *gin.Context, resource string, update func(uint, *Req, string, string, string) (*T, error)) (*T, bool) {
	id, ok := resourceID(c, resource, 0)
	if !ok {
		return nil, false
	}
	return saveResource(c, func(req *Req, user, ip, agent string) (*T, error) {
		return update(id, req, user, ip, agent)
	})
}

func runResourceAction(c *gin.Context, resource, message string, action func(uint, string, string, string) error) {
	id, ok := resourceID(c, resource, 0)
	if !ok {
		return
	}
	ctx := GetRequestContext(c)
	if err := action(id, ctx.Username, ctx.ClientIP, ctx.UserAgent); err != nil {
		response.HandleError(c, err)
		return
	}
	response.SuccessWithMessage(c, message, nil)
}

func loadPage[Req, Row any](c *gin.Context, req *Req, list func(*Req) ([]Row, int64, error)) ([]Row, int64, bool) {
	if err := c.ShouldBindQuery(req); err != nil {
		response.BadRequest(c, err.Error())
		return nil, 0, false
	}
	rows, total, err := list(req)
	if err != nil {
		response.HandleError(c, err)
		return nil, 0, false
	}
	return rows, total, true
}
