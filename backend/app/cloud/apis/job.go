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

// JobController 作业控制器
type JobController struct {
	jobService *service.JobService
}

// NewJobController 创建作业控制器
func NewJobController(db *gorm.DB, nomadService *service.NomadService) *JobController {
	return &JobController{
		jobService: service.NewJobService(db, nomadService),
	}
}

// List 获取作业列表
func (c *JobController) List(ctx *gin.Context) {
	var req dto.JobListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	jobs, total, err := c.jobService.List(req.ProjectID, req.Page, req.PageSize, req.Keyword, req.Status)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取作业列表失败", err))
		return
	}

	items := make([]*dto.JobResponse, len(jobs))
	for i, job := range jobs {
		items[i] = c.toJobResponse(job)
	}

	ctx.JSON(http.StatusOK, dto.NewListResponse(total, items))
}

// Get 获取作业详情
func (c *JobController) Get(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	job, err := c.jobService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "作业不存在", err))
		return
	}

	// 同步 Nomad 状态
	c.jobService.SyncJobStatus(job)

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toJobResponse(job)))
}

// Create 创建作业
func (c *JobController) Create(ctx *gin.Context) {
	var req dto.JobCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	userID := ctx.GetUint("user_id")

	job, err := c.jobService.Create(req.Name, req.Type, req.Priority, req.Datacenters, req.TaskGroups, req.ProjectID, userID)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toJobResponse(job)))
}

// Deploy 部署作业
func (c *JobController) Deploy(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.jobService.Deploy(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "部署成功"}))
}

// Start 启动作业
func (c *JobController) Start(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.jobService.Start(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "启动成功"}))
}

// Stop 停止作业
func (c *JobController) Stop(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.jobService.Stop(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "停止成功"}))
}

// Delete 删除作业
func (c *JobController) Delete(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	if err := c.jobService.Delete(req.ID); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "删除成功"}))
}

// GetAllocations 获取作业分配列表
func (c *JobController) GetAllocations(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	allocations, err := c.jobService.GetAllocations(req.ID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取分配列表失败", err))
		return
	}

	items := make([]*dto.AllocationResponse, len(allocations))
	for i, alloc := range allocations {
		items[i] = c.toAllocationResponse(alloc)
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(items))
}

// GetLogs 获取作业日志
func (c *JobController) GetLogs(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	// 从查询参数获取
	taskName := ctx.DefaultQuery("task_name", "main")
	allocID := ctx.Query("alloc_id")
	offset := 0
	limit := 1000

	// 获取日志
	logs, err := c.jobService.GetJobLogs(req.ID, taskName, allocID, offset, limit)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, err.Error(), nil))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"logs":      logs,
		"task_name": taskName,
		"count":     len(logs),
	}))
}

// SyncStatus 同步作业状态
func (c *JobController) SyncStatus(ctx *gin.Context) {
	var req dto.IDRequest
	if err := ctx.ShouldBindUri(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "参数错误", err))
		return
	}

	job, err := c.jobService.Get(req.ID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "作业不存在", err))
		return
	}

	if err := c.jobService.SyncJobStatus(job); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步状态失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(c.toJobResponse(job)))
}

// toJobResponse 转换为作业响应格式
func (c *JobController) toJobResponse(job *models.Job) *dto.JobResponse {
	resp := &dto.JobResponse{
		ID:          job.ID,
		JobID:       job.JobID,
		Name:        job.Name,
		Type:        job.Type,
		Priority:    job.Priority,
		Datacenters: job.Datacenters,
		Status:      job.Status,
		NomadStatus: job.NomadStatus,
		ProjectID:   job.ProjectID,
		CreatorID:   job.CreatorID,
		TaskGroups:  job.TaskGroups,
		CreatedAt:   job.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   job.UpdatedAt.Format(time.RFC3339),
	}

	if job.Project != nil {
		resp.ProjectName = job.Project.DisplayName
	}

	if job.Creator != nil {
		resp.CreatorName = job.Creator.Nickname
		if resp.CreatorName == "" {
			resp.CreatorName = job.Creator.Username
		}
	}

	return resp
}

// toAllocationResponse 转换为分配响应格式
func (c *JobController) toAllocationResponse(alloc *models.JobAllocation) *dto.AllocationResponse {
	return &dto.AllocationResponse{
		ID:          alloc.ID,
		AllocID:     alloc.AllocID,
		JobID:       alloc.Job.JobID, // Get JobID from relationship
		TaskName:    alloc.TaskName,
		NodeID:      alloc.NodeID,
		NodeName:    alloc.NodeName,
		Status:      alloc.Status,
		IPAddresses: alloc.IPAddresses,
		Ports:       alloc.Ports,
		CreatedAt:   alloc.CreatedAt.Format(time.RFC3339),
	}
}

// SyncNomadJobs 同步 Nomad 作业到数据库
func (c *JobController) SyncNomadJobs(ctx *gin.Context) {
	if err := c.jobService.SyncNomadJobs(); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步 Nomad 作业失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "同步成功"}))
}
