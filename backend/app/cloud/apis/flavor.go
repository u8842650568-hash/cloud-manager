package apis

import (
	"net/http"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// FlavorController 规格控制器
type FlavorController struct {
	flavorService *service.FlavorService
}

// NewFlavorController 创建规格控制器
func NewFlavorController(db *gorm.DB) *FlavorController {
	return &FlavorController{
		flavorService: service.NewFlavorService(db),
	}
}

// List 获取规格列表
func (c *FlavorController) List(ctx *gin.Context) {
	var req dto.FlavorListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	flavors, total, err := c.flavorService.List(req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取规格列表失败", err))
		return
	}

	items := make([]*dto.FlavorResponse, len(flavors))
	for i := range flavors {
		items[i] = c.flavorService.ToResponse(&flavors[i])
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// ListEnabled 获取启用的规格（用于下拉选择）
func (c *FlavorController) ListEnabled(ctx *gin.Context) {
	flavors, err := c.flavorService.ListEnabled()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取规格列表失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(flavors))
}

// Get 获取单个规格
func (c *FlavorController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	flavor, err := c.flavorService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "规格不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.flavorService.ToResponse(flavor)))
}

// Create 创建规格
func (c *FlavorController) Create(ctx *gin.Context) {
	var req dto.FlavorCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	flavor, err := c.flavorService.Create(req)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.flavorService.ToResponse(flavor)))
}

// Update 更新规格
func (c *FlavorController) Update(ctx *gin.Context) {
	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var req dto.FlavorUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	flavor, err := c.flavorService.Update(uriReq.ID, req)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.flavorService.ToResponse(flavor)))
}

// Delete 删除规格
func (c *FlavorController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.flavorService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}
