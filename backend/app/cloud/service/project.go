package service

import (
	"errors"

	"bdc/cloud-manager/app/cloud/models"

	"gorm.io/gorm"
)

// ProjectService 项目空间服务
type ProjectService struct {
	db *gorm.DB
}

// NewProjectService 创建项目空间服务
func NewProjectService(db *gorm.DB) *ProjectService {
	return &ProjectService{db: db}
}

// List 获取项目列表
func (s *ProjectService) List(page, pageSize int, keyword, status string, ownerID uint) ([]*models.Project, int64, error) {
	var projects []*models.Project
	var total int64

	query := s.db.Model(&models.Project{})

	if keyword != "" {
		query = query.Where("name LIKE ? OR display_name LIKE ? OR description LIKE ?",
			"%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if ownerID > 0 {
		query = query.Where("owner_id = ?", ownerID)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Owner").Offset(offset).Limit(pageSize).Find(&projects).Error; err != nil {
		return nil, 0, err
	}

	return projects, total, nil
}

// Get 获取项目详情
func (s *ProjectService) Get(id uint) (*models.Project, error) {
	var project models.Project
	if err := s.db.Preload("Owner").First(&project, id).Error; err != nil {
		return nil, err
	}
	return &project, nil
}

// GetWithStats 获取项目详情及统计信息
func (s *ProjectService) GetWithStats(id uint) (*models.Project, error) {
	var project models.Project
	if err := s.db.Preload("Owner").First(&project, id).Error; err != nil {
		return nil, err
	}

	// 统计 VM 数量
	var vmCount, jobCount, runningJobsCount int64
	s.db.Model(&models.VM{}).Where("project_id = ?", id).Count(&vmCount)
	project.VMCount = int(vmCount)

	// 统计 Job 数量
	s.db.Model(&models.Job{}).Where("project_id = ?", id).Count(&jobCount)
	project.JobCount = int(jobCount)

	// 统计运行中的 Job
	s.db.Model(&models.Job{}).Where("project_id = ? AND status = ?", id, models.JobStatusRunning).Count(&runningJobsCount)
	project.RunningJobs = int(runningJobsCount)

	return &project, nil
}

// Create 创建项目
func (s *ProjectService) Create(name, displayName, description string, ownerID uint) (*models.Project, error) {
	// 检查项目名是否存在
	var count int64
	if err := s.db.Model(&models.Project{}).Where("name = ?", name).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, errors.New("项目名称已存在")
	}

	// 验证所有者存在
	var owner models.User
	if err := s.db.First(&owner, ownerID).Error; err != nil {
		return nil, errors.New("用户不存在")
	}

	project := &models.Project{
		Name:        name,
		DisplayName: displayName,
		Description: description,
		OwnerID:     ownerID,
		Status:      models.ProjectStatusActive,
	}

	if err := s.db.Create(project).Error; err != nil {
		return nil, err
	}

	return project, nil
}

// Update 更新项目
func (s *ProjectService) Update(id uint, displayName, description, status string) error {
	updates := make(map[string]interface{})

	if displayName != "" {
		updates["display_name"] = displayName
	}
	if description != "" {
		updates["description"] = description
	}
	if status != "" {
		updates["status"] = status
	}

	return s.db.Model(&models.Project{}).Where("id = ?", id).Updates(updates).Error
}

// Delete 删除项目
func (s *ProjectService) Delete(id uint) error {
	// 检查是否有关联资源
	var vmCount, jobCount, portCount int64

	s.db.Model(&models.VM{}).Where("project_id = ?", id).Count(&vmCount)
	s.db.Model(&models.Job{}).Where("project_id = ?", id).Count(&jobCount)
	s.db.Model(&models.PortForward{}).Where("project_id = ?", id).Count(&portCount)

	if vmCount > 0 || jobCount > 0 || portCount > 0 {
		return errors.New("项目下还有关联资源，无法删除")
	}

	return s.db.Delete(&models.Project{}, id).Error
}

// GetProjectsByUser 获取用户的项目列表
func (s *ProjectService) GetProjectsByUser(userID uint) ([]*models.Project, error) {
	var projects []*models.Project

	// 获取用户拥有的项目
	if err := s.db.Where("owner_id = ?", userID).Find(&projects).Error; err != nil {
		return nil, err
	}

	return projects, nil
}

// GetResourceStats 获取项目资源统计
func (s *ProjectService) GetResourceStats(projectID uint) (*ProjectStats, error) {
	stats := &ProjectStats{}

	// VM 统计
	s.db.Model(&models.VM{}).Where("project_id = ?", projectID).Count(&stats.VMCount)
	s.db.Model(&models.VM{}).Where("project_id = ? AND status = ?", projectID, models.VMStatusRunning).Count(&stats.RunningVMs)

	// Job 统计
	s.db.Model(&models.Job{}).Where("project_id = ?", projectID).Count(&stats.JobCount)
	s.db.Model(&models.Job{}).Where("project_id = ? AND status = ?", projectID, models.JobStatusRunning).Count(&stats.RunningJobs)

	// 端口转发统计
	s.db.Model(&models.PortForward{}).Where("project_id = ?", projectID).Count(&stats.PortCount)

	return stats, nil
}

// ProjectStats 项目资源统计
type ProjectStats struct {
	VMCount      int64 `json:"vm_count"`
	RunningVMs   int64 `json:"running_vms"`
	JobCount     int64 `json:"job_count"`
	RunningJobs  int64 `json:"running_jobs"`
	PortCount    int64 `json:"port_count"`
}
