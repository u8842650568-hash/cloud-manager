package apis

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// NetworkController 网络控制器
type NetworkController struct {
	networkService *service.NetworkService
}

// NewNetworkController 创建网络控制器
func NewNetworkController(db *gorm.DB, nomadService *service.NomadService) *NetworkController {
	return &NetworkController{
		networkService: service.NewNetworkService(db, nomadService),
	}
}

// List 获取网络列表
func (c *NetworkController) List(ctx *gin.Context) {
	var req dto.NetworkListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	networks, total, err := c.networkService.List(req.Page, req.PageSize, req.NodeName, req.Keyword, req.Status)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取网络列表失败", err))
		return
	}

	items := make([]*dto.NetworkResponse, len(networks))
	for i, net := range networks {
		items[i] = c.toNetworkResponse(net)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取网络详情
func (c *NetworkController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	network, err := c.networkService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "网络不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toNetworkResponse(network)))
}

// Create 创建网络
func (c *NetworkController) Create(ctx *gin.Context) {
	var req dto.NetworkCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")
	if userID == 0 {
		userID = 1
	}

	autoStart := true
	if req.AutoStart != nil {
		autoStart = *req.AutoStart
	}

	projectID := req.ProjectID
	if projectID == 0 {
		projectID = 1
	}

	network, err := c.networkService.Create(
		req.Name,
		req.NodeName,
		req.Subnet,
		req.Gateway,
		req.DHCPStart,
		req.DHCEnd,
		req.Description,
		autoStart,
		projectID,
		userID,
	)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toNetworkResponse(network)))
}

// Delete 删除网络
func (c *NetworkController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.networkService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "网络已删除"}))
}

// Update 更新网络
func (c *NetworkController) Update(ctx *gin.Context) {
	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var req dto.NetworkUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	network, err := c.networkService.Update(
		uriReq.ID,
		req.Subnet,
		req.Gateway,
		req.DHCPStart,
		req.DHCEnd,
		req.Description,
	)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toNetworkResponse(network)))
}

// Sync 同步所有节点的网络信息
func (c *NetworkController) Sync(ctx *gin.Context) {
	synced, created, err := c.networkService.SyncAll()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"synced":  synced,
		"created": created,
		"message": fmt.Sprintf("同步完成，处理 %d 个网络，新增 %d 个", synced, created),
	}))
}

// toNetworkResponse 转换为网络响应格式
func (c *NetworkController) toNetworkResponse(net *models.Network) *dto.NetworkResponse {
	resp := &dto.NetworkResponse{
		ID:          net.ID,
		Name:        net.Name,
		BridgeName:  net.BridgeName,
		Description: net.Description,
		Subnet:      normalizeSubnet(net.Subnet),
		Gateway:     net.Gateway,
		DHCPStart:   net.DHCPStart,
		DHCEnd:      net.DHCEnd,
		Status:      net.Status,
		NodeName:    net.NodeName,
		AutoStart:   net.AutoStart,
		ProjectID:   net.ProjectID,
		CreatedAt:   net.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   net.UpdatedAt.Format(time.RFC3339),
	}

	if net.Project != nil {
		resp.ProjectName = net.Project.DisplayName
	}
	if net.Creator != nil {
		resp.CreatorName = net.Creator.Nickname
		if resp.CreatorName == "" {
			resp.CreatorName = net.Creator.Username
		}
	}

	return resp
}

// normalizeSubnet converts "192.168.1.1/255.255.255.0" to "192.168.1.0/24"
func normalizeSubnet(subnet string) string {
	parts := strings.SplitN(subnet, "/", 2)
	if len(parts) != 2 {
		return subnet
	}
	ip := net.ParseIP(parts[0])
	if ip == nil {
		return subnet
	}
	mask := net.ParseIP(parts[1])
	if mask == nil {
		return subnet // already CIDR or invalid
	}
	ip4 := mask.To4()
	if ip4 == nil {
		return subnet
	}
	ones, _ := net.IPv4Mask(ip4[0], ip4[1], ip4[2], ip4[3]).Size()
	ipNet := &net.IPNet{IP: ip, Mask: net.CIDRMask(ones, 32)}
	return ipNet.String()
}
