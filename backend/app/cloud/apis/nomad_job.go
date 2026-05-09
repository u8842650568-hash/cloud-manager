package apis

import (
	"net/http"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// NomadJobController Nomad集群作业控制器（直接查询Nomad API）
type NomadJobController struct {
	nomadService *service.NomadService
	jobService   *service.JobService
	db           *gorm.DB
}

// NewNomadJobController 创建控制器
func NewNomadJobController(nomadService *service.NomadService, jobService *service.JobService, db *gorm.DB) *NomadJobController {
	return &NomadJobController{
		nomadService: nomadService,
		jobService:   jobService,
		db:           db,
	}
}

// ListNomadJobs 获取所有Nomad集群作业
func (c *NomadJobController) ListNomadJobs(ctx *gin.Context) {
	if c.nomadService == nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "Nomad服务未配置", nil))
		return
	}

	jobs, err := c.nomadService.GetJobs()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取Nomad作业列表失败", err))
		return
	}

	// 从数据库加载描述
	var descs []models.NomadJobDescription
	c.db.Find(&descs)
	descMap := make(map[string]string, len(descs))
	for _, d := range descs {
		descMap[d.JobID] = d.Description
	}
	for _, job := range jobs {
		if desc, ok := descMap[job.ID]; ok {
			job.Description = desc
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"items": jobs,
		"total": len(jobs),
	}))
}

// GetNomadJob 获取单个Nomad作业详情
func (c *NomadJobController) GetNomadJob(ctx *gin.Context) {
	jobID := ctx.Param("id")
	if jobID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少作业ID", nil))
		return
	}

	if c.nomadService == nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "Nomad服务未配置", nil))
		return
	}

	job, err := c.nomadService.GetJob(jobID)
	if err != nil {
		ctx.JSON(http.StatusNotFound, dto.NewErrorResponse(404, "作业不存在", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(job))
}

// GetNomadJobAllocations 获取Nomad作业的分配信息
func (c *NomadJobController) GetNomadJobAllocations(ctx *gin.Context) {
	jobID := ctx.Param("id")
	if jobID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少作业ID", nil))
		return
	}

	if c.nomadService == nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "Nomad服务未配置", nil))
		return
	}

	allocs, err := c.nomadService.GetJobAllocations(jobID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "获取分配列表失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{
		"items": allocs,
		"total": len(allocs),
	}))
}

// SyncNomadJobsToDB 同步所有Nomad作业到数据库
func (c *NomadJobController) SyncNomadJobsToDB(ctx *gin.Context) {
	if c.jobService == nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "作业服务未配置", nil))
		return
	}

	if err := c.jobService.SyncNomadJobs(); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "同步Nomad作业失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "同步成功"}))
}

// StopNomadJob 停止Nomad作业
func (c *NomadJobController) StopNomadJob(ctx *gin.Context) {
	jobID := ctx.Param("id")
	if jobID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少作业ID", nil))
		return
	}

	if c.nomadService == nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "Nomad服务未配置", nil))
		return
	}

	if err := c.nomadService.StopJob(jobID, false); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "停止作业失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "作业已停止"}))
}

// PurgeNomadJob 停止并清除Nomad作业
func (c *NomadJobController) PurgeNomadJob(ctx *gin.Context) {
	jobID := ctx.Param("id")
	if jobID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少作业ID", nil))
		return
	}

	if c.nomadService == nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "Nomad服务未配置", nil))
		return
	}

	if err := c.nomadService.StopJob(jobID, true); err != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "清除作业失败", err))
		return
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "作业已清除"}))
}

// UpdateJobDescription 更新Nomad作业描述
func (c *NomadJobController) UpdateJobDescription(ctx *gin.Context) {
	jobID := ctx.Param("id")
	if jobID == "" {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "缺少作业ID", nil))
		return
	}

	var req struct {
		Description string `json:"description"`
	}
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, dto.NewErrorResponse(400, "请求参数错误", err))
		return
	}

	var desc models.NomadJobDescription
	result := c.db.Where("job_id = ?", jobID).First(&desc)
	if result.Error == gorm.ErrRecordNotFound {
		desc = models.NomadJobDescription{
			JobID:       jobID,
			Description: req.Description,
		}
		if err := c.db.Create(&desc).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "保存描述失败", err))
			return
		}
	} else if result.Error != nil {
		ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "查询描述失败", result.Error))
		return
	} else {
		if err := c.db.Model(&desc).Update("description", req.Description).Error; err != nil {
			ctx.JSON(http.StatusInternalServerError, dto.NewErrorResponse(500, "更新描述失败", err))
			return
		}
	}

	ctx.JSON(http.StatusOK, dto.NewResponse(gin.H{"message": "描述已更新"}))
}
