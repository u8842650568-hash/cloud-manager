package apis

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// VMController 虚拟机控制器
type VMController struct {
	vmService      *service.VMService
	imageService   *service.ImageService
	vmImageService *service.VMImageService
	db             *gorm.DB
	nomadService   *service.NomadService
}

// NewVMController 创建虚拟机控制器
func NewVMController(db *gorm.DB, nomadService *service.NomadService, agentClient *service.AgentClient) *VMController {
	return &VMController{
		vmService:      service.NewVMService(db, nomadService),
		imageService:   service.NewImageService(db),
		vmImageService: service.NewVMImageService(db, nomadService, agentClient),
		db:             db,
		nomadService:   nomadService,
	}
}

// List 获取虚拟机列表
func (c *VMController) List(ctx *gin.Context) {
	var req dto.VMListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vms, total, err := c.vmService.List(req.ProjectID, req.Page, req.PageSize, req.Keyword, req.Status)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取虚拟机列表失败", err))
		return
	}

	items := make([]*dto.VMResponse, len(vms))
	for i, vm := range vms {
		items[i] = c.toVMResponse(vm)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取虚拟机详情
func (c *VMController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vm, err := c.vmService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "虚拟机不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toVMResponse(vm)))
}

// Create 创建虚拟机
func (c *VMController) Create(ctx *gin.Context) {
	var req dto.VMCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")

	// 转换 DTO 为 service 层请求结构
	serviceReq := &service.VMCreateRequest{
		Name:             req.Name,
		ProjectID:        req.ProjectID,
		Hostname:         req.Hostname,
		NodeName:         req.NodeName,
		TemplateID:       req.TemplateID,
		ImageID:          req.ImageID,
		FlavorID:         req.FlavorID,
		CPU:              req.CPU,
		Memory:           req.Memory,
		DiskSize:         req.DiskSize,
		StorageType:      req.StorageType,
		NetworkMode:      req.NetworkMode,
		Bridge:           req.Bridge,
		RootPassword:     req.RootPassword,
		UserName:         req.UserName,
		UserPassword:     req.UserPassword,
		DataDisks:        req.DataDisks,
	}

	vm, err := c.vmService.Create(serviceReq, userID)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toVMResponse(vm)))
}

// Update 更新虚拟机配置（仅限停止状态的虚拟机）
func (c *VMController) Update(ctx *gin.Context) {
	var req dto.VMUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vm, err := c.vmService.Get(uriReq.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "虚拟机不存在", err))
		return
	}

	if vm.Status != models.VMStatusStopped && vm.Status != models.VMStatusCreated {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "只能修改停止状态的虚拟机", nil))
		return
	}

	// 规格变更：通过 FlavorID 或直接指定 CPU/Memory
	if err := c.vmService.UpdateSpecs(uriReq.ID, req.FlavorID, req.CPU, req.Memory); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}
	vm, _ = c.vmService.Get(uriReq.ID)
	ctx.JSON(http.StatusOK, dto.NewResponse(c.toVMResponse(vm)))
}

// Start 启动虚拟机
func (c *VMController) Start(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.Start(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "启动成功"}))
}

// Stop 停止虚拟机
func (c *VMController) Stop(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.Stop(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "停止成功"}))
}

// ForceStop 强制停止虚拟机（强制断电）
func (c *VMController) ForceStop(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.ForceStop(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "强制停止成功"}))
}

// Restart 重启虚拟机
func (c *VMController) Restart(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.Restart(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "重启成功"}))
}

// Delete 删除虚拟机（进入冷静期）
func (c *VMController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var body struct {
		Reason string `json:"reason"`
	}
	ctx.ShouldBindJSON(&body)

	if err := c.vmService.Delete(req.ID, body.Reason); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "虚拟机已进入删除冷静期"}))
}

// ForceDelete 彻底删除虚拟机
func (c *VMController) ForceDelete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	portCount, err := c.vmService.ForceDelete(req.ID)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), err))
		return
	}

	msg := "虚拟机已彻底删除"
	if portCount > 0 {
		msg = fmt.Sprintf("虚拟机已彻底删除，同时清理了 %d 条关联的端口映射", portCount)
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": msg, "port_count": portCount}))
}

// Restore 恢复待删除的虚拟机
func (c *VMController) Restore(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.Restore(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "恢复成功"}))
}

// UpdateDescription 更新虚拟机备注
func (c *VMController) UpdateDescription(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var body struct {
		Description string `json:"description"`
	}
	if err := ctx.ShouldBindJSON(&body); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if len(body.Description) > 512 {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "备注不能超过512个字符", nil))
		return
	}

	if err := c.vmService.UpdateDescription(req.ID, body.Description); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新备注失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "备注更新成功"}))
}

