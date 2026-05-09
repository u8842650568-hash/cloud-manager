package service

import (
	"fmt"
	"time"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"

	"gorm.io/gorm"
)

// FlavorService 规格服务
type FlavorService struct {
	db *gorm.DB
}

// NewFlavorService 创建规格服务
func NewFlavorService(db *gorm.DB) *FlavorService {
	svc := &FlavorService{db: db}
	svc.ensureDefaults()
	return svc
}

// List 获取规格列表
func (s *FlavorService) List(req dto.FlavorListRequest) ([]models.Flavor, int64, error) {
	var flavors []models.Flavor
	var total int64

	query := s.db.Model(&models.Flavor{})
	if req.Keyword != "" {
		query = query.Where("name LIKE ? OR display_name LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}
	if req.Enabled != nil {
		query = query.Where("enabled = ?", *req.Enabled)
	}

	query.Count(&total)
	if err := query.Order("sort_order ASC, id ASC").
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		Find(&flavors).Error; err != nil {
		return nil, 0, err
	}
	return flavors, total, nil
}

// ListEnabled 获取所有启用的规格（用于 VM 创建/变更选择）
func (s *FlavorService) ListEnabled() ([]models.Flavor, error) {
	var flavors []models.Flavor
	if err := s.db.Where("enabled = ?", true).Order("sort_order ASC, id ASC").Find(&flavors).Error; err != nil {
		return nil, err
	}
	return flavors, nil
}

// Get 获取单个规格
func (s *FlavorService) Get(id uint) (*models.Flavor, error) {
	var flavor models.Flavor
	if err := s.db.First(&flavor, id).Error; err != nil {
		return nil, err
	}
	return &flavor, nil
}

// Create 创建规格
func (s *FlavorService) Create(req dto.FlavorCreateRequest) (*models.Flavor, error) {
	flavor := models.Flavor{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		CPU:         req.CPU,
		Memory:      req.Memory,
		Description: req.Description,
		SortOrder:   req.SortOrder,
		Enabled:     true,
	}
	if req.Enabled != nil {
		flavor.Enabled = *req.Enabled
	}
	if err := s.db.Create(&flavor).Error; err != nil {
		return nil, fmt.Errorf("创建规格失败: %w", err)
	}
	return &flavor, nil
}

// Update 更新规格
func (s *FlavorService) Update(id uint, req dto.FlavorUpdateRequest) (*models.Flavor, error) {
	flavor, err := s.Get(id)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.DisplayName != "" {
		updates["display_name"] = req.DisplayName
	}
	if req.CPU > 0 {
		updates["cpu"] = req.CPU
	}
	if req.Memory > 0 {
		updates["memory"] = req.Memory
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}

	if len(updates) > 0 {
		if err := s.db.Model(flavor).Updates(updates).Error; err != nil {
			return nil, fmt.Errorf("更新规格失败: %w", err)
		}
	}
	return s.Get(id)
}

// Delete 删除规格
func (s *FlavorService) Delete(id uint) error {
	// Check if any VMs are using this flavor
	var count int64
	s.db.Model(&models.VM{}).Where("flavor_id = ? AND deleted_at IS NULL", id).Count(&count)
	if count > 0 {
		return fmt.Errorf("该规格已被 %d 台虚拟机使用，无法删除", count)
	}
	return s.db.Delete(&models.Flavor{}, id).Error
}

// GetVMCount 获取使用该规格的 VM 数量
func (s *FlavorService) GetVMCount(flavorID uint) int64 {
	var count int64
	s.db.Model(&models.VM{}).Where("flavor_id = ? AND deleted_at IS NULL", flavorID).Count(&count)
	return count
}

// ToResponse 转换为响应格式
func (s *FlavorService) ToResponse(flavor *models.Flavor) *dto.FlavorResponse {
	resp := &dto.FlavorResponse{
		ID:          flavor.ID,
		Name:        flavor.Name,
		DisplayName: flavor.DisplayName,
		CPU:         flavor.CPU,
		Memory:      flavor.Memory,
		Description: flavor.Description,
		SortOrder:   flavor.SortOrder,
		Enabled:     flavor.Enabled,
		VMCount:     s.GetVMCount(flavor.ID),
		CreatedAt:   flavor.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   flavor.UpdatedAt.Format(time.RFC3339),
	}
	if flavor.Memory >= 1024 {
		resp.MemoryGB = fmt.Sprintf("%.1f GB", float64(flavor.Memory)/1024)
	} else {
		resp.MemoryGB = fmt.Sprintf("%d MB", flavor.Memory)
	}
	return resp
}

// ensureDefaults 自动初始化默认规格（仅在表为空时执行）
func (s *FlavorService) ensureDefaults() {
	var count int64
	s.db.Model(&models.Flavor{}).Count(&count)
	if count > 0 {
		return
	}

	defaults := []models.Flavor{
		{Name: "standard-1c1g", DisplayName: "标准型 1C1G", CPU: 1, Memory: 1024, SortOrder: 1},
		{Name: "standard-1c2g", DisplayName: "标准型 1C2G", CPU: 1, Memory: 2048, SortOrder: 2},
		{Name: "standard-2c4g", DisplayName: "标准型 2C4G", CPU: 2, Memory: 4096, SortOrder: 3},
		{Name: "standard-2c8g", DisplayName: "标准型 2C8G", CPU: 2, Memory: 8192, SortOrder: 4},
		{Name: "standard-4c8g", DisplayName: "标准型 4C8G", CPU: 4, Memory: 8192, SortOrder: 5},
		{Name: "standard-4c16g", DisplayName: "标准型 4C16G", CPU: 4, Memory: 16384, SortOrder: 6},
		{Name: "standard-8c16g", DisplayName: "标准型 8C16G", CPU: 8, Memory: 16384, SortOrder: 7},
		{Name: "standard-8c32g", DisplayName: "标准型 8C32G", CPU: 8, Memory: 32768, SortOrder: 8},
		{Name: "compute-4c4g", DisplayName: "计算型 4C4G", CPU: 4, Memory: 4096, SortOrder: 10},
		{Name: "compute-8c8g", DisplayName: "计算型 8C8G", CPU: 8, Memory: 8192, SortOrder: 11},
		{Name: "memory-2c16g", DisplayName: "内存型 2C16G", CPU: 2, Memory: 16384, SortOrder: 20},
		{Name: "memory-4c32g", DisplayName: "内存型 4C32G", CPU: 4, Memory: 32768, SortOrder: 21},
	}
	for i := range defaults {
		defaults[i].Enabled = true
	}
	s.db.Create(&defaults)
	fmt.Printf("Initialized %d default flavors\n", len(defaults))
}
