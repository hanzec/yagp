package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"yagp/pkg/gost"
	"yagp/pkg/nodegrpc"
	"yagp/pkg/response"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *NodeHandler) GostServiceStatus(c *gin.Context) {
	client, _ := h.nodeClient(c)
	if client == nil {
		return
	}
	state, err := client.GostServiceStatus(c.Request.Context())
	if err != nil {
		nodeOperationError(c, err)
		return
	}
	response.Success(c, state)
}

func (h *NodeHandler) RestartGostService(c *gin.Context) {
	client, id := h.nodeClient(c)
	if client == nil {
		return
	}
	state, err := client.RestartGostService(c.Request.Context())
	if status.Code(err) == codes.Unavailable {
		response.Error(c, http.StatusBadGateway, response.CodeInternalError, "暂时无法连接节点，Gost 重启结果待确认。节点恢复连接后请查看服务状态。")
		return
	}
	if err != nil {
		nodeOperationError(c, err)
		return
	}
	h.recordOperation(c, id, "重启 Gost 服务")
	response.Success(c, state)
}

func (h *NodeHandler) GostLogs(c *gin.Context) {
	client, _ := h.nodeClient(c)
	if client == nil {
		return
	}
	logs, err := client.GostLogs(c.Request.Context())
	if err != nil {
		nodeOperationError(c, err)
		return
	}
	response.Success(c, logs)
}

func (h *NodeHandler) nodeClient(c *gin.Context) (*gost.Client, uint) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		response.BadRequest(c, "无效的节点 ID")
		return nil, 0
	}
	client, err := h.nodeService.CreateGostClient(uint(id))
	if err != nil {
		response.HandleError(c, err)
		return nil, 0
	}
	return client, uint(id)
}

func (h *NodeHandler) recordOperation(c *gin.Context, id uint, details string) {
	operator := GetRequestContext(c)
	h.nodeService.RecordOperation(id, details, operator.Username, operator.ClientIP, operator.UserAgent)
}

func nodeOperationError(c *gin.Context, err error) {
	rpc := status.Convert(err)
	switch rpc.Code() {
	case codes.InvalidArgument, codes.ResourceExhausted:
		response.BadRequest(c, rpc.Message())
	case codes.Unimplemented:
		response.Error(c, http.StatusNotImplemented, response.CodeInternalError, rpc.Message())
	case codes.FailedPrecondition, codes.NotFound, codes.PermissionDenied:
		response.Error(c, http.StatusConflict, response.CodeBadRequest, rpc.Message())
	case codes.DeadlineExceeded:
		response.Error(c, http.StatusGatewayTimeout, response.CodeInternalError, "节点操作超时，请刷新状态确认结果")
	case codes.Unavailable:
		response.Error(c, http.StatusBadGateway, response.CodeInternalError, "暂时无法联系节点服务，请检查节点和守护程序的运行状态")
	case codes.Unauthenticated:
		response.Error(c, http.StatusBadGateway, response.CodeInternalError, "无法通过认证连接节点，请检查节点地址、证书和运行状态")
	default:
		response.HandleError(c, err)
	}
}

type nodeNftConfig struct {
	Config string `json:"config"`
	Table  string `json:"table"`
	Live   bool   `json:"live"`
}

type nodeFirewallStatus struct {
	Supported      bool       `json:"supported"`
	Managed        bool       `json:"managed"`
	Synchronized   bool       `json:"synchronized"`
	LastSync       *time.Time `json:"last_sync"`
	LastError      *string    `json:"last_error"`
	Backend        string     `json:"backend"`
	DisabledReason string     `json:"disabled_reason,omitempty"`
}

func (h *NodeHandler) GetFirewallStatus(c *gin.Context) {
	client, _ := h.nodeClient(c)
	if client == nil {
		return
	}
	state, err := client.GetFirewallStatus(c.Request.Context())
	if err != nil {
		nodeOperationError(c, err)
		return
	}
	result := nodeFirewallStatus{
		Supported: state.GetSupported(), Managed: state.GetManaged(), Synchronized: state.GetSynchronized(),
		LastError: state.LastError, Backend: state.GetBackend(), DisabledReason: state.GetDisabledReason(),
	}
	if timestamp := state.GetLastSync(); timestamp != nil && timestamp.IsValid() {
		lastSync := timestamp.AsTime()
		result.LastSync = &lastSync
	}
	response.Success(c, result)
}

func nftTemplate(table string) string {
	return fmt.Sprintf(`{
  "nftables": [
    {
      "add": {
        "chain": {
          "family": "inet",
          "table": "%s",
          "name": "prerouting",
          "type": "nat",
          "hook": "prerouting",
          "prio": -100,
          "policy": "accept"
        }
      }
    }
  ]
}`, table)
}

func (h *NodeHandler) GetNftConfig(c *gin.Context) {
	client, id := h.nodeClient(c)
	if client == nil {
		return
	}
	config, err := client.GetNftConfig(c.Request.Context())
	if err != nil {
		nodeOperationError(c, err)
		return
	}
	table := config.GetTable()
	if table != nodegrpc.SingleNodeNftTable {
		table = nodegrpc.NftTableName(uint64(id))
	}
	current := config.GetLiveConfig()
	live := current != ""
	if !live {
		current = config.GetConfig()
	}
	response.Success(c, nodeNftConfig{Config: current, Table: table, Live: live})
}