// GetSnapshots 获取虚拟机快照列表
func (c *VMController) GetSnapshots(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	snapshots, err := c.vmService.ListSnapshots(req.ID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取快照列表失败", err))
		return
	}

	items := make([]*dto.VMSnapshotResponse, len(snapshots))
	for i, snap := range snapshots {
		items[i] = &dto.VMSnapshotResponse{
			ID:          snap.ID,
			Name:        snap.Name,
			Description: snap.Description,
			Size:        snap.Size,
			CreatedAt:   snap.CreatedAt.Format(time.RFC3339),
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// CreateSnapshot 创建快照
func (c *VMController) CreateSnapshot(ctx *gin.Context) {
	var req dto.VMSnapshotCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")

	if err := c.vmService.CreateSnapshot(uriReq.ID, req.Name, req.Description, userID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "快照创建成功"}))
}

// DeleteSnapshot 删除快照
func (c *VMController) DeleteSnapshot(ctx *gin.Context) {
	var uriReq dto.VMSnapshotURIRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.DeleteSnapshot(uriReq.ID, uriReq.SnapshotID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "快照删除成功"}))
}

// RevertSnapshot 恢复快照
func (c *VMController) RevertSnapshot(ctx *gin.Context) {
	var uriReq dto.VMSnapshotURIRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.vmService.RevertSnapshot(uriReq.ID, uriReq.SnapshotID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "快照回滚成功"}))
}

// SyncStatus 同步虚拟机状态
func (c *VMController) SyncStatus(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vm, err := c.vmService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "虚拟机不存在", err))
		return
	}

	if err := c.vmService.SyncStatus(vm); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步状态失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toVMResponse(vm)))
}

// SyncLibvirt 同步 libvirt 虚拟机到数据库
func (c *VMController) SyncLibvirt(ctx *gin.Context) {
	var req dto.VMSyncRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 如果没有指定项目，使用默认项目 1
	projectID := req.ProjectID
	if projectID == 0 {
		projectID = 1
	}

	// 获取当前用户 ID
	userID := ctx.GetUint("user_id")
	if userID == 0 {
		userID = 1 // 默认为 admin
	}

	added, updated, err := c.vmService.SyncLibvirtVMs(projectID, userID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"added":   added,
		"updated": updated,
		"message": fmt.Sprintf("同步完成，新增 %d 台虚拟机，更新 %d 台已存在的虚拟机", added, updated),
	}))
}

// toVMResponse 转换为虚拟机响应格式
func (c *VMController) toVMResponse(vm *models.VM) *dto.VMResponse {
	resp := &dto.VMResponse{
		ID:          vm.ID,
		Name:        vm.Name,
		UUID:        vm.UUID,
		ProjectID:   vm.ProjectID,
		CreatorID:   vm.CreatorID,
		CPU:         vm.CPU,
		Memory:      vm.Memory,
		DiskSize:    vm.DiskSize,
		DiskPath:    vm.DiskPath,
		NetworkMode:     vm.NetworkMode,
		IPAddress:       vm.IPAddress,
		MACAddress:  vm.MACAddress,
		Bridge:      vm.Bridge,
		Status:      vm.Status,
		NodeName:    vm.NodeName,
		SSHPort:     vm.SSHPort,
		Hostname:    vm.Hostname,
		Description: vm.Description,
		StorageType: vm.StorageType,
		NomadJobID:  vm.NomadJobID,
		FlavorID:    func() uint { if vm.FlavorID != nil { return *vm.FlavorID }; return 0 }(),
		FlavorName:  func() string { if vm.Flavor != nil { return vm.Flavor.DisplayName }; return "" }(),
		DeleteReason: vm.DeleteReason,
		DeletedAt:     func() string { if vm.DeletedAtZero != nil { return vm.DeletedAtZero.Format(time.RFC3339) }; return "" }(),
		CreatedAt:   vm.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   vm.UpdatedAt.Format(time.RFC3339),
	}

	// GB unit fields for frontend display
	if vm.Memory > 0 {
		resp.MemoryGB = vm.Memory / 1024
	}
	// Use system disk SizeGB from cloud_vm_disks if available, fallback to VM.DiskSize
	for _, disk := range vm.Disks {
		if disk.DiskType == "system" {
			resp.DiskSize = disk.SizeGB * 1024 // GB to MB for consistency
			resp.DiskSizeGB = disk.SizeGB
			break
		}
	}
	if resp.DiskSize == 0 && vm.DiskSize > 0 {
		resp.DiskSize = vm.DiskSize
		resp.DiskSizeGB = vm.DiskSize / 1024
	}

	if vm.TemplateID != nil {
		resp.TemplateID = *vm.TemplateID
	}
	if vm.Template != nil {
		resp.TemplateName = vm.Template.DisplayName
	}
	if vm.ImageID != nil {
		resp.ImageID = *vm.ImageID
	}
	if vm.Image != nil {
		resp.ImageName = vm.Image.Name
	}

	if vm.Project != nil {
		resp.ProjectName = vm.Project.DisplayName
	}

	if vm.Creator != nil {
		resp.CreatorName = vm.Creator.Nickname
		if resp.CreatorName == "" {
			resp.CreatorName = vm.Creator.Username
		}
	}

	// 磁盘信息
	if len(vm.Disks) > 0 {
		resp.DataDisks = make([]dto.DiskInfo, 0, len(vm.Disks))
		for _, disk := range vm.Disks {
			resp.DataDisks = append(resp.DataDisks, dto.DiskInfo{
				ID:          disk.ID,
				DiskType:    disk.DiskType,
				SizeGB:      disk.SizeGB,
				DiskPath:    disk.DiskPath,
				Device:      disk.Device,
				Format:      disk.Format,
				StorageType: disk.StorageType,
				AutoMount:   disk.AutoMount,
				MountPath:   disk.MountPath,
			})
		}
	}

	return resp
}

