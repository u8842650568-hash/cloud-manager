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

// TemplateController 虚拟机模板控制器
type TemplateController struct {
	templateService *service.TemplateService
}

// NewTemplateController 创建模板控制器
func NewTemplateController(db *gorm.DB) *TemplateController {
	return &TemplateController{
		templateService: service.NewTemplateService(db),
	}
}

// List 获取模板列表
func (c *TemplateController) List(ctx *gin.Context) {
	var req dto.TemplateListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	templates, total, err := c.templateService.List(req.Page, req.PageSize, req.Keyword, req.Status, req.Category)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取模板列表失败", err))
		return
	}

	items := make([]*dto.TemplateResponse, len(templates))
	for i, tmpl := range templates {
		items[i] = c.toTemplateResponse(tmpl)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取模板详情
func (c *TemplateController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	template, err := c.templateService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "模板不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toTemplateResponse(template)))
}

// Create 创建模板
func (c *TemplateController) Create(ctx *gin.Context) {
	var req dto.TemplateCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	template, err := c.templateService.Create(
		req.Name, req.DisplayName, req.Description, req.Category,
		req.CPU, req.Memory, req.DiskSize, req.DiskPath, req.ImageFormat, req.NetworkMode, req.Bridge, req.UEFIEnabled,
	)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toTemplateResponse(template)))
}

// Update 更新模板
func (c *TemplateController) Update(ctx *gin.Context) {
	var req dto.TemplateUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.templateService.Update(uriReq.ID, req.DisplayName, req.Description); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新模板失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "更新成功"}))
}

// Delete 删除模板
func (c *TemplateController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.templateService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// toTemplateResponse 转换为模板响应格式
func (c *TemplateController) toTemplateResponse(template *models.VMTemplate) *dto.TemplateResponse {
	return &dto.TemplateResponse{
		ID:          template.ID,
		Name:        template.Name,
		DisplayName: template.DisplayName,
		Description: template.Description,
		Category:    template.Category,
		CPU:         template.CPU,
		Memory:      template.Memory,
		DiskSize:    template.DiskSize,
		DiskPath:    template.DiskPath,
		ImageFormat: template.ImageFormat,
		UEFIEnabled: template.UEFIEnabled,
		NetworkMode: template.NetworkMode,
		Bridge:      template.Bridge,
		Status:      template.Status,
		VMCount:     template.VMCount,
		CreatedAt:   template.CreatedAt.Format(time.RFC3339),
	}
}
