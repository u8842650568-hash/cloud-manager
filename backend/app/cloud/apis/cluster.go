package apis

import (
	"net/http"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
)

// ClusterController 集群控制器
type ClusterController struct {
	nomadService *service.NomadService
	cephService  *service.CephService
}

// NewClusterController 创建集群控制器
func NewClusterController(nomadService *service.NomadService) *ClusterController {
	return &ClusterController{
		nomadService: nomadService,
		cephService:  service.NewCephService(),
	}
}

// GetOverview 获取集群概览
func (c *ClusterController) GetOverview(ctx *gin.Context) {
	info, err := c.nomadService.GetClusterInfo()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取集群信息失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(info))
}

// ListNodes 获取节点列表
func (c *ClusterController) ListNodes(ctx *gin.Context) {
	nodes, err := c.nomadService.GetNodes()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取节点列表失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(nodes))
}

// GetNode 获取节点详情
func (c *ClusterController) GetNode(ctx *gin.Context) {
	nodeID := ctx.Param("id")
	if nodeID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "节点ID不能为空", nil))
		return
	}

	node, err := c.nomadService.GetNode(nodeID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "节点不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(node))
}

// GetNodeAllocations 获取节点分配列表
func (c *ClusterController) GetNodeAllocations(ctx *gin.Context) {
	nodeID := ctx.Param("id")
	if nodeID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "节点ID不能为空", nil))
		return
	}

	allocs, err := c.nomadService.GetNodeAllocations(nodeID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取节点分配失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(allocs))
}

// GetNodeResources 获取节点资源使用情况
func (c *ClusterController) GetNodeResources(ctx *gin.Context) {
	nodeID := ctx.Param("id")
	if nodeID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "节点ID不能为空", nil))
		return
	}

	node, err := c.nomadService.GetNode(nodeID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "节点不存在", err))
		return
	}

	// 返回资源信息
	resourceUsage := gin.H{
		"resources": node.Resources,
		"status":    node.Status,
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(resourceUsage))
}

// GetHealth 获取集群健康状态
func (c *ClusterController) GetHealth(ctx *gin.Context) {
	info, err := c.nomadService.GetClusterInfo()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取集群状态失败", err))
		return
	}

	healthStatus := "healthy"
	if info.HealthyNodes < info.NodeCount {
		healthStatus = "degraded"
		if info.HealthyNodes == 0 {
			healthStatus = "unhealthy"
		}
	}

	health := map[string]interface{}{
		"status": healthStatus,
		"nodes": map[string]interface{}{
			"total":    info.NodeCount,
			"healthy":  info.HealthyNodes,
			"eligible": info.EligibleNodes,
		},
		"jobs": map[string]interface{}{
			"total": info.JobCount,
		},
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(health))
}

// GetCephOverview 获取 Ceph 集群概览
func (c *ClusterController) GetCephOverview(ctx *gin.Context) {
	info, err := c.cephService.GetClusterInfo()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取Ceph集群信息失败", err))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(info))
}

// GetCephOSDs 获取 Ceph OSD 列表
func (c *ClusterController) GetCephOSDs(ctx *gin.Context) {
	info, err := c.cephService.GetClusterInfo()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取Ceph OSD信息失败", err))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"summary": info.OsdSummary,
		"tree":    info.OSDTree,
	}))
}

// GetCephPools 获取 Ceph 存储池列表
func (c *ClusterController) GetCephPools(ctx *gin.Context) {
	info, err := c.cephService.GetClusterInfo()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取Ceph存储池信息失败", err))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(info.Pools))
}