// GetConsole 获取 VNC 控制台连接信息
func (c *VMController) GetConsole(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vm, err := c.vmService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "虚拟机不存在", err))
		return
	}

	if vm.Status != models.VMStatusRunning {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "虚拟机未运行", nil))
		return
	}

	host, port, err := c.vmService.GetVNCAddress(req.ID)
	if err != nil {
		// VNC 未配置或不可用
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "此虚拟机未配置 VNC 图形设备，无法使用控制台功能。请通过 virsh edit 或重新定义虚拟机来添加 VNC 配置。", err))
		return
	}

	// 获取 API 服务器地址（用于 WebSocket 连接）
	apiHost := ctx.Request.Host
	if apiHost == "" {
		apiHost = host
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"host":      host,
		"port":      port,
		"vm_name":   vm.Name,
		"vm_status": vm.Status,
		"websocket": fmt.Sprintf("ws://%s/api/v1/vms/%d/vnc", apiHost, vm.ID),
	}))
}

// EnableVNC 为虚拟机启用 VNC
func (c *VMController) EnableVNC(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	vm, err := c.vmService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "虚拟机不存在", err))
		return
	}

	// 检查是否已有 VNC
	hasVNC, err := c.vmService.HasVNC(req.ID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "检查 VNC 配置失败", err))
		return
	}

	if hasVNC {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "虚拟机已启用 VNC", nil))
		return
	}

	// 启用 VNC
	if err := c.vmService.EnableVNC(req.ID); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "启用 VNC 失败", err))
		return
	}

	// 同步状态
	c.vmService.SyncStatus(vm)

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"message": "VNC 已启用，如虚拟机正在运行可能需要重启生效",
	}))
}

// GetBaseImages 获取可用的基础镜像列表（用于创建虚拟机）
func (c *VMController) GetBaseImages(ctx *gin.Context) {
	images, err := c.imageService.GetBaseImages()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取基础镜像列表失败", err))
		return
	}

	items := make([]*dto.ImageResponse, len(images))
	for i, img := range images {
		items[i] = c.toImageResponse(img)
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// GetISOImages 获取可用的ISO镜像列表（用于创建虚拟机）
func (c *VMController) GetISOImages(ctx *gin.Context) {
	images, err := c.imageService.GetISOImages()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取ISO镜像列表失败", err))
		return
	}

	items := make([]*dto.ImageResponse, len(images))
	for i, img := range images {
		items[i] = c.toImageResponse(img)
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// toImageResponse 转换为镜像响应格式
func (c *VMController) toImageResponse(img *models.Image) *dto.ImageResponse {
	return &dto.ImageResponse{
		ID:            img.ID,
		Name:          img.Name,
		Path:          img.Path,
		RbdPath:       img.RbdPath,
		RbdSynced:     img.RbdSynced,
		Format:        img.Format,
		VirtualSize:   img.VirtualSize,
		ActualSize:    img.ActualSize,
		VirtualSizeGB: float64(img.VirtualSize) / (1024 * 1024 * 1024),
		ActualSizeGB:  float64(img.ActualSize) / (1024 * 1024 * 1024),
		Checksum:      img.Checksum,
		Status:        img.Status,
		UsageCount:    img.UsageCount,
		Category:      img.Category,
		Description:   img.Description,
		CreatedAt:     img.CreatedAt.Format(time.RFC3339),
		UpdatedAt:     img.UpdatedAt.Format(time.RFC3339),
	}
}

// --- 批量操作 ---

const batchMaxItems = 50

// BatchStart 批量启动虚拟机
func (c *VMController) BatchStart(ctx *gin.Context) {
	c.batchProcessVM(ctx, c.vmService.Start)
}

// BatchRestore 批量恢复虚拟机
func (c *VMController) BatchRestore(ctx *gin.Context) {
	c.batchProcessVM(ctx, c.vmService.Restore)
}

// BatchStop 批量停止虚拟机
func (c *VMController) BatchStop(ctx *gin.Context) {
	c.batchProcessVM(ctx, c.vmService.Stop)
}

// BatchForceStop 批量强制停止虚拟机
func (c *VMController) BatchForceStop(ctx *gin.Context) {
	c.batchProcessVM(ctx, c.vmService.ForceStop)
}

// BatchRestart 批量重启虚拟机
func (c *VMController) BatchRestart(ctx *gin.Context) {
	c.batchProcessVM(ctx, c.vmService.Restart)
}

// BatchDelete 批量删除虚拟机
func (c *VMController) BatchDelete(ctx *gin.Context) {
	var req dto.BatchVMDeleteRequest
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
		if err := c.vmService.Delete(id, req.Reason); err != nil {
			items = append(items, dto.BatchResultItem{ID: id, Success: false, Message: err.Error()})
		} else {
			items = append(items, dto.BatchResultItem{ID: id, Success: true})
		}
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(dto.NewBatchResponse(items)))
}

// BatchForceDelete 批量永久删除虚拟机
func (c *VMController) BatchForceDelete(ctx *gin.Context) {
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
		if _, err := c.vmService.ForceDelete(id); err != nil {
			items = append(items, dto.BatchResultItem{ID: id, Success: false, Message: err.Error()})
		} else {
			items = append(items, dto.BatchResultItem{ID: id, Success: true})
		}
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(dto.NewBatchResponse(items)))
}

