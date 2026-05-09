package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"bdc/cloud-manager/app/cloud/models"

	"github.com/hashicorp/nomad/api"
	"gorm.io/gorm"
)

// JobService Nomad 作业服务
type JobService struct {
	db         *gorm.DB
	nomadService *NomadService
}

// NewJobService 创建作业服务
func NewJobService(db *gorm.DB, nomadService *NomadService) *JobService {
	return &JobService{
		db:          db,
		nomadService: nomadService,
	}
}

// List 获取作业列表
func (s *JobService) List(projectID uint, page, pageSize int, keyword, status string) ([]*models.Job, int64, error) {
	var jobs []*models.Job
	var total int64

	query := s.db.Model(&models.Job{})

	if projectID > 0 {
		query = query.Where("project_id = ?", projectID)
	}

	if keyword != "" {
		query = query.Where("name LIKE ?", "%"+keyword+"%")
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Project").Preload("Creator").Order("created_at DESC").
		Offset(offset).Limit(pageSize).Find(&jobs).Error; err != nil {
		return nil, 0, err
	}

	// 同步 Nomad 状态
	for _, job := range jobs {
		s.syncNomadStatus(job)
	}

	return jobs, total, nil
}

// Get 获取作业详情
func (s *JobService) Get(id uint) (*models.Job, error) {
	var job models.Job
	if err := s.db.Preload("Project").Preload("Creator").Preload("Allocations").First(&job, id).Error; err != nil {
		return nil, err
	}

	// 同步 Nomad 状态
	s.syncNomadStatus(&job)

	return &job, nil
}

// Create 创建作业
func (s *JobService) Create(name, jobType string, priority int, datacenters []string,
	taskGroups json.RawMessage, projectID, creatorID uint) (*models.Job, error) {

	// 验证项目存在
	var project models.Project
	if err := s.db.First(&project, projectID).Error; err != nil {
		return nil, errors.New("项目不存在")
	}

	// 生成唯一 JobID
	jobID := fmt.Sprintf("job-%s-%d", name, time.Now().Unix())

	job := &models.Job{
		JobID:       jobID,
		Name:        name,
		Type:        jobType,
		Priority:    priority,
		Datacenters: datacenters,
		TaskGroups:  taskGroups,
		JobConfig:   taskGroups,
		ProjectID:   projectID,
		CreatorID:   creatorID,
		Status:      models.JobStatusPending,
	}

	if err := s.db.Create(job).Error; err != nil {
		return nil, err
	}

	return job, nil
}

// Deploy 部署作业到 Nomad
func (s *JobService) Deploy(id uint) error {
	job, err := s.Get(id)
	if err != nil {
		return err
	}

	if s.nomadService == nil {
		return errors.New("Nomad service not available")
	}

	// 创建 Nomad Job
	status := string(job.Status)
	nomadJob := &api.Job{
		ID:          &job.JobID,
		Name:        &job.Name,
		Type:        &job.Type,
		Priority:    &job.Priority,
		Datacenters: job.Datacenters,
		Status:      &status,
	}

	// 解析 TaskGroups JSON
	var taskGroups []*api.TaskGroup
	if err := json.Unmarshal(job.TaskGroups, &taskGroups); err != nil {
		return fmt.Errorf("解析任务组失败: %w", err)
	}
	nomadJob.TaskGroups = taskGroups

	// 注册到 Nomad
	resp, err := s.nomadService.RegisterJob(nomadJob)
	if err != nil {
		return fmt.Errorf("注册作业到 Nomad 失败: %w", err)
	}

	// 检查是否需要评估
	if resp != nil && resp.EvalID != "" {
		// 提交评估，开始调度
		return s.db.Model(job).Updates(map[string]interface{}{
			"status":       models.JobStatusRunning,
			"nomad_status": "pending",
		}).Error
	}

	return s.db.Model(job).Update("status", models.JobStatusRunning).Error
}

// Stop 停止作业
func (s *JobService) Stop(id uint) error {
	job, err := s.Get(id)
	if err != nil {
		return err
	}

	if s.nomadService == nil {
		return errors.New("Nomad service not available")
	}

	if err := s.nomadService.StopJob(job.JobID, false); err != nil {
		return fmt.Errorf("停止作业失败: %w", err)
	}

	return s.db.Model(job).Update("status", models.JobStatusStopped).Error
}

// Delete 删除作业
func (s *JobService) Delete(id uint) error {
	job, err := s.Get(id)
	if err != nil {
		return err
	}

	// 先停止作业
	if s.nomadService != nil {
		s.nomadService.StopJob(job.JobID, true)
	}

	// 删除数据库记录
	return s.db.Delete(job).Error
}

// GetAllocations 获取作业分配列表
func (s *JobService) GetAllocations(jobID uint) ([]*models.JobAllocation, error) {
	var allocations []*models.JobAllocation
	if err := s.db.Preload("Job").Where("job_id = ?", jobID).Find(&allocations).Error; err != nil {
		return nil, err
	}

	// 从 Nomad 同步最新的分配信息
	job, err := s.Get(jobID)
	if err == nil && s.nomadService != nil {
		nomadAllocs, err := s.nomadService.GetJobAllocations(job.JobID)
		if err == nil {
			// 更新或创建分配记录
			for _, nomadAlloc := range nomadAllocs {
				var alloc models.JobAllocation
				s.db.Where("alloc_id = ?", nomadAlloc.ID).FirstOrCreate(&alloc)

				alloc.AllocID = nomadAlloc.ID
				alloc.TaskName = nomadAlloc.TaskGroup
				alloc.NodeID = nomadAlloc.NodeID
				alloc.Status = nomadAlloc.ClientStatus
				alloc.IPAddresses = []string{nomadAlloc.IPAddress}
				alloc.Healthy = nomadAlloc.Healthy != nil && *nomadAlloc.Healthy

				s.db.Save(&alloc)
			}
		}
	}

	return allocations, nil
}

// GetAllocation 获取分配详情
func (s *JobService) GetAllocation(allocID string) (*models.JobAllocation, error) {
	var alloc models.JobAllocation
	if err := s.db.Where("alloc_id = ?", allocID).First(&alloc).Error; err != nil {
		return nil, err
	}
	return &alloc, nil
}

// SyncJobStatus 同步作业状态
func (s *JobService) SyncJobStatus(job *models.Job) error {
	return s.syncNomadStatus(job)
}

// Start 启动作业
func (s *JobService) Start(id uint) error {
	job, err := s.Get(id)
	if err != nil {
		return err
	}

	if s.nomadService == nil {
		return errors.New("Nomad service not available")
	}

	// 检查作业当前状态
	if job.Status == models.JobStatusRunning {
		return errors.New("作业已在运行中")
	}

	// 根据 Nomad 作业类型执行不同的启动逻辑
	nomadJob, err := s.nomadService.GetJob(job.JobID)
	if err != nil {
		// 作业不存在于 Nomad，需要部署
		return s.Deploy(id)
	}

	// 对于已存在的作业，重新注册以启动
	_, err = s.nomadService.RegisterJob(nomadJob)
	if err != nil {
		return fmt.Errorf("启动作业失败: %w", err)
	}

	return s.db.Model(job).Update("status", models.JobStatusRunning).Error
}

// syncNomadStatus 同步 Nomad 状态
func (s *JobService) syncNomadStatus(job *models.Job) error {
	if s.nomadService == nil {
		return nil
	}

	nomadJob, err := s.nomadService.GetJob(job.JobID)
	if err != nil {
		// 作业不存在于 Nomad 中
		return s.db.Model(job).Update("nomad_status", "not_found").Error
	}

	status := nomadJob.Status
	return s.db.Model(job).Updates(map[string]interface{}{
		"nomad_status":  status,
		"deployed_nodes": nomadJob.Datacenters,
	}).Error
}

// SyncAll 同步所有作业状态
func (s *JobService) SyncAll() error {
	var jobs []*models.Job
	if err := s.db.Find(&jobs).Error; err != nil {
		return err
	}

	for _, job := range jobs {
		s.syncNomadStatus(job)
	}

	return nil
}

// SyncNomadJobs 同步 Nomad 作业到数据库
func (s *JobService) SyncNomadJobs() error {
	if s.nomadService == nil {
		return errors.New("Nomad service not available")
	}

	// 获取 Nomad 中的所有作业
	nomadJobs, err := s.nomadService.GetJobs()
	if err != nil {
		return fmt.Errorf("获取 Nomad 作业列表失败: %w", err)
	}

	// 同步每个作业
	for _, nomadJob := range nomadJobs {
		var job models.Job
		err := s.db.Where("nomad_job_id = ?", nomadJob.ID).First(&job).Error

		if err == gorm.ErrRecordNotFound {
			// 作业不存在，创建新记录（未关联项目）
			// 注意：project_id 和 creator_id 是必填的，这里使用默认值
			// 序列化 datacenters 为 JSON
			datacentersJSON, _ := json.Marshal(nomadJob.Datacenters)

			job = models.Job{
				JobID:       nomadJob.ID,
				Name:        nomadJob.Name,
				Type:        nomadJob.Type,
				Priority:    nomadJob.Priority,
				Datacenters: nomadJob.Datacenters,
				Status:      models.JobStatusRunning,
				NomadStatus: nomadJob.Status,
				ProjectID:   0, // 未关联项目，使用0作为默认值
				CreatorID:   1, // 使用admin用户作为默认创建者
			}

			// 使用 raw SQL 插入以正确处理 JSON 字段
			// 使用 project_id=1 作为默认值（应该存在一个默认项目）
			s.db.Exec(`
				INSERT INTO cloud_jobs (nomad_job_id, name, type, priority, datacenters, status, nomad_status, project_id, creator_id, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())
			`, nomadJob.ID, nomadJob.Name, nomadJob.Type, nomadJob.Priority, string(datacentersJSON),
				models.JobStatusRunning, nomadJob.Status, 1, 1)

		} else if err == nil {
			// 作业已存在，更新状态
			datacentersJSON, _ := json.Marshal(nomadJob.Datacenters)
			s.db.Model(&job).Updates(map[string]interface{}{
				"nomad_status": nomadJob.Status,
				"type":         nomadJob.Type,
				"priority":     nomadJob.Priority,
				"datacenters":  string(datacentersJSON),
			})
		} else {
			fmt.Printf("查询作业失败 %s: %v\n", nomadJob.ID, err)
		}
	}

	return nil
}

// GetOrCreateNomadJob 获取或创建 Nomad 作业记录
func (s *JobService) GetOrCreateNomadJob(jobID string) (*models.Job, error) {
	var job models.Job
	err := s.db.Where("nomad_job_id = ?", jobID).First(&job).Error

	if err == gorm.ErrRecordNotFound {
		// 从 Nomad 获取作业信息
		nomadJob, err := s.nomadService.GetJob(jobID)
		if err != nil {
			return nil, fmt.Errorf("作业不存在于 Nomad: %w", err)
		}

		// 创建数据库记录 - 解引用指针
		job = models.Job{
			JobID:       *nomadJob.ID,
			Name:        *nomadJob.Name,
			Type:        *nomadJob.Type,
			Priority:    *nomadJob.Priority,
			Datacenters: nomadJob.Datacenters,
			Status:      models.JobStatusRunning,
			NomadStatus: *nomadJob.Status,
		}
		if err := s.db.Create(&job).Error; err != nil {
			return nil, err
		}
	}

	return &job, nil
}

// GetJobLogs 获取作业日志
func (s *JobService) GetJobLogs(jobID uint, taskName string, allocID string, offset int, limit int) ([]string, error) {
	if s.nomadService == nil {
		return nil, errors.New("Nomad service not available")
	}

	// 如果没有指定 allocID，获取最新的分配
	if allocID == "" {
		job, err := s.Get(jobID)
		if err != nil {
			return nil, err
		}

		allocs, err := s.nomadService.GetJobAllocations(job.JobID)
		if err != nil {
			return nil, fmt.Errorf("获取作业分配失败: %w", err)
		}

		// 找到最新运行的分配
		for _, alloc := range allocs {
			if alloc.ClientStatus == "running" {
				allocID = alloc.ID
				break
			}
		}

		// 如果没有运行中的，使用第一个
		if allocID == "" && len(allocs) > 0 {
			allocID = allocs[0].ID
		}

		if allocID == "" {
			return []string{}, nil // 没有分配，返回空日志
		}
	}

	// 如果没有指定任务名，使用默认任务名
	if taskName == "" {
		taskName = "main"
	}

	// 获取分配信息
	allocInfo, _, err := s.nomadService.client.Allocations().Info(allocID, &api.QueryOptions{})
	if err != nil {
		return nil, fmt.Errorf("获取分配信息失败: %w", err)
	}

	// 返回日志查看提示
	logs := []string{
		fmt.Sprintf("作业: %s", allocInfo.JobID),
		fmt.Sprintf("分配ID: %s", allocInfo.ID),
		fmt.Sprintf("任务组: %s", allocInfo.TaskGroup),
		fmt.Sprintf("客户端状态: %s", allocInfo.ClientStatus),
		"",
		"日志查看提示:",
		"1. 使用 Nomad CLI: nomad alloc logs " + allocID + " " + taskName,
		"2. 使用 Nomad UI: http://" + s.nomadService.client.Address() + "/ui/jobs/" + allocInfo.JobID,
	}

	return logs, nil
}

// StreamJobLogs 流式获取作业日志（用于 WebSocket）
func (s *JobService) StreamJobLogs(jobID uint, taskName string, allocID string) (string, <-chan string, error) {
	// 简化实现，返回一个关闭的通道
	logCh := make(chan string)
	close(logCh)

	return "", logCh, errors.New("日志流式功能暂不支持，请使用 Nomad UI 或 CLI 查看日志")
}
