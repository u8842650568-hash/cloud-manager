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

// ProjectController 项目控制器
type ProjectController struct {
	projectService *service.ProjectService
}

// NewProjectController 创建项目控制器
func NewProjectController(db *gorm.DB) *ProjectController {
	return &ProjectController{
		projectService: service.NewProjectService(db),
	}
}

// List 获取项目列表
func (c *ProjectController) List(ctx *gin.Context) {
	var req dto.ProjectListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 如果不是管理员，只能查看自己的项目
	userID := ctx.GetUint("user_id")
	if userID != 1 {
		req.OwnerID = userID
	}

	projects, total, err := c.projectService.List(req.Page, req.PageSize, req.Keyword, req.Status, req.OwnerID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取项目列表失败", err))
		return
	}

	items := make([]*dto.ProjectResponse, len(projects))
	for i, project := range projects {
		items[i] = c.toProjectResponse(project)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取项目详情
func (c *ProjectController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	project, err := c.projectService.GetWithStats(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "项目不存在", err))
		return
	}

	// 权限检查：只能查看自己的项目或管理员可以查看所有项目
	userID := ctx.GetUint("user_id")
	if userID != 1 && project.OwnerID != userID {
		ctx.JSON(http.StatusForbidden, dto.NewErrorResponse(403, "无权访问该项目", nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toProjectResponse(project)))
}

// Create 创建项目
func (c *ProjectController) Create(ctx *gin.Context) {
	var req dto.ProjectCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")

	project, err := c.projectService.Create(req.Name, req.DisplayName, req.Description, userID)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toProjectResponse(project)))
}

// Update 更新项目
func (c *ProjectController) Update(ctx *gin.Context) {
	var req dto.ProjectUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	var uriReq dto.IDRequest
	if err := ctx.ShouldBindUri(&uriReq); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 权限检查
	project, err := c.projectService.Get(uriReq.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "项目不存在", err))
		return
	}

	userID := ctx.GetUint("user_id")
	if userID != 1 && project.OwnerID != userID {
		ctx.JSON(http.StatusForbidden, dto.NewErrorResponse(403, "无权修改该项目", nil))
		return
	}

	if err := c.projectService.Update(uriReq.ID, req.DisplayName, req.Description, req.Status); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新项目失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "更新成功"}))
}

// Delete 删除项目
func (c *ProjectController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 权限检查
	project, err := c.projectService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "项目不存在", err))
		return
	}

	userID := ctx.GetUint("user_id")
	if userID != 1 && project.OwnerID != userID {
		ctx.JSON(http.StatusForbidden, dto.NewErrorResponse(403, "无权删除该项目", nil))
		return
	}

	if err := c.projectService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// GetStats 获取项目资源统计
func (c *ProjectController) GetStats(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	stats, err := c.projectService.GetResourceStats(req.ID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取统计信息失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(stats))
}

// toProjectResponse 转换为项目响应格式
func (c *ProjectController) toProjectResponse(project *models.Project) *dto.ProjectResponse {
	resp := &dto.ProjectResponse{
		ID:          project.ID,
		Name:        project.Name,
		DisplayName: project.DisplayName,
		Description: project.Description,
		OwnerID:     project.OwnerID,
		Status:      project.Status,
		CreatedAt:   project.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   project.UpdatedAt.Format(time.RFC3339),
		VMCount:     project.VMCount,
		JobCount:    project.JobCount,
		RunningJobs: project.RunningJobs,
	}

	if project.Owner != nil {
		resp.OwnerName = project.Owner.Nickname
		if resp.OwnerName == "" {
			resp.OwnerName = project.Owner.Username
		}
	}

	return resp
}