// batchProcessVM 通用批量处理函数
func (c *VMController) batchProcessVM(ctx *gin.Context, fn func(uint) error) {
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
		if err := fn(id); err != nil {
			items = append(items, dto.BatchResultItem{ID: id, Success: false, Message: err.Error()})
		} else {
			items = append(items, dto.BatchResultItem{ID: id, Success: true})
		}
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(dto.NewBatchResponse(items)))
}

// getVMID 从 URI 获取 VM ID
func getVMID(ctx *gin.Context) (uint, error) {
	idStr := ctx.Param("id")
	id64, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("无效的ID: %s", idStr)
	}
	return uint(id64), nil
}

// MakeImage 将虚拟机制作为基础镜像
func (c *VMController) MakeImage(ctx *gin.Context) {
	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}

	var req dto.MakeImageRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}

	resp, err := c.vmImageService.MakeImage(uriReq.ID, &req)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(resp))
}


// AddDisk adds a data disk to a running VM
func (c *VMController) AddDisk(ctx *gin.Context) {
	vmID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "无效的虚拟机ID", nil))
		return
	}
	var req dto.AddDataDiskRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	disk, err := c.vmService.AddDataDisk(uint(vmID), req)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(disk))
}

// ResizeDisk resizes a VM disk
func (c *VMController) ResizeDisk(ctx *gin.Context) {
	vmID, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "无效的虚拟机ID", nil))
		return
	}
	diskID, err := strconv.ParseUint(ctx.Param("disk_id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "无效的磁盘ID", nil))
		return
	}
	var req dto.ResizeDiskRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	if err := c.vmService.ResizeDisk(uint(vmID), uint(diskID), req.SizeGB); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "磁盘扩容成功"}))
}

// BatchValidate 批量创建验证
func (c *VMController) BatchValidate(ctx *gin.Context) {
	var req dto.BatchCreateVMRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	result := c.vmService.BatchValidateCreate(req.Items)
	ctx.JSON(http.StatusOK, dto.NewResponse(result))
}

// BatchCreate 批量创建虚拟机
func (c *VMController) BatchCreate(ctx *gin.Context) {
	userID := ctx.GetUint("user_id")
	var req dto.BatchCreateVMRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	validateResult := c.vmService.BatchValidateCreate(req.Items)
	if !validateResult.Valid {
		ctx.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "模板验证未通过，请修正后重试",
			"data":    validateResult,
		})
		return
	}
	result := c.vmService.BatchCreate(req.Items, userID)
	ctx.JSON(http.StatusOK, dto.NewResponse(result))
}

// GetRecoveryOptions 获取故障恢复选项
func (c *VMController) GetRecoveryOptions(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "无效的虚拟机 ID", nil))
		return
	}
	options, err := c.vmService.GetRecoveryOptions(uint(id))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(options))
}

// DisasterRecover 故障恢复
func (c *VMController) DisasterRecover(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "无效的虚拟机 ID", nil))
		return
	}
	var req dto.DisasterRecoverRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误: "+err.Error(), nil))
		return
	}
	if err := c.vmService.DisasterRecover(uint(id), &req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "故障恢复任务已提交"}))
}
