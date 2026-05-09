package service

import (
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"strings"

	"bdc/cloud-manager/app/cloud/models"
	"gorm.io/gorm"
)

// PortForwardService 端口转发服务
type PortForwardService struct {
	db          *gorm.DB
	agentClient *AgentClient
}

// NewPortForwardService 创建端口转发服务
func NewPortForwardService(db *gorm.DB, agentClient *AgentClient) *PortForwardService {
	return &PortForwardService{db: db, agentClient: agentClient}
}

// List 获取端口转发列表
func (s *PortForwardService) List(projectID uint, vmID, jobID uint, page, pageSize int, nodeName, status, keyword string) ([]*models.PortForward, int64, error) {
	var ports []*models.PortForward
	var total int64

	query := s.db.Model(&models.PortForward{})

	if projectID > 0 {
		query = query.Where("project_id = ?", projectID)
	}

	if vmID > 0 {
		query = query.Where("vm_id = ?", vmID)
	}

	if jobID > 0 {
		query = query.Where("job_id = ?", jobID)
	}

	if nodeName != "" {
		query = query.Where("node_name = ?", nodeName)
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if keyword != "" {
		query = query.Where("name LIKE ? OR target_ip LIKE ? OR description LIKE ?",
			"%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Project").Preload("VM").
		Offset(offset).Limit(pageSize).Order("id DESC").Find(&ports).Error; err != nil {
		return nil, 0, err
	}

	return ports, total, nil
}

// Get 获取端口转发详情
func (s *PortForwardService) Get(id uint) (*models.PortForward, error) {
	var port models.PortForward
	if err := s.db.Preload("Project").Preload("VM").First(&port, id).Error; err != nil {
		return nil, err
	}
	return &port, nil
}

// Create 创建端口转发
func (s *PortForwardService) Create(name, protocol string, externalPort, internalPort int,
	targetIP string, projectID, vmID, jobID, creatorID uint, description string) (*models.PortForward, error) {

	// 默认协议为 tcp
	if protocol == "" {
		protocol = "tcp"
	}

	// 检查端口是否被占用（使用 Unscoped 包含软删除记录）
	var existing models.PortForward
	if err := s.db.Unscoped().Where("external_port = ?", externalPort).First(&existing).Error; err == nil {
		// 找到已存在的记录
		if existing.DeletedAt.Valid {
			// 软删除的记录 - 硬删除以释放端口
			s.db.Unscoped().Delete(&existing)
		} else {
			return nil, errors.New("端口已被占用")
		}
	}

	// 检查同一 VM 的同一内部端口是否已被映射
	if vmID > 0 {
		var dupCount int64
		s.db.Model(&models.PortForward{}).Where("vm_id = ? AND internal_port = ? AND status = ?", vmID, internalPort, models.PortStatusActive).Count(&dupCount)
		if dupCount > 0 {
			return nil, fmt.Errorf("该虚拟机的端口 %d 已被映射，不可重复映射", internalPort)
		}
	}

	// 确定 node_name：通过关联的 VM 获取
	var nodeName string
	if vmID > 0 {
		var vm models.VM
		if err := s.db.First(&vm, vmID).Error; err != nil {
			return nil, fmt.Errorf("查找虚拟机失败: %w", err)
		}
		nodeName = vm.NodeName
		// 如果 targetIP 为空，使用 VM 的 IP
		if targetIP == "" {
			targetIP = vm.IPAddress
		}
	}

	// 处理指针类型
	var vmIDPtr, jobIDPtr *uint
	if vmID > 0 {
		vmIDPtr = &vmID
	}
	if jobID > 0 {
		jobIDPtr = &jobID
	}

	port := &models.PortForward{
		Name:         name,
		Protocol:     protocol,
		ExternalPort: externalPort,
		InternalPort: internalPort,
		TargetIP:     targetIP,
		ProjectID:    projectID,
		VMID:         vmIDPtr,
		JobID:        jobIDPtr,
		CreatorID:    creatorID,
		Status:       models.PortStatusActive,
		NodeName:     nodeName,
		Synced:       false,
		Description:  description,
	}

	if err := s.db.Create(port).Error; err != nil {
		return nil, err
	}

	// 实际执行 iptables 规则
	if err := s.applyRule(port); err != nil {
		s.db.Delete(port)
		return nil, fmt.Errorf("应用端口转发规则失败: %w", err)
	}

	return port, nil
}

// Update 更新端口转发（启用/禁用）
func (s *PortForwardService) Update(id uint, description, status string) error {
	port, err := s.Get(id)
	if err != nil {
		return err
	}

	updates := make(map[string]interface{})
	if description != "" {
		updates["description"] = description
	}

	if status != "" && status != port.Status {
		switch status {
		case models.PortStatusDisabled:
			// 禁用：移除 iptables 规则
			if err := s.removeRule(port); err != nil {
				return fmt.Errorf("移除端口转发规则失败: %w", err)
			}
			updates["status"] = status
			updates["synced"] = false
		case models.PortStatusActive:
			// 启用：添加 iptables 规则
			if err := s.applyRule(port); err != nil {
				return fmt.Errorf("应用端口转发规则失败: %w", err)
			}
			updates["status"] = status
		}
	}

	if len(updates) > 0 {
		return s.db.Model(&models.PortForward{}).Where("id = ?", id).Updates(updates).Error
	}
	return nil
}

// Delete 删除端口转发
func (s *PortForwardService) Delete(id uint) error {
	port, err := s.Get(id)
	if err != nil {
		return err
	}

	// 如果是 active 状态，先移除 iptables 规则
	if port.Status == models.PortStatusActive {
		if err := s.removeRule(port); err != nil {
			fmt.Printf("Warning: failed to remove iptables rule for port %d: %v\n", port.ExternalPort, err)
		}
	}

	return s.db.Delete(port).Error
}

// applyRule 在目标节点上应用 iptables DNAT 规则
func (s *PortForwardService) applyRule(port *models.PortForward) error {
	if port.NodeName == "" {
		return errors.New("节点名称为空，无法应用端口转发规则")
	}
	if s.agentClient == nil {
		return errors.New("Agent 客户端未初始化")
	}

	if err := s.agentClient.PortForwardAdd(
		port.NodeName, port.Protocol,
		port.ExternalPort, port.TargetIP, port.InternalPort,
	); err != nil {
		return err
	}

	// 更新同步状态
	return s.db.Model(port).Updates(map[string]interface{}{
		"synced": true,
	}).Error
}

// removeRule 从目标节点移除 iptables DNAT 规则
func (s *PortForwardService) removeRule(port *models.PortForward) error {
	if port.NodeName == "" {
		return nil // 没有节点信息，跳过
	}
	if s.agentClient == nil {
		return errors.New("Agent 客户端未初始化")
	}

	if err := s.agentClient.PortForwardRemove(
		port.NodeName, port.Protocol,
		port.ExternalPort, port.TargetIP, port.InternalPort,
	); err != nil {
		return err
	}

	return s.db.Model(port).Update("synced", false).Error
}

// CheckPortAvailable 检查端口是否可用
func (s *PortForwardService) CheckPortAvailable(port int) (bool, error) {
	// 检查端口范围是否在 1000-65535
	if port < 1000 || port > 65535 {
		return false, nil
	}

	var count int64
	if err := s.db.Model(&models.PortForward{}).Where("external_port = ?", port).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}

	// 检查本地端口是否被系统占用
	cmd := exec.Command("ss", "-tlnp")
	output, _ := cmd.Output()
	if strings.Contains(string(output), ":"+strconv.Itoa(port)+" ") {
		return false, nil
	}

	return true, nil
}

// GetAvailablePort 获取可用端口
func (s *PortForwardService) GetAvailablePort() (int, error) {
	for port := 1000; port <= 65535; port++ {
		available, err := s.CheckPortAvailable(port)
		if err != nil {
			return 0, err
		}
		if available {
			return port, nil
		}
	}
	return 0, errors.New("没有可用端口")
}

// SyncAll 同步所有端口转发规则到系统
func (s *PortForwardService) SyncAll() error {
	var ports []*models.PortForward
	if err := s.db.Where("status = ? AND (synced = ? OR synced IS NULL)", models.PortStatusActive, false).Find(&ports).Error; err != nil {
		return err
	}

	for _, port := range ports {
		if err := s.applyRule(port); err != nil {
			fmt.Printf("Warning: failed to sync port forward %d: %v\n", port.ExternalPort, err)
		}
	}
	return nil
}

// SyncByVMID 当 VM IP 变化时，更新该 VM 关联的所有活跃端口映射规则
func (s *PortForwardService) SyncByVMID(vmID uint, oldIP, newIP string) {
	if vmID == 0 || oldIP == "" || newIP == "" || oldIP == newIP {
		return
	}

	var ports []*models.PortForward
	if err := s.db.Where("vm_id = ? AND status = ?", vmID, models.PortStatusActive).Find(&ports).Error; err != nil {
		log.Printf("PortForward SyncByVMID: query failed for vm_id=%d: %v", vmID, err)
		return
	}

	if len(ports) == 0 {
		return
	}

	log.Printf("PortForward SyncByVMID: vm_id=%d IP changed %s → %s, updating %d port forwards",
		vmID, oldIP, newIP, len(ports))

	for _, port := range ports {
		// 1. 移除旧 iptables 规则（使用旧 IP）
		if s.agentClient != nil && port.NodeName != "" {
			if err := s.agentClient.PortForwardRemove(
				port.NodeName, port.Protocol,
				port.ExternalPort, oldIP, port.InternalPort,
			); err != nil {
				log.Printf("  Warning: remove old rule port %d failed: %v", port.ExternalPort, err)
			}
		}

		// 2. 更新数据库 target_ip
		if err := s.db.Model(port).Updates(map[string]interface{}{
			"target_ip": newIP,
			"synced":    false,
		}).Error; err != nil {
			log.Printf("  Warning: update DB port %d failed: %v", port.ExternalPort, err)
			continue
		}

		// 3. 应用新 iptables 规则（使用新 IP）
		port.TargetIP = newIP
		if err := s.applyRule(port); err != nil {
			log.Printf("  Warning: apply new rule port %d failed: %v", port.ExternalPort, err)
		}
	}
}
