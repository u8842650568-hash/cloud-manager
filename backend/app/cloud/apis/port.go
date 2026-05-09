package apis

import (
	"fmt"
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PortForwardController 端口转发控制器
type PortForwardController struct {
	portService *service.PortForwardService
}

// NewPortForwardController 创建端口转发控制器
func NewPortForwardController(db *gorm.DB) *PortForwardController {
	// Try to initialize agent client for actual iptables execution
	var agentClient *service.AgentClient
	client, err := service.NewAgentClient()
	if err != nil {
		fmt.Printf("Warning: Port forward agent client not available: %v\n", err)
	} else {
		agentClient = client
	}

	return &PortForwardController{
		portService: service.NewPortForwardService(db, agentClient),
	}
}

// List 获取端口转发列表
func (c *PortForwardController) List(ctx *gin.Context) {
	var req dto.PortForwardListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	ports, total, err := c.portService.List(req.ProjectID, req.VMID, req.JobID, req.Page, req.PageSize, req.NodeName, req.Status, req.Keyword)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取端口转发列表失败", err))
		return
	}

	items := make([]*dto.PortForwardResponse, len(ports))
	for i, port := range ports {
		items[i] = c.toPortForwardResponse(port)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取端口转发详情
func (c *PortForwardController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	port, err := c.portService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "端口转发不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toPortForwardResponse(port)))
}

// Create 创建端口转发
func (c *PortForwardController) Create(ctx *gin.Context) {
	var req dto.PortForwardCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")

	port, err := c.portService.Create(
		req.Name,
		req.Protocol,
		req.ExternalPort,
		req.InternalPort,
		req.TargetIP,
		req.ProjectID,
		req.VMID,
		req.JobID,
		userID,
		req.Description,
	)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toPortForwardResponse(port)))
}

// Update 更新端口转发
func (c *PortForwardController) Update(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var updateReq struct {
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	if err := ctx.ShouldBindJSON(&updateReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.portService.Update(req.ID, updateReq.Description, updateReq.Status); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "更新失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "更新成功"}))
}

// Delete 删除端口转发
func (c *PortForwardController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.portService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "删除失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// CheckPort 检查端口是否可用
func (c *PortForwardController) CheckPort(ctx *gin.Context) {
	port := ctx.Query("port")
	if port == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少端口参数", nil))
		return
	}

	var portNum int
	if _, err := fmt.Sscanf(port, "%d", &portNum); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "端口格式错误", err))
		return
	}

	available, err := c.portService.CheckPortAvailable(portNum)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "检查端口失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"port":      portNum,
		"available": available,
	}))
}

// GetAvailablePort 获取可用端口
func (c *PortForwardController) GetAvailablePort(ctx *gin.Context) {
	port, err := c.portService.GetAvailablePort()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取可用端口失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"port": port,
	}))
}

// SyncAll 同步所有端口转发规则
func (c *PortForwardController) SyncAll(ctx *gin.Context) {
	if err := c.portService.SyncAll(); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "同步成功"}))
}

// toPortForwardResponse 转换为端口转发响应格式
func (c *PortForwardController) toPortForwardResponse(port *models.PortForward) *dto.PortForwardResponse {
	resp := &dto.PortForwardResponse{
		ID:           port.ID,
		Name:         port.Name,
		Protocol:     port.Protocol,
		ExternalPort: port.ExternalPort,
		InternalPort: port.InternalPort,
		TargetIP:     port.TargetIP,
		NodeName:     port.NodeName,
		ProjectID:    port.ProjectID,
		Status:       port.Status,
		Synced:       port.Synced,
		Description:  port.Description,
		CreatorID:    port.CreatorID,
		CreatedAt:    port.CreatedAt.Format(time.RFC3339),
	}

	// 处理指针类型
	if port.VMID != nil {
		resp.VMID = *port.VMID
	}

	if port.Project != nil {
		resp.ProjectName = port.Project.DisplayName
	}

	if port.VM != nil {
		resp.VMName = port.VM.Name
	}

	return resp
}

// --- 批量操作 ---

// BatchDelete 批量删除端口转发
func (c *PortForwardController) BatchDelete(ctx *gin.Context) {
	var req dto.BatchRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	if len(req.IDs) > batchMaxItems {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, fmt.Sprintf("单次最多操作%d条", batchMaxItems), nil))
		return
	}

	items := make([]dto.BatchResultItem, 0, len(req.IDs))
	for _, id := range req.IDs {
		if err := c.portService.Delete(id); err != nil {
			items = append(items, dto.BatchResultItem{ID: id, Success: false, Message: err.Error()})
		} else {
			items = append(items, dto.BatchResultItem{ID: id, Success: true})
		}
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(dto.NewBatchResponse(items)))
}

// BatchUpdateStatus 批量更新端口转发状态
func (c *PortForwardController) BatchUpdateStatus(ctx *gin.Context) {
	var req dto.BatchPortStatusRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	if len(req.IDs) > batchMaxItems {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, fmt.Sprintf("单次最多操作%d条", batchMaxItems), nil))
		return
	}

	items := make([]dto.BatchResultItem, 0, len(req.IDs))
	for _, id := range req.IDs {
		if err := c.portService.Update(id, "", req.Status); err != nil {
			items = append(items, dto.BatchResultItem{ID: id, Success: false, Message: err.Error()})
		} else {
			items = append(items, dto.BatchResultItem{ID: id, Success: true})
		}
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(dto.NewBatchResponse(items)))
}
