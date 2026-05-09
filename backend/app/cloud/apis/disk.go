package apis

import (
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// DiskController handles disk API requests (vm-disk category images)
type DiskController struct {
	imageService *service.ImageService
}

// NewDiskController creates a new disk controller
func NewDiskController(db *gorm.DB) *DiskController {
	return &DiskController{
		imageService: service.NewImageService(db),
	}
}

// List returns paginated list of vm-disk images
func (c *DiskController) List(ctx *gin.Context) {
	var req dto.ImageListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// Set defaults
	if req.Page == 0 {
		req.Page = 1
	}
	if req.PageSize == 0 {
		req.PageSize = 20
	}

	// Always filter by vm-disk category
	images, total, err := c.imageService.List(req.Page, req.PageSize, req.Keyword, req.Format, req.Status, models.ImageCategoryVMDisk)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取磁盘列表失败", err))
		return
	}

	items := make([]*dto.ImageResponse, len(images))
	for i, img := range images {
		items[i] = c.toImageResponse(img)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get returns a single disk by ID
func (c *DiskController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	image, err := c.imageService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", err))
		return
	}

	// Verify it's a vm-disk
	if image.Category != models.ImageCategoryVMDisk {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toImageResponse(image)))
}

// Delete removes a disk (checks if used by VM)
func (c *DiskController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// Verify it's a vm-disk first
	image, err := c.imageService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", err))
		return
	}

	if image.Category != models.ImageCategoryVMDisk {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", nil))
		return
	}

	if err := c.imageService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// GetUsage returns what VMs use this disk
func (c *DiskController) GetUsage(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	image, err := c.imageService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", err))
		return
	}

	if image.Category != models.ImageCategoryVMDisk {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", nil))
		return
	}

	usage, err := c.imageService.GetUsage(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "磁盘不存在", err))
		return
	}

	response := &dto.ImageUsageResponse{
		VMs:       make([]dto.ImageUsageItemResponse, len(usage.VMs)),
		Templates: make([]dto.ImageUsageItemResponse, len(usage.Templates)),
	}

	for i, vm := range usage.VMs {
		response.VMs[i] = dto.ImageUsageItemResponse{
			ID:   vm.ID,
			Name: vm.Name,
			Type: vm.Type,
		}
	}

	for i, tmpl := range usage.Templates {
		response.Templates[i] = dto.ImageUsageItemResponse{
			ID:   tmpl.ID,
			Name: tmpl.Name,
			Type: tmpl.Type,
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(response))
}

// toImageResponse converts model to response DTO
func (c *DiskController) toImageResponse(img *models.Image) *dto.ImageResponse {
	const bytesPerGB = 1024.0 * 1024.0 * 1024.0

	return &dto.ImageResponse{
		ID:            img.ID,
		Name:          img.Name,
		Path:          img.Path,
		Format:        img.Format,
		VirtualSize:   img.VirtualSize,
		ActualSize:    img.ActualSize,
		VirtualSizeGB: float64(img.VirtualSize) / bytesPerGB,
		ActualSizeGB:  float64(img.ActualSize) / bytesPerGB,
		Checksum:      img.Checksum,
		Status:        img.Status,
		UsageCount:    img.UsageCount,
		Category:      img.Category,
		Description:   img.Description,
		CreatedAt:     img.CreatedAt.Format(time.RFC3339),
		UpdatedAt:     img.UpdatedAt.Format(time.RFC3339),
	}
}
