package apis

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ImageController handles image API requests
type ImageController struct {
	imageService *service.ImageService
}

// NewImageController creates a new image controller
func NewImageController(db *gorm.DB) *ImageController {
	return &ImageController{
		imageService: service.NewImageService(db),
	}
}

// List returns paginated list of images
func (c *ImageController) List(ctx *gin.Context) {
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

	images, total, err := c.imageService.List(req.Page, req.PageSize, req.Keyword, req.Format, req.Status, req.Category)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取镜像列表失败", err))
		return
	}

	items := make([]*dto.ImageResponse, len(images))
	for i, img := range images {
		items[i] = c.toImageResponse(img)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get returns a single image
func (c *ImageController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	image, err := c.imageService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "镜像不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toImageResponse(image)))
}

// Sync triggers image sync from disk
func (c *ImageController) Sync(ctx *gin.Context) {
	result, err := c.imageService.SyncFromDisk()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步镜像失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(&dto.ImageSyncResponse{
		Added:   result.Added,
		Updated: result.Updated,
		Removed: result.Removed,
		Errors:  result.Errors,
	}))
}

// Delete removes an image
func (c *ImageController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.imageService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// GetUsage returns what uses this image
func (c *ImageController) GetUsage(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	usage, err := c.imageService.GetUsage(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "镜像不存在", err))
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

// Register registers an existing image file
func (c *ImageController) Register(ctx *gin.Context) {
	var req dto.ImageRegisterRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	image, err := c.imageService.Register(req.Path, req.Name, req.Category, req.Description)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toImageResponse(image)))
}

// Upload uploads an image file
func (c *ImageController) Upload(ctx *gin.Context) {
	// Get uploaded file
	file, err := ctx.FormFile("file")
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "请选择要上传的文件", err))
		return
	}

	// Get optional parameters
	name := ctx.PostForm("name")
	category := ctx.PostForm("category")
	description := ctx.PostForm("description")

	// Validate file extension
	ext := strings.ToLower(filepath.Ext(file.Filename))
	validExts := map[string]bool{".iso": true, ".qcow2": true, ".raw": true, ".img": true}
	if !validExts[ext] {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "不支持的文件格式，仅支持 .iso, .qcow2, .raw, .img", nil))
		return
	}

	// Read file content
	content, err := file.Open()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "读取文件失败", err))
		return
	}
	defer content.Close()

	fileBytes := make([]byte, file.Size)
	if _, err := content.Read(fileBytes); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "读取文件失败", err))
		return
	}

	// Determine filename
	filename := file.Filename
	if name != "" {
		filename = name + ext
	}

	result, err := c.imageService.Upload(fileBytes, filename, category, description)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, err.Error(), nil))
		return
	}

	if result.AlreadyExists {
		ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
			"message": "文件已存在，已跳过",
			"image":   c.toImageResponse(result.Image),
		}))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"message": "上传成功",
		"image":   c.toImageResponse(result.Image),
		"size":    result.Size,
	}))
}

// toImageResponse converts model to response DTO
func (c *ImageController) toImageResponse(img *models.Image) *dto.ImageResponse {
	const bytesPerGB = 1024.0 * 1024.0 * 1024.0

	return &dto.ImageResponse{
		ID:            img.ID,
		Name:          img.Name,
		Path:          img.Path,
		RbdPath:       img.RbdPath,
		RbdSynced:     img.RbdSynced,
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

// SyncToRBD triggers RBD sync for a single image
func (c *ImageController) SyncToRBD(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.imageService.SyncToRBD(req.ID); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步到Ceph失败: "+err.Error(), nil))
		return
	}

	image, _ := c.imageService.Get(req.ID)
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"message":  "同步成功",
		"rbd_path": image.RbdPath,
	}))
}

// SyncAllToRBD triggers RBD sync for all unsynced base images
func (c *ImageController) SyncAllToRBD(ctx *gin.Context) {
	synced, failed, errs := c.imageService.SyncAllToRBD()
	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"message": fmt.Sprintf("同步完成：成功 %d 个，失败 %d 个", synced, failed),
		"synced":  synced,
		"failed":  failed,
		"errors":  errs,
	}))
}
