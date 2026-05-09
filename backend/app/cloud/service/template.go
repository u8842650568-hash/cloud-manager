package service

import (
	"errors"

	"bdc/cloud-manager/app/cloud/models"
	"gorm.io/gorm"
)

// TemplateService 虚拟机模板服务
type TemplateService struct {
	db *gorm.DB
}

// NewTemplateService 创建模板服务
func NewTemplateService(db *gorm.DB) *TemplateService {
	return &TemplateService{db: db}
}

// List 获取模板列表
func (s *TemplateService) List(page, pageSize int, keyword, status, category string) ([]*models.VMTemplate, int64, error) {
	var templates []*models.VMTemplate
	var total int64

	query := s.db.Model(&models.VMTemplate{})

	if keyword != "" {
		query = query.Where("name LIKE ? OR display_name LIKE ?",
			"%"+keyword+"%", "%"+keyword+"%")
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if category != "" {
		query = query.Where("category = ?", category)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Offset(offset).Limit(pageSize).Find(&templates).Error; err != nil {
		return nil, 0, err
	}

	return templates, total, nil
}

// Get 获取模板详情
func (s *TemplateService) Get(id uint) (*models.VMTemplate, error) {
	var template models.VMTemplate
	if err := s.db.First(&template, id).Error; err != nil {
		return nil, err
	}
	return &template, nil
}

// Create 创建模板
func (s *TemplateService) Create(name, displayName, description, category string,
	cpu, memory, diskSize int, diskPath, imageFormat, networkMode, bridge string, uefiEnabled bool) (*models.VMTemplate, error) {

	// 检查模板名是否存在
	var count int64
	if err := s.db.Model(&models.VMTemplate{}).Where("name = ?", name).Count(&count).Error; err != nil {
		return nil, err
	 }
	if count > 0 {
		return nil, errors.New("模板名称已存在")
	 }

	// 设置默认网络配置
	if networkMode == "" {
	 networkMode = models.NetworkModeBridge
	}
	if bridge == "" {
        bridge = "virbr0"
	 }

	template := &models.VMTemplate{
        Name:         name,
        DisplayName:  displayName,
        Description:  description,
        Category:     category,
        CPU:          cpu,
        Memory:       memory,
        DiskSize:     diskSize,
        DiskPath:     diskPath,
        ImageFormat:  imageFormat,
        UEFIEnabled:  uefiEnabled,
        NetworkMode:  networkMode,
        Bridge:       bridge,
        Status:       models.TemplateStatusActive,
    }

    if err := s.db.Create(template).Error; err != nil {
        return nil, err
    }
    return template, nil
}

// Update 更新模板
func (s *TemplateService) Update(id uint, displayName, description string) error {
	updates := make(map[string]interface{})

	if displayName != "" {
		updates["display_name"] = displayName
	}
	if description != "" {
		updates["description"] = description
	}

	return s.db.Model(&models.VMTemplate{}).Where("id = ?", id).Updates(updates).Error
}

// Delete 删除模板
func (s *TemplateService) Delete(id uint) error {
	// 检查是否有虚拟机使用该模板
	var count int64
	if err := s.db.Model(&models.VM{}).Where("template_id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return errors.New("模板正在被使用，无法删除")
	}

	return s.db.Delete(&models.VMTemplate{}, id).Error
}

// IncrementUsageCount 增加使用计数
func (s *TemplateService) IncrementUsageCount(id uint) error {
	return s.db.Model(&models.VMTemplate{}).Where("id = ?", id).
		UpdateColumn("vm_count", gorm.Expr("vm_count + 1")).Error
}
