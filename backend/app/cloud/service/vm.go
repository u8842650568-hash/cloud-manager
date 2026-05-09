package service

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"


	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/config"
	"github.com/hashicorp/nomad/api"
	"gorm.io/gorm"
)

// VMService 虚拟机服务
type VMService struct {
	db           *gorm.DB
	libvirt      *LibvirtService
	imageService *ImageService
	agentClient  *AgentClient
	nomadService *NomadService
	nodeName     string
}

// NewVMService 创建虚拟机服务
func NewVMService(db *gorm.DB, nomadService *NomadService) *VMService {
	nodeName := ""
	if config.C != nil && config.C.Libvirt.NodeName != "" {
		nodeName = config.C.Libvirt.NodeName
	}

	svc := &VMService{
		db:           db,
		libvirt:      NewLibvirtService(),
		imageService: NewImageService(db),
		nomadService: nomadService,
		nodeName:     nodeName,
	}

	// Try to initialize agent client (optional - may not be configured)
	if config.C != nil && len(config.C.Agent.Nodes) > 0 {
		client, err := NewAgentClient()
		if err != nil {
			fmt.Printf("Warning: Agent client not available: %v\n", err)
		} else {
			svc.agentClient = client
			fmt.Printf("Agent client initialized with %d nodes\n", len(config.C.Agent.Nodes))
		}
	}

	return svc
}

// getAgent returns the agent client, or nil if not configured
func (s *VMService) getAgent() *AgentClient {
	return s.agentClient
}

// isLocalNode checks if the given node should be handled locally
func (s *VMService) isLocalNode(nodeName string) bool {
	return s.IsLocalNode(nodeName)
}

// IsLocalNode exported version of isLocalNode
func (s *VMService) IsLocalNode(nodeName string) bool {
	if nodeName == "" || nodeName == s.nodeName {
		return true
	}
	if s.agentClient == nil || !s.agentClient.HasNode(nodeName) {
		return true // fallback to local if agent not configured for this node
	}
	return false
}

// List 获取虚拟机列表
func (s *VMService) List(projectID uint, page, pageSize int, keyword, status string) ([]*models.VM, int64, error) {
	var vms []*models.VM
	var total int64

	query := s.db.Model(&models.VM{})

	if projectID > 0 {
		query = query.Where("project_id = ?", projectID)
	}

	if keyword != "" {
		query = query.Where("name LIKE ?", "%"+keyword+"%")
	}

	if status != "" {
		query = query.Where("status = ?", status)
	} else {
		// 默认排除回收站中的虚拟机
		query = query.Where("status != ?", models.VMStatusPendingDelete)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Preload("Project").Preload("Creator").Preload("Template").Preload("Image").Preload("Disks").
		Offset(offset).Limit(pageSize).Find(&vms).Error; err != nil {
		return nil, 0, err
	}

	return vms, total, nil
}

// Get 获取虚拟机详情
func (s *VMService) Get(id uint) (*models.VM, error) {
	var vm models.VM
	if err := s.db.Preload("Project").Preload("Creator").Preload("Template").Preload("Image").
		Preload("Snapshots").Preload("Disks").Preload("Flavor").First(&vm, id).Error; err != nil {
		return nil, err
	}
	return &vm, nil
}

// Create 创建虚拟机 - 通过 Nomad 调度
// 支持多种源：模板、镜像、ISO
func (s *VMService) Create(req *VMCreateRequest, creatorID uint) (*models.VM, error) {
	if s.nomadService == nil {
		return nil, errors.New("Nomad 服务不可用，无法创建虚拟机")
	}

	// 1. 验证源选择（必须且只能设置一个）
	sourceCount := 0
	if req.TemplateID > 0 {
		sourceCount++
	}
	if req.ImageID > 0 {
		sourceCount++
	}

	if sourceCount != 1 {
		return nil, errors.New("必须选择一个镜像源")
	}

	var backingFile string
	var template models.VMTemplate

	// 2. 根据源类型获取 backing file 路径或 ISO 路径
	switch {
	case req.TemplateID > 0:
		if err := s.db.First(&template, req.TemplateID).Error; err != nil {
			return nil, errors.New("模板不存在")
		}
		if template.Status != models.TemplateStatusActive {
			return nil, errors.New("模板未激活")
		}
		backingFile = template.DiskPath
		if req.CPU == 0 {
			req.CPU = template.CPU
		}
		if req.Memory == 0 {
			req.Memory = template.Memory
		}
		if req.DiskSize == 0 {
			req.DiskSize = template.DiskSize
		}
		if req.NetworkMode == "" {
			req.NetworkMode = template.NetworkMode
		}
		if req.Bridge == "" {
			req.Bridge = template.Bridge
		}

	case req.ImageID > 0:
		image, err := s.imageService.GetByID(req.ImageID)
		if err != nil {
			return nil, errors.New("镜像不存在")
		}
		if image.Status != models.ImageStatusActive {
			return nil, errors.New("镜像未激活")
		}
		if image.Category != models.ImageCategoryBase {
			return nil, errors.New("只能使用基础镜像创建虚拟机")
		}
		// Use RBD path for Ceph storage if available
		if req.StorageType == "ceph-rbd" && image.RbdSynced && image.RbdPath != "" {
			backingFile = image.RbdPath
		} else {
			backingFile = image.Path
		}
	}

	// Resolve flavor if specified
	var flavorID *uint
	if req.FlavorID > 0 {
		var flavor models.Flavor
		if err := s.db.First(&flavor, req.FlavorID).Error; err != nil {
			return nil, fmt.Errorf("规格不存在: %w", err)
		}
		if !flavor.Enabled {
			return nil, fmt.Errorf("规格 %s 已停用", flavor.DisplayName)
		}
		req.CPU = flavor.CPU
		req.Memory = flavor.Memory
		flavorID = &flavor.ID
	}

	// Ensure defaults when not inherited from template
	if req.CPU == 0 {
		req.CPU = 2
	}
	if req.Memory == 0 {
		req.Memory = 2048 // MB
	}
	if req.DiskSize == 0 {
		req.DiskSize = 50 // GB
	}

	// 3. 生成唯一的 VM 名称
	sanitizedName := sanitizeName(req.Name)
	libvirtName := fmt.Sprintf("cm-%s-%d", sanitizedName, time.Now().Unix())
	uuid := generateUUID()

	// 3.1 确定主机名
	hostname := req.Hostname
	if hostname == "" {
		hostname = libvirtName
	} else {
		hostname = sanitizeHostname(hostname)
	}

	// 4. 预生成 cloud-init 数据
	var cloudInitUserData, cloudInitMetaData string
	if req.RootPassword != "" {
		var autoMountDisks []AutoMountDisk
		devices := []string{"vdb", "vdc", "vdd"}
		for i, dd := range req.DataDisks {
			if dd.AutoMount {
				mountPath := dd.MountPath
				if mountPath == "" {
					mountPath = fmt.Sprintf("/mnt/data%d", i+1)
				}
				autoMountDisks = append(autoMountDisks, AutoMountDisk{
					Device:    devices[i],
					MountPath: mountPath,
					FsType:    "ext4",
				})
			}
		}
		cloudInitConfig := &CloudInitConfig{
			RootPassword:   req.RootPassword,
			UserName:       req.UserName,
			UserPassword:   req.UserPassword,
			HostName:       hostname,
			AutoMountDisks: autoMountDisks,
		}
		cloudInitUserData, cloudInitMetaData = s.buildCloudInitData(libvirtName, cloudInitConfig)
	}

	// 6. 构建 Nomad Job
	// 6.1 Generate project-isolated MAC address
	macAddress := generateProjectMAC(req.ProjectID)
	jobID := fmt.Sprintf("cm-vm-%s-%d", sanitizedName, time.Now().Unix())

	// 6.2 Resolve Nomad node name (consul-204 → nomad-204)
	nomadNodeName := req.NodeName
	if s.nomadService != nil {
		nomadNodeName = s.nomadService.ResolveNodeName(req.NodeName)
	}

	// 6.3 Look up network subnet/gateway for nwfilter
	var subnet, gateway string
	bridge := req.Bridge
	if bridge == "" {
		bridge = "virbr0"
	}
	var network models.Network
	if err := s.db.Where("bridge_name = ?", bridge).First(&network).Error; err == nil {
		subnet = network.Subnet
		gateway = network.Gateway
	}

	// 6.4 Allocate fixed IP and add DHCP host binding (MAC→IP)
	var allocatedIP string
	var networkName string
	if bridge != "virbr0" && s.agentClient != nil {
		netSvc := NewNetworkService(s.db, s.nomadService)
		if ip, err := netSvc.AllocateIP(bridge); err == nil {
			allocatedIP = ip
			// Add DHCP host binding on the target node
			networkName = network.Name
			if networkName != "" && nomadNodeName != "" {
				if err := s.agentClient.DHCPHostAdd(nomadNodeName, networkName, macAddress, allocatedIP); err != nil {
					fmt.Printf("Warning: failed to add DHCP host binding for %s: %v\n", macAddress, err)
				} else {
					fmt.Printf("DHCP binding: %s -> %s on network %s node %s\n", macAddress, allocatedIP, networkName, nomadNodeName)
				}
			}
		} else {
			fmt.Printf("Warning: failed to allocate IP for bridge %s: %v\n", bridge, err)
		}
	}
	if networkName == "" {
		networkName = "default"
	}

	// Build data disk params for Nomad job
	var dataDiskParams []DataDiskParams
	devices := []string{"vdb", "vdc", "vdd"}
	for i, dd := range req.DataDisks {
		dataDiskParams = append(dataDiskParams, DataDiskParams{
			StorageType: req.StorageType,
			SizeGB:      dd.SizeGB,
			Device:      devices[i],
			AutoMount:  dd.AutoMount,
			MountPath:  dd.MountPath,
		})
	}

	jobParams := &VMJobParams{
		JobID:             jobID,
		LibvirtName:       libvirtName,
		Hostname:          hostname,
		CPU:               req.CPU,
		MemoryMB:          req.Memory,
		DiskSizeGB:        req.DiskSize,
		ImagePath:         backingFile,
		StorageType:       req.StorageType,
		NetworkMode:       req.NetworkMode,
		Bridge:            req.Bridge,
		NetworkName:       networkName,
		CloudInitUserData: cloudInitUserData,
		CloudInitMetaData: cloudInitMetaData,
		RootPassword:      req.RootPassword,
		PreferNode:        nomadNodeName,
		ProjectID:         req.ProjectID,
		MACAddress:        macAddress,
		Subnet:            subnet,
		Gateway:           gateway,
		DataDisks:         dataDiskParams,
	}

	nomadJob, err := BuildVMJob(jobParams)
	if err != nil {
		return nil, fmt.Errorf("构建 Nomad Job 失败: %w", err)
	}

	// 7. 提交 Nomad Job
	resp, err := s.nomadService.RegisterJob(nomadJob)
	if err != nil {
		return nil, fmt.Errorf("提交 Nomad Job 失败: %w", err)
	}
	fmt.Printf("VM job %s submitted, eval: %s\n", jobID, resp.EvalID)

	// 8. 保存数据库记录 (status=scheduling, node_name="" until scheduled)
	storageType := req.StorageType
	if storageType == "" {
		storageType = models.StorageTypeLocal
	}

	var diskPath string
	var diskFormat string
	if storageType == models.StorageTypeCephRBD {
		cephCfg := config.C.Ceph
		diskPath = fmt.Sprintf("%s/libvirt-%s", cephCfg.PoolName, libvirtName)
		diskFormat = "rbd"
	} else {
		diskPath = fmt.Sprintf("/opt/nomad/virt/%s.img", libvirtName)
		diskFormat = "qcow2"
	}

	vm := &models.VM{
		Name:        req.Name,
		UUID:        uuid,
		LibvirtName: libvirtName,
		Hostname:    hostname,
		ProjectID:   req.ProjectID,
		CreatorID:   creatorID,
		CPU:         req.CPU,
		Memory:      req.Memory,
		DiskSize:    req.DiskSize * 1024, // GB to MB
		DiskPath:    diskPath,
		StorageType: storageType,
		NetworkMode: req.NetworkMode,
		Bridge:      req.Bridge,
		NomadJobID:  jobID,
		MACAddress:  macAddress,
		IPAddress:   allocatedIP,
		FlavorID:    flavorID,
		Status:      models.VMStatusScheduling,
	}

	if req.TemplateID > 0 {
		vm.TemplateID = &req.TemplateID
	}
	if req.ImageID > 0 {
		vm.ImageID = &req.ImageID
	}

	if err := s.db.Create(vm).Error; err != nil {
		// Clean up: stop the Nomad job
		s.nomadService.StopJob(jobID, true)
		return nil, fmt.Errorf("保存数据库记录失败: %w", err)
	}

	// 9. 保存磁盘记录（路径由 Nomad prepare task 创建）
	systemDisk := &models.VMDisk{
		VMID:        vm.ID,
		DiskType:    "system",
		StorageType: storageType,
		SizeGB:      req.DiskSize,
		DiskPath:    diskPath,
		Device:      "vda",
		Format:      diskFormat,
	}
	s.db.Create(systemDisk)

	// 10. 保存数据盘记录
	for i, dd := range req.DataDisks {
		var ddPath string
		var ddFormat string
		if storageType == models.StorageTypeCephRBD {
			cephCfg := config.C.Ceph
			ddPath = fmt.Sprintf("%s/libvirt-%s-%s", cephCfg.PoolName, libvirtName, devices[i])
			ddFormat = "rbd"
		} else {
			ddPath = fmt.Sprintf("/opt/nomad/virt/%s-%s.img", libvirtName, devices[i])
			ddFormat = "qcow2"
		}
		ddMountPath := dd.MountPath
		if dd.AutoMount && ddMountPath == "" {
			ddMountPath = fmt.Sprintf("/mnt/data%d", i+1)
		}
		dataDisk := &models.VMDisk{
			VMID:        vm.ID,
			DiskType:    "data",
			StorageType: storageType,
			SizeGB:      dd.SizeGB,
			DiskPath:    ddPath,
			Device:      devices[i],
			AutoMount:   dd.AutoMount,
			MountPath:   ddMountPath,
			Format:      ddFormat,
		}
		s.db.Create(dataDisk)
	}

	return vm, nil
}

// CheckSchedulingVMs checks scheduling VMs and updates their status based on Nomad allocation
func (s *VMService) CheckSchedulingVMs() error {
	if s.nomadService == nil {
		return nil
	}

	var vms []*models.VM
	if err := s.db.Where("status = ?", models.VMStatusScheduling).Find(&vms).Error; err != nil {
		return err
	}

	for _, vm := range vms {
		if vm.NomadJobID == "" {
			continue
		}

		allocs, err := s.nomadService.GetJobAllocations(vm.NomadJobID)
		if err != nil {
			fmt.Printf("Warning: failed to get allocations for job %s: %v\n", vm.NomadJobID, err)
			continue
		}

		for _, alloc := range allocs {
			if alloc.ClientStatus == "running" {
				// Job is running - get node name from Nomad
				nodeName := s.getNodeNameFromAlloc(alloc.NodeID)
				s.db.Model(vm).Updates(map[string]interface{}{
					"node_name": nodeName,
					"status":    models.VMStatusRunning,
				})
				fmt.Printf("VM %s scheduled on node %s\n", vm.Name, nodeName)
				break
			}
			if alloc.ClientStatus == "failed" {
				s.db.Model(vm).Updates(map[string]interface{}{
					"status": models.VMStatusError,
				})
				fmt.Printf("VM %s scheduling failed\n", vm.Name)
				break
			}
		}
	}

	return nil
}

// getNodeNameFromAlloc resolves a Nomad node ID to a hostname
func (s *VMService) getNodeNameFromAlloc(nodeID string) string {
	if s.nomadService == nil || nodeID == "" {
		return ""
	}
	node, err := s.nomadService.GetNode(nodeID)
	if err != nil {
		return nodeID // fallback to ID
	}
	return node.Name
}

// VMCreateRequest 创建虚拟机请求（从 DTO 移到这里以供内部使用）
type VMCreateRequest struct {
	Name             string
	ProjectID        uint
	Hostname         string
	TemplateID       uint
	ImageID          uint
	CPU              int
	Memory           int
	DiskSize         int
	StorageType      string // "local" or "ceph-rbd", default "local"
	NetworkMode      string
	Bridge           string
	NodeName         string // Target node for multi-node deployment
	FlavorID         uint   // 优先使用规格ID
	DataDisks        []dto.DataDiskCreateInfo // 可选数据盘

	// Account configuration / 账户配置
	RootPassword string
	UserName     string
	UserPassword string
}

// CloudInitConfig cloud-init 配置
type CloudInitConfig struct {
	RootPassword   string
	UserName       string
	UserPassword   string
	HostName       string
	AutoMountDisks []AutoMountDisk
	InstanceID     string // 可选：自定义 instance-id（区别于 libvirtName，用于触发 cloud-init 重跑）
	NoReboot       bool   // true = 不添加 power_state: reboot
}

// AutoMountDisk 自动挂载磁盘信息
type AutoMountDisk struct {
	Device    string // vdb, vdc, ...
	MountPath string // /mnt/data1, /mnt/data2, ...
	FsType    string // ext4
}

// Start 启动虚拟机
func (s *VMService) Start(id uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	// 同步状态
	if err := s.SyncStatus(vm); err != nil {
		return err
	}

	// 如果已经在运行，直接返回
	if vm.Status == models.VMStatusRunning {
		return nil
	}

	// Nomad-managed VM: rebuild job with current specs
	if vm.NomadJobID != "" && s.nomadService != nil {
		if err := s.startNomadVM(vm); err != nil {
			return fmt.Errorf("启动虚拟机失败(Nomad): %w", err)
		}
		return s.db.Model(vm).Update("status", models.VMStatusRunning).Error
	}

	// 根据节点选择本地或远程 (legacy virsh mode)
	if !s.isLocalNode(vm.NodeName) {
		if err := s.agentClient.StartVM(vm.NodeName, vm.LibvirtName); err != nil {
			return fmt.Errorf("启动虚拟机失败: %w", err)
		}
	} else {
		if err := s.libvirt.StartVM(vm.LibvirtName); err != nil {
			return fmt.Errorf("启动虚拟机失败: %w", err)
		}
	}

	// 更新状态
	return s.db.Model(vm).Update("status", models.VMStatusRunning).Error
}

// UpdateSpecs updates VM specs (flavor change) when VM is stopped
func (s *VMService) UpdateSpecs(id uint, flavorID uint, cpu int, memory int) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}
	if vm.Status != models.VMStatusStopped && vm.Status != models.VMStatusCreated {
		return fmt.Errorf("只能修改停止状态的虚拟机")
	}

	updates := map[string]interface{}{}

	if flavorID > 0 {
		var flavor models.Flavor
		if err := s.db.First(&flavor, flavorID).Error; err != nil {
			return fmt.Errorf("规格不存在: %w", err)
		}
		if !flavor.Enabled {
			return fmt.Errorf("规格 %s 已停用", flavor.DisplayName)
		}
		updates["cpu"] = flavor.CPU
		updates["memory"] = flavor.Memory
		updates["flavor_id"] = flavorID
	} else {
		if cpu > 0 {
			updates["cpu"] = cpu
		}
		if memory > 0 {
			updates["memory"] = memory
		}
	}

	if len(updates) == 0 {
		return nil
	}

	log.Printf("[DEBUG] UpdateSpecs VM %d: updates=%+v", id, updates)
	// Use a clean model with only the ID to avoid GORM merging struct fields into the UPDATE
	if err := s.db.Model(&models.VM{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return fmt.Errorf("更新规格失败: %w", err)
	}
	var verify models.VM
	s.db.First(&verify, id)
	log.Printf("[DEBUG] UpdateSpecs VM %d after DB: flavor_id=%v cpu=%d memory=%d", id, verify.FlavorID, verify.CPU, verify.Memory)
	return nil
}

// startNomadVM rebuilds and registers a Nomad job with current VM specs for starting
func (s *VMService) startNomadVM(vm *models.VM) error {
	// Look up network subnet/gateway
	var subnet, gateway, networkName string
	var network models.Network
	if err := s.db.Where("bridge_name = ?", vm.Bridge).First(&network).Error; err == nil {
		subnet = network.Subnet
		gateway = network.Gateway
		networkName = network.Name
	}
	if networkName == "" {
		networkName = "default"
	}

	// Rebuild job with current specs (supports flavor changes)
	job, err := RebuildVMJob(vm, subnet, gateway, networkName)
	if err != nil {
		return fmt.Errorf("rebuild nomad job failed: %w", err)
	}

	_, err = s.nomadService.RegisterJob(job)
	return err
}

// Stop 停止虚拟机
func (s *VMService) Stop(id uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	if err := s.SyncStatus(vm); err != nil {
		return err
	}

	if vm.Status == models.VMStatusStopped {
		return nil
	}

	// Nomad-managed VM: stop via agent (virsh shutdown) + deregister Nomad job
	if vm.NomadJobID != "" && s.nomadService != nil {
		// First, try graceful shutdown via agent/libvirt
		if vm.NodeName != "" && s.agentClient != nil {
			if err := s.agentClient.StopVM(vm.NodeName, vm.LibvirtName); err != nil {
				fmt.Printf("Warning: virsh shutdown failed for %s: %v, trying Nomad stop\n", vm.LibvirtName, err)
			}
		}
		// Also stop the Nomad job
		if err := s.nomadService.StopJob(vm.NomadJobID, false); err != nil {
			fmt.Printf("Warning: Nomad stop job failed for %s: %v\n", vm.NomadJobID, err)
		}
		return s.db.Model(vm).Update("status", models.VMStatusStopped).Error
	}

	if !s.isLocalNode(vm.NodeName) {
		if err := s.agentClient.StopVM(vm.NodeName, vm.LibvirtName); err != nil {
			return fmt.Errorf("停止虚拟机失败: %w", err)
		}
	} else {
		if err := s.libvirt.StopVM(vm.LibvirtName); err != nil {
			return fmt.Errorf("停止虚拟机失败: %w", err)
		}
	}

	return s.db.Model(vm).Update("status", models.VMStatusStopped).Error
}

// ForceStop 强制停止虚拟机
func (s *VMService) ForceStop(id uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	// Nomad-managed VM: force stop via agent + deregister Nomad job
	if vm.NomadJobID != "" && s.nomadService != nil {
		if vm.NodeName != "" && s.agentClient != nil {
			if err := s.agentClient.ForceStopVM(vm.NodeName, vm.LibvirtName); err != nil {
				fmt.Printf("Warning: virsh destroy failed for %s: %v\n", vm.LibvirtName, err)
			}
		}
		if err := s.nomadService.StopJob(vm.NomadJobID, false); err != nil {
			fmt.Printf("Warning: Nomad stop job failed for %s: %v\n", vm.NomadJobID, err)
		}
		return s.db.Model(vm).Update("status", models.VMStatusStopped).Error
	}

	if !s.isLocalNode(vm.NodeName) {
		if err := s.agentClient.ForceStopVM(vm.NodeName, vm.LibvirtName); err != nil {
			return fmt.Errorf("强制停止虚拟机失败: %w", err)
		}
	} else {
		if err := s.libvirt.ForceStopVM(vm.LibvirtName); err != nil {
			return fmt.Errorf("强制停止虚拟机失败: %w", err)
		}
	}

	return s.db.Model(vm).Update("status", models.VMStatusStopped).Error
}

// Restart 重启虚拟机
func (s *VMService) Restart(id uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	// Nomad-managed VM: use virsh reboot on the node where it's running
	// (Nomad doesn't have a native "restart" - we reboot via libvirt)
	if vm.NomadJobID != "" && s.nomadService != nil {
		if !s.isLocalNode(vm.NodeName) {
			if err := s.agentClient.RestartVM(vm.NodeName, vm.LibvirtName); err != nil {
				return fmt.Errorf("重启虚拟机失败: %w", err)
			}
		} else {
			if err := s.libvirt.RestartVM(vm.LibvirtName); err != nil {
				return fmt.Errorf("重启虚拟机失败: %w", err)
			}
		}
		return s.db.Model(vm).Update("status", models.VMStatusRunning).Error
	}

	if !s.isLocalNode(vm.NodeName) {
		if err := s.agentClient.RestartVM(vm.NodeName, vm.LibvirtName); err != nil {
			return fmt.Errorf("重启虚拟机失败: %w", err)
		}
	} else {
		if err := s.libvirt.RestartVM(vm.LibvirtName); err != nil {
			return fmt.Errorf("重启虚拟机失败: %w", err)
		}
	}

	return s.db.Model(vm).Update("status", models.VMStatusRunning).Error
}

// Delete 删除虚拟机（进入冷静期）
func (s *VMService) Delete(id uint, reason string) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	// 如果已经在删除状态，直接返回
	if vm.Status == models.VMStatusPendingDelete {
		return errors.New("虚拟机已处于待删除状态")
	}

	// 如果是调度中状态，取消 Nomad job
	if vm.Status == models.VMStatusScheduling {
		if vm.NomadJobID != "" && s.nomadService != nil {
			s.nomadService.StopJob(vm.NomadJobID, false)
		}
		now := time.Now()
		return s.db.Model(vm).Updates(map[string]interface{}{
			"status":          models.VMStatusPendingDelete,
			"deleted_at_zero": &now,
			"delete_reason":   reason,
		}).Error
	}

	// 先停止虚拟机
	if vm.Status == models.VMStatusRunning {
		// Nomad 管理的 VM 停止 Nomad job（不 purge），保留 job 以便 Restore
		if vm.NomadJobID != "" && s.nomadService != nil {
			if err := s.nomadService.StopJob(vm.NomadJobID, false); err != nil {
				return fmt.Errorf("停止 Nomad Job 失败: %w", err)
			}
		} else if !s.isLocalNode(vm.NodeName) {
			if err := s.agentClient.StopVM(vm.NodeName, vm.LibvirtName); err != nil {
				return fmt.Errorf("停止虚拟机失败: %w", err)
			}
		} else {
			if err := s.libvirt.StopVM(vm.LibvirtName); err != nil {
				return fmt.Errorf("停止虚拟机失败: %w", err)
			}
		}
	} else if vm.NomadJobID != "" && s.nomadService != nil {
		// 非 running 状态但已有 Nomad job 的 VM，也需停止 job
		if err := s.nomadService.StopJob(vm.NomadJobID, false); err != nil {
			return fmt.Errorf("停止 Nomad Job 失败: %w", err)
		}
	}

	// 不在 Delete 时 undefine libvirt VM，Restore 后需要重新启动。agent sync 已有 pending_delete 保护

	now := time.Now()
	return s.db.Model(vm).Updates(map[string]interface{}{
		"status":          models.VMStatusPendingDelete,
		"deleted_at_zero": &now,
		"delete_reason":   reason,
	}).Error
}

// Restore 恢复待删除的虚拟机
func (s *VMService) Restore(id uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	if !vm.IsPendingDelete() {
		return errors.New("虚拟机不处于待删除状态")
	}

	return s.db.Model(vm).Updates(map[string]interface{}{
		"status":         models.VMStatusStopped,
		"deleted_at_zero": nil,
		"delete_reason":   "",
	}).Error
}

// SyncStatus 同步虚拟机状态
func (s *VMService) SyncStatus(vm *models.VM) error {
	// pending_delete 状态的 VM 不更新运行状态（防止被拉活）
	if vm.Status == models.VMStatusPendingDelete {
		return nil
	}

	// For Nomad-managed VMs, use Nomad allocation status directly
	if vm.NomadJobID != "" && s.nomadService != nil {
		return s.syncNomadVMStatus(vm)
	}

	var info *VMInfo
	var err error

	if !s.isLocalNode(vm.NodeName) {
		// Remote node: get info via agent
		info, err = s.agentClient.GetVMInfo(vm.NodeName, vm.LibvirtName)
	} else {
		info, err = s.libvirt.GetVMInfo(vm.LibvirtName)
	}

	if err != nil {
		// 虚拟机不存在于 libvirt 中
		return s.db.Model(vm).Update("status", models.VMStatusStopped).Error
	}

	// 更新状态和 IP 地址
	updates := map[string]interface{}{
		"status": info.Status,
	}

	// 检测 IP 变化
	oldIP := vm.IPAddress
	ipChanged := info.IPAddress != "" && oldIP != "" && info.IPAddress != oldIP

	// 如果有 IP 地址，也更新 IP 地址
	if info.IPAddress != "" {
		updates["ip_address"] = info.IPAddress
	}

	if err := s.db.Model(vm).Updates(updates).Error; err != nil {
		return err
	}

	// IP 变化时同步关联的端口映射规则
	if ipChanged && vm.ID > 0 {
		go func(id uint, old, newIP string) {
			portSvc := NewPortForwardService(s.db, s.getAgent())
			portSvc.SyncByVMID(id, old, newIP)
		}(vm.ID, oldIP, info.IPAddress)
	}

	return nil
}

// syncNomadVMStatus syncs status for Nomad-managed VMs using Nomad API
func (s *VMService) syncNomadVMStatus(vm *models.VM) error {
	// pending_delete 状态的 VM 不更新（防止 Nomad 查询导致状态被覆盖）
	if vm.Status == models.VMStatusPendingDelete {
		return nil
	}

	allocs, _, err := s.nomadService.client.Jobs().Allocations(vm.NomadJobID, false, &api.QueryOptions{})
	if err != nil {
		fmt.Printf("Warning: Nomad status check failed for %s: %v\n", vm.NomadJobID, err)
		return nil
	}

	var latestStatus string
	for _, alloc := range allocs {
		switch alloc.ClientStatus {
		case "running":
			// Update node_name from allocation
			if alloc.NodeName != "" && alloc.NodeName != vm.NodeName {
				s.db.Model(vm).Update("node_name", alloc.NodeName)
			}
			return s.db.Model(vm).Update("status", models.VMStatusRunning).Error
		case "failed":
			latestStatus = models.VMStatusError
		case "complete", "lost":
			latestStatus = models.VMStatusStopped
		case "pending":
			latestStatus = models.VMStatusScheduling
		}
	}

	if latestStatus == "" {
		latestStatus = models.VMStatusStopped
	}

	return s.db.Model(vm).Update("status", latestStatus).Error
}

// SyncAll 同步所有虚拟机状态
func (s *VMService) SyncAll() error {
	var vms []*models.VM
	if err := s.db.Find(&vms).Error; err != nil {
		return err
	}

	for _, vm := range vms {
		s.SyncStatus(vm)
	}

	return nil
}

// GetVNCAddress 获取 VNC 地址
func (s *VMService) GetVNCAddress(id uint) (string, int, error) {
	vm, err := s.Get(id)
	if err != nil {
		return "", 0, err
	}

	if !s.isLocalNode(vm.NodeName) {
		return s.agentClient.GetVNCAddress(vm.NodeName, vm.LibvirtName)
	}
	return s.libvirt.GetVNCAddress(vm.LibvirtName)
}

// EnableVNC 为虚拟机启用 VNC
func (s *VMService) EnableVNC(id uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	// 检查是否已有 VNC
	hasVNC, err := s.libvirt.HasVNC(vm.LibvirtName)
	if err != nil {
		return fmt.Errorf("检查 VNC 配置失败: %w", err)
	}

	if hasVNC {
		return fmt.Errorf("虚拟机已启用 VNC")
	}

	// 记录原始状态
	wasRunning := vm.Status == models.VMStatusRunning

	// 如果虚拟机正在运行，需要先强制停止（shutdown 可能不生效）
	if wasRunning {
		if err := s.libvirt.ForceStopVM(vm.LibvirtName); err != nil {
			return fmt.Errorf("停止虚拟机失败: %w", err)
		}
		// 等待虚拟机停止
		for i := 0; i < 30; i++ {
			time.Sleep(1 * time.Second)
			state, _ := s.libvirt.getVMState(vm.LibvirtName)
			if state == "stopped" || state == "shut off" {
				break
			}
		}
	}

	// 启用 VNC
	if err := s.libvirt.EnableVNC(vm.LibvirtName); err != nil {
		return fmt.Errorf("启用 VNC 失败: %w", err)
	}

	// 如果之前是运行状态，重新启动
	if wasRunning {
		if err := s.libvirt.StartVM(vm.LibvirtName); err != nil {
			// 如果启动失败，记录但不返回错误，因为 VNC 已经配置成功
			fmt.Printf("Warning: failed to restart VM %s after enabling VNC: %v\n", vm.LibvirtName, err)
			// 更新状态为 stopped
			s.db.Model(vm).Update("status", models.VMStatusStopped)
			return fmt.Errorf("VNC 已启用，但重启虚拟机失败，请手动启动: %w", err)
		}
		// 更新状态
		s.db.Model(vm).Update("status", models.VMStatusRunning)
	}

	return nil
}

// HasVNC 检查虚拟机是否有 VNC 配置
func (s *VMService) HasVNC(id uint) (bool, error) {
	vm, err := s.Get(id)
	if err != nil {
		return false, err
	}

	return s.libvirt.HasVNC(vm.LibvirtName)
}

// CreateSnapshot 创建快照
func (s *VMService) CreateSnapshot(id uint, name, description string, creatorID uint) error {
	vm, err := s.Get(id)
	if err != nil {
		return err
	}

	snapshotName := fmt.Sprintf("snap-%d-%s", time.Now().Unix(), name)

	if vm.StorageType == models.StorageTypeCephRBD {
		// Ceph RBD 快照：系统盘 + 数据盘
		rbdPath := s.getRBDPath(vm)
		if err := s.rbdSnapCreateOnNode(vm.NodeName, rbdPath, snapshotName); err != nil {
			return fmt.Errorf("创建系统盘RBD快照失败: %w", err)
		}
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" {
				ddRBDPath := s.getDataDiskRBDPath(vm, dd.Device)
				if err := s.rbdSnapCreateOnNode(vm.NodeName, ddRBDPath, snapshotName); err != nil {
					return fmt.Errorf("创建数据盘 %s RBD快照失败: %w", dd.Device, err)
				}
			}
		}
		} else {
			// 本地存储：备份系统盘 + 数据盘到 Ceph RBD
			needResume := false
			if vm.Status == models.VMStatusRunning {
				// 运行中需要暂停以确保磁盘一致性
				if !s.isLocalNode(vm.NodeName) {
					if err := s.getAgent().SuspendVM(vm.NodeName, vm.LibvirtName); err != nil {
						return fmt.Errorf("暂停虚拟机失败: %w", err)
					}
				} else {
					s.libvirt.SuspendVM(vm.LibvirtName)
				}
				needResume = true
			}
			// 备份系统盘
			rbdBackupPath := s.getLocalSnapCephPath(vm, snapshotName)
			if err := s.localSnapBackupOnNode(vm.NodeName, vm.DiskPath, rbdBackupPath); err != nil {
				if needResume {
					s.resumeVMOnNode(vm.NodeName, vm.LibvirtName)
				}
				return fmt.Errorf("备份系统盘到Ceph失败: %w", err)
			}
			// 备份数据盘
			for _, dd := range vm.Disks {
				if dd.DiskType == "data" {
					ddBackupPath := s.getLocalSnapDataCephPath(vm, snapshotName, dd.Device)
					if err := s.localSnapBackupOnNode(vm.NodeName, dd.DiskPath, ddBackupPath); err != nil {
						if needResume {
							s.resumeVMOnNode(vm.NodeName, vm.LibvirtName)
						}
						return fmt.Errorf("备份数据盘 %s 到Ceph失败: %w", dd.Device, err)
					}
				}
			}
			if needResume {
				s.resumeVMOnNode(vm.NodeName, vm.LibvirtName)
			}
		}

	snapshot := &models.VMSnapshot{
		VMID:        id,
		Name:         name,
		Description:  description,
		SnapshotName: snapshotName,
		CreatorID:    creatorID,
	}

	return s.db.Create(snapshot).Error
}

// ListSnapshots 列出快照
func (s *VMService) ListSnapshots(id uint) ([]*models.VMSnapshot, error) {
	var snapshots []*models.VMSnapshot
	if err := s.db.Where("vm_id = ?", id).Find(&snapshots).Error; err != nil {
		return nil, err
	}

	return snapshots, nil
}

// DeleteSnapshot 删除快照
func (s *VMService) DeleteSnapshot(id, snapshotID uint) error {
	var snapshot models.VMSnapshot
	if err := s.db.First(&snapshot, snapshotID).Error; err != nil {
		return err
	}

	var vm models.VM
	if err := s.db.Preload("Disks").First(&vm, id).Error; err != nil {
		return err
	}

	if vm.StorageType == models.StorageTypeCephRBD {
		rbdPath := s.getRBDPath(&vm)
		if err := s.rbdSnapDeleteOnNode(vm.NodeName, rbdPath, snapshot.SnapshotName); err != nil {
			return fmt.Errorf("删除系统盘RBD快照失败: %w", err)
		}
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" {
				ddRBDPath := s.getDataDiskRBDPath(&vm, dd.Device)
				s.rbdSnapDeleteOnNode(vm.NodeName, ddRBDPath, snapshot.SnapshotName)
			}
		}
	} else {
		// 本地存储：删除系统盘备份
		rbdBackupPath := s.getLocalSnapCephPath(&vm, snapshot.SnapshotName)
		if err := s.localSnapDeleteOnNode(vm.NodeName, rbdBackupPath); err != nil {
			return fmt.Errorf("删除系统盘Ceph备份失败: %w", err)
		}
		// 删除数据盘备份
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" {
				ddBackupPath := s.getLocalSnapDataCephPath(&vm, snapshot.SnapshotName, dd.Device)
				s.localSnapDeleteOnNode(vm.NodeName, ddBackupPath)
			}
		}
	}

	return s.db.Delete(&snapshot).Error
}

// RevertSnapshot 恢复快照
func (s *VMService) RevertSnapshot(id, snapshotID uint) error {
	var snapshot models.VMSnapshot
	if err := s.db.First(&snapshot, snapshotID).Error; err != nil {
		return err
	}

	var vm models.VM
	if err := s.db.Preload("Disks").First(&vm, id).Error; err != nil {
		return err
	}

	// 需要先停止虚拟机
	if vm.Status == models.VMStatusRunning {
		if !s.isLocalNode(vm.NodeName) {
			if err := s.getAgent().StopVM(vm.NodeName, vm.LibvirtName); err != nil {
				return err
			}
		} else {
			if err := s.libvirt.StopVM(vm.LibvirtName); err != nil {
				return err
			}
		}
	}

	if vm.StorageType == models.StorageTypeCephRBD {
		rbdPath := s.getRBDPath(&vm)
		if err := s.rbdSnapRollbackOnNode(vm.NodeName, rbdPath, snapshot.SnapshotName); err != nil {
			return fmt.Errorf("回滚系统盘RBD快照失败: %w", err)
		}
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" {
				ddRBDPath := s.getDataDiskRBDPath(&vm, dd.Device)
				if err := s.rbdSnapRollbackOnNode(vm.NodeName, ddRBDPath, snapshot.SnapshotName); err != nil {
					return fmt.Errorf("回滚数据盘 %s RBD快照失败: %w", dd.Device, err)
				}
			}
		}
	} else {
		// 本地存储：从 Ceph 恢复系统盘
		rbdBackupPath := s.getLocalSnapCephPath(&vm, snapshot.SnapshotName)
		if !s.isLocalNode(vm.NodeName) {
			if err := s.getAgent().LocalSnapRestoreFromCeph(vm.NodeName, rbdBackupPath, vm.DiskPath, vm.LibvirtName); err != nil {
				return fmt.Errorf("从Ceph恢复系统盘失败: %w", err)
			}
		} else {
			if err := localSnapRestoreFromCeph(rbdBackupPath, vm.DiskPath); err != nil {
				return fmt.Errorf("从Ceph恢复系统盘失败: %w", err)
			}
		}
		// 从 Ceph 恢复数据盘
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" {
				ddBackupPath := s.getLocalSnapDataCephPath(&vm, snapshot.SnapshotName, dd.Device)
				if !s.isLocalNode(vm.NodeName) {
					if err := s.getAgent().LocalSnapRestoreFromCeph(vm.NodeName, ddBackupPath, dd.DiskPath, vm.LibvirtName); err != nil {
						return fmt.Errorf("从Ceph恢复数据盘 %s 失败: %w", dd.Device, err)
					}
				} else {
					if err := localSnapRestoreFromCeph(ddBackupPath, dd.DiskPath); err != nil {
						return fmt.Errorf("从Ceph恢复数据盘 %s 失败: %w", dd.Device, err)
					}
				}
			}
			}
	}

	return nil
}

// ForceDelete 彻底删除虚拟机（立即删除，不经过冷静期）
func (s *VMService) ForceDelete(id uint) (int, error) {
	vm, err := s.Get(id)
	if err != nil {
		return 0, err
	}

	if vm.Status != models.VMStatusPendingDelete {
		return 0, errors.New("只能彻底删除处于待删除状态的虚拟机")
	}

	// Clean up Nomad job if this VM was scheduled via Nomad
	if vm.NomadJobID != "" && s.nomadService != nil {
		if err := s.nomadService.StopJob(vm.NomadJobID, true); err != nil {
			fmt.Printf("Warning: failed to stop Nomad job %s: %v\n", vm.NomadJobID, err)
		}
	}

	// 根据节点选择操作方式
	if !s.isLocalNode(vm.NodeName) {
		// 远程节点：通过 Agent 操作
		s.agentClient.ForceStopVM(vm.NodeName, vm.LibvirtName)
		if err := s.agentClient.DeleteVM(vm.NodeName, vm.LibvirtName); err != nil {
			fmt.Printf("Warning: failed to undefine VM %s on %s: %v\n", vm.LibvirtName, vm.NodeName, err)
		}
		if vm.DiskPath != "" {
			s.deleteVMStorage(vm, vm.NodeName)
		}
		for _, disk := range vm.Disks {
			if disk.DiskPath != "" {
				s.deleteDiskStorage(&disk, vm.NodeName)
			}
		}
	} else {
		// 本地节点：直接操作
		s.libvirt.ForceStopVM(vm.LibvirtName)
		if err := s.libvirt.DeleteVM(vm.LibvirtName); err != nil {
			fmt.Printf("Warning: failed to undefine VM %s: %v\n", vm.LibvirtName, err)
		}
		if vm.DiskPath != "" {
			s.deleteVMStorage(vm, "")
		}
		for _, disk := range vm.Disks {
			if disk.DiskPath != "" {
				s.deleteDiskStorage(&disk, "")
			}
		}
	}

	// 清理关联的端口映射
	portCount := s.cleanupPortForwards(vm)

	// 删除数据库记录
	return portCount, s.db.Delete(vm).Error
}

// deleteVMStorage deletes VM disk based on storage type (local file or Ceph RBD)
func (s *VMService) deleteVMStorage(vm *models.VM, nodeName string) {
	if vm.StorageType == models.StorageTypeCephRBD && vm.DiskPath != "" {
		// RBD disk: use rbd rm command
		poolAndImage := vm.DiskPath // format: "rbdpool/libvirt-<name>"
		if nodeName != "" && !s.isLocalNode(nodeName) {
			s.agentClient.RBDDiskDelete(nodeName, poolAndImage)
		} else {
			cmd := exec.Command("rbd", "rm", poolAndImage)
			if output, err := cmd.CombinedOutput(); err != nil {
				fmt.Printf("Warning: failed to delete RBD image %s: %s: %v\n", poolAndImage, string(output), err)
			}
		}
	} else if vm.DiskPath != "" {
		// Local qcow2 file
		if nodeName != "" && !s.isLocalNode(nodeName) {
			s.agentClient.DiskDelete(nodeName, vm.DiskPath)
		} else {
			if err := os.Remove(vm.DiskPath); err != nil && !os.IsNotExist(err) {
				fmt.Printf("Warning: failed to delete disk %s: %v\n", vm.DiskPath, err)
			}
		}
	}
}

// deleteDiskStorage deletes a VMDisk based on storage type
func (s *VMService) deleteDiskStorage(disk *models.VMDisk, nodeName string) {
	if disk.StorageType == models.StorageTypeCephRBD && disk.DiskPath != "" {
		poolAndImage := disk.DiskPath
		if nodeName != "" && !s.isLocalNode(nodeName) {
			s.agentClient.RBDDiskDelete(nodeName, poolAndImage)
		} else {
			cmd := exec.Command("rbd", "rm", poolAndImage)
			if output, err := cmd.CombinedOutput(); err != nil {
				fmt.Printf("Warning: failed to delete RBD image %s: %s: %v\n", poolAndImage, string(output), err)
			}
		}
	} else if disk.DiskPath != "" {
		if nodeName != "" && !s.isLocalNode(nodeName) {
			s.agentClient.DiskDelete(nodeName, disk.DiskPath)
		} else {
			os.Remove(disk.DiskPath)
		}
	}
}

// cleanupPortForwards 清理虚拟机关联的端口映射规则和记录，返回清理数量
func (s *VMService) cleanupPortForwards(vm *models.VM) int {
	var ports []models.PortForward
	if err := s.db.Where("vm_id = ?", vm.ID).Find(&ports).Error; err != nil {
		fmt.Printf("Warning: failed to query port forwards for VM %s: %v\n", vm.LibvirtName, err)
		return 0
	}

	for _, port := range ports {
		// 移除 iptables 规则
		if port.Status == models.PortStatusActive && port.NodeName != "" && s.agentClient != nil {
			if err := s.agentClient.PortForwardRemove(port.NodeName, port.Protocol, port.ExternalPort, port.TargetIP, port.InternalPort); err != nil {
				fmt.Printf("Warning: failed to remove port forward %d on %s: %v\n", port.ExternalPort, port.NodeName, err)
			}
		}
		// 删除数据库记录
		s.db.Delete(&port)
	}
	return len(ports)
}

// CleanupPendingDelete 清理过冷静期的虚拟机
func (s *VMService) CleanupPendingDelete(coolingHours int) error {
	var vms []*models.VM
	if err := s.db.Where("status = ?", models.VMStatusPendingDelete).Find(&vms).Error; err != nil {
		return err
	}

	for _, vm := range vms {
		if vm.DeletedAtZero == nil {
			continue
		}

		if time.Since(*vm.DeletedAtZero).Hours() >= float64(coolingHours) {
			if !s.isLocalNode(vm.NodeName) {
				s.agentClient.DeleteVM(vm.NodeName, vm.LibvirtName)
				if vm.DiskPath != "" {
					s.deleteVMStorage(vm, vm.NodeName)
				}
			} else {
				// 删除 libvirt 定义
				s.libvirt.DeleteVM(vm.LibvirtName)

				// 删除磁盘文件（如果存在）
				if vm.DiskPath != "" {
					s.deleteVMStorage(vm, "")
				}
			}

			// 删除数据库记录
			s.db.Delete(vm)
		}
	}

	return nil
}

// UpdateDescription 更新虚拟机备注
func (s *VMService) UpdateDescription(id uint, description string) error {
	return s.db.Model(&models.VM{}).Where("id = ?", id).Update("description", description).Error
}


// SyncLibvirtVMs 从所有节点同步虚拟机到数据库
func (s *VMService) SyncLibvirtVMs(projectID, creatorID uint) (int, int, error) {
	totalAdded := 0
	totalUpdated := 0

	// 收集所有节点的 VM 列表
	type nodeVMs struct {
		nodeName string
		vms      []*VMInfo
	}
	var allNodeVMs []nodeVMs

	// 1. 同步本地节点
	localNodeName := s.nodeName
	if localNodeName == "" {
		hostname, _ := os.Hostname()
		if hostname == "" {
			hostname = "localhost"
		}
		localNodeName = hostname
	}

	localVMs, err := s.libvirt.ListVMs()
	if err != nil {
		fmt.Printf("Warning: failed to list local VMs: %v\n", err)
	} else {
		allNodeVMs = append(allNodeVMs, nodeVMs{nodeName: localNodeName, vms: localVMs})
		fmt.Printf("Sync: local node %s has %d VMs\n", localNodeName, len(localVMs))
	}

	// 2. 同步远程 Agent 节点
	if s.agentClient != nil {
		for _, nodeName := range s.agentClient.GetNodes() {
			if nodeName == localNodeName {
				continue // 跳过本地节点（已同步）
			}
			agentVMs, err := s.agentClient.ListVMs(nodeName)
			if err != nil {
				fmt.Printf("Warning: failed to list VMs from agent %s: %v\n", nodeName, err)
				continue
			}
			allNodeVMs = append(allNodeVMs, nodeVMs{nodeName: nodeName, vms: agentVMs})
			fmt.Printf("Sync: agent node %s has %d VMs\n", nodeName, len(agentVMs))
		}
	}

	// 3. 获取数据库中已有的虚拟机（包含 pending_delete，用于匹配已被删除的 VM）
	var existingVMs []*models.VM
	if err := s.db.Unscoped().Where("deleted_at IS NULL OR status = ?", models.VMStatusPendingDelete).Find(&existingVMs).Error; err != nil {
		return 0, 0, err
	}

	// 构建 pending_delete 状态的 libvirt name 集合
	pendingDeleteNames := make(map[string]bool)
	for _, evm := range existingVMs {
		if evm.Status == models.VMStatusPendingDelete && evm.LibvirtName != "" {
			pendingDeleteNames[evm.LibvirtName] = true
		}
	}

	existingMap := make(map[string]*models.VM)
	for _, vm := range existingVMs {
		if vm.LibvirtName != "" {
			existingMap[vm.LibvirtName] = vm
		}
	}

	// 4. 获取所有已知镜像和模板，用于匹配 backing file
	var allImages []models.Image
	s.db.Where("status = ?", models.ImageStatusActive).Find(&allImages)
	var allTemplates []models.VMTemplate
	s.db.Where("status = ?", models.TemplateStatusActive).Find(&allTemplates)

	// 5. 处理每个节点的 VM
	for _, nv := range allNodeVMs {
		for _, lvVM := range nv.vms {
			diskSize := int64(0)
			if lvVM.DiskPath != "" {
				diskSize = getDiskSize(lvVM.DiskPath)
			}

			// 匹配镜像/模板来源
			var imageID *uint
			var templateID *uint
			if lvVM.DiskPath != "" {
				backingFile := getBackingFile(lvVM.DiskPath)
				if backingFile != "" {
					for _, img := range allImages {
						if img.Path == backingFile {
							imgID := img.ID
							imageID = &imgID
							break
						}
					}
					if imageID == nil {
						for _, tpl := range allTemplates {
							if tpl.DiskPath == backingFile {
								tplID := tpl.ID
								templateID = &tplID
								break
							}
						}
					}
				}
			}

			// 检查是否已存在
			if existingVM, exists := existingMap[lvVM.Name]; exists {
				updates := map[string]interface{}{
					"cpu":        lvVM.CPU,
					"memory":     lvVM.MemoryMB,
					"disk_size":  int(diskSize),
					"disk_path":  lvVM.DiskPath,
					"ip_address": lvVM.IPAddress,
					"node_name":  nv.nodeName,
				}
				if imageID != nil && (existingVM.ImageID == nil || *existingVM.ImageID == 0) {
					updates["image_id"] = *imageID
				}
				if templateID != nil && (existingVM.TemplateID == nil || *existingVM.TemplateID == 0) {
					updates["template_id"] = *templateID
				}
				if err := s.db.Model(existingVM).Updates(updates).Error; err == nil {
					totalUpdated++
				}
				continue
			}

			// Skip pending_delete VM remnants in libvirt (Nomad may have restarted them)
			if pendingDeleteNames[lvVM.Name] {
				continue
			}



			// 创建新的数据库记录
			vm := &models.VM{
				Name:        lvVM.Name,
				LibvirtName: lvVM.Name,
				UUID:        lvVM.UUID,
				ProjectID:   projectID,
				CreatorID:   creatorID,
				ImageID:     imageID,
				TemplateID:  templateID,
				CPU:         lvVM.CPU,
				Memory:      lvVM.MemoryMB,
				DiskSize:    int(diskSize),
				DiskPath:    lvVM.DiskPath,
				NetworkMode: "bridge",
				Bridge:      "virbr0",
				MACAddress:  lvVM.MACAddress,
				IPAddress:   lvVM.IPAddress,
				Status:      lvVM.Status,
				NodeName:    nv.nodeName,
			}

			if err := s.db.Create(vm).Error; err != nil {
				s.db.Where("uuid = ?", lvVM.UUID).Assign(vm).FirstOrCreate(vm)
			}
			totalAdded++
		}
	}

	return totalAdded, totalUpdated, nil
}

// generateCloudInitISO 生成 cloud-init ISO 用于预置账号密码
// 对标 Nomad 创建 VM 的方式：使用 cloud-localds 生成 cidata ISO
// buildCloudInitData generates user-data and meta-data strings for cloud-init
// without creating the ISO. Used for remote agent cloud-init generation.
func (s *VMService) buildCloudInitData(libvirtName string, config *CloudInitConfig) (string, string) {
	// Generate user-data
	userData := "#cloud-config\n"
	userData += "hostname: " + config.HostName + "\n"

	if !config.NoReboot {
		// Full init: password, users, packages, runcmd
		rootPasswordHash, err := generatePasswordHash(config.RootPassword)
		if err != nil {
			rootPasswordHash = "!" // fallback
		}

		userData += "manage_etc_hosts: true\n"
		userData += "disable_root: false\n\n"

		userData += "users:\n"
		userData += "  - name: root\n"
		userData += "    lock_passwd: false\n"
		userData += "    hashed_passwd: " + rootPasswordHash + "\n"
		userData += "    shell: /bin/bash\n"

		if config.UserName != "" && config.UserPassword != "" {
			userPasswordHash, err := generatePasswordHash(config.UserPassword)
			if err == nil {
				userData += "  - name: " + config.UserName + "\n"
				userData += "    sudo: ALL=(ALL) NOPASSWD:ALL\n"
				userData += "    shell: /bin/bash\n"
				userData += "    lock_passwd: false\n"
				userData += "    hashed_passwd: " + userPasswordHash + "\n"
			}
		}

		userData += "\nssh_pwauth: true\n\n"
		userData += "package_update: true\npackage_upgrade: true\npackages:\n"
		userData += "  - qemu-guest-agent\n  - cloud-init\n  - net-tools\n  - curl\n  - wget\n  - vim\n  - htop\n\n"

		userData += "runcmd:\n"
		userData += "  - systemctl enable qemu-guest-agent\n"
		userData += "  - systemctl start qemu-guest-agent\n"
		userData += "  - sed -i 's/#PermitRootLogin.*/PermitRootLogin yes/' /etc/ssh/sshd_config\n"
		userData += "  - sed -i 's/PermitRootLogin.*/PermitRootLogin yes/' /etc/ssh/sshd_config\n"
		userData += "  - systemctl restart sshd\n"

		for _, disk := range config.AutoMountDisks {
			userData += fmt.Sprintf("  - mkdir -p %s\n", disk.MountPath)
			userData += fmt.Sprintf("  - mkfs.%s /dev/%s\n", disk.FsType, disk.Device)
			userData += fmt.Sprintf("  - mount /dev/%s %s\n", disk.Device, disk.MountPath)
			userData += fmt.Sprintf("  - echo '/dev/%s %s %s defaults 0 0' >> /etc/fstab\n", disk.Device, disk.MountPath, disk.FsType)
		}

		userData += "  - echo \"VM ready at $(date)\" >> /var/log/vm-init.log\n\n"
		userData += "power_state:\n  mode: reboot\n\n"
	}

	userData += "final_message: \"Cloud-init completed at $TIMESTAMP\"\n"

	// Generate meta-data
	instanceID := libvirtName
	if config.InstanceID != "" {
		instanceID = config.InstanceID
	}
	metaData := "instance-id: " + instanceID + "\n"
	metaData += "local-hostname: " + config.HostName + "\n"

	return userData, metaData
}

func (s *VMService) generateCloudInitISO(libvirtName string, ciConfig *CloudInitConfig) (string, error) {
	// Build user-data and meta-data strings
	userData, metaData := s.buildCloudInitData(libvirtName, ciConfig)

	imageDir := "/var/lib/libvirt/images"

	// 创建临时目录
	tmpDir, err := os.MkdirTemp("", "cloud-init-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// 写入 user-data 和 meta-data
	if err := os.WriteFile(filepath.Join(tmpDir, "user-data"), []byte(userData), 0644); err != nil {
		return "", fmt.Errorf("写入 user-data 失败: %w", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "meta-data"), []byte(metaData), 0644); err != nil {
		return "", fmt.Errorf("写入 meta-data 失败: %w", err)
	}

	// 使用 genisoimage 生成 cidata ISO（对标 Nomad 的 cloud-localds 底层也用 genisoimage）
	isoPath := filepath.Join(imageDir, fmt.Sprintf("cloud-init-%s.iso", libvirtName))
	cmd := exec.Command("genisoimage", "-output", isoPath, "-volid", "cidata",
		"-joliet", "-rock",
		filepath.Join(tmpDir, "user-data"),
		filepath.Join(tmpDir, "meta-data"))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("生成 cloud-init ISO 失败: %s: %w", string(output), err)
	}

	return isoPath, nil
}

// generatePasswordHash 使用 Python 生成 SHA-512 密码哈希
// BusyBox 的 mkpasswd 不支持 sha-512，只能降级到 sha-256
// 改用 Python crypt 模块生成真正的 $6$ SHA-512 哈希
func generatePasswordHash(password string) (string, error) {
	cmd := exec.Command("python3", "-c",
		"import crypt; print(crypt.crypt('"+password+"', crypt.mksalt(crypt.METHOD_SHA512)))")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("生成密码哈希失败: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

// 辅助函数

func generateUUID() string {
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), randomString(8))
}

func randomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[time.Now().UnixNano()%int64(len(charset))]
	}
	return string(b)
}

func getDiskSize(diskPath string) int64 {
	// 使用 qemu-img info 获取实际磁盘大小
	type qemuInfo struct {
		VirtualSize int64 `json:"virtual-size"`
	}

	// 添加 -U force-share 选项以允许读取正在使用的磁盘
	cmd := exec.Command("qemu-img", "info", "-U", "--output=json", diskPath)
	output, err := cmd.Output()
	if err != nil {
		// 如果失败，返回默认值 20GB
		return 20 * 1024
	}

	var info qemuInfo
	if err := json.Unmarshal(output, &info); err != nil {
		return 20 * 1024
	}

	// 转换为 MB
	return info.VirtualSize / (1024 * 1024)
}

// getBackingFile 获取磁盘文件的 backing file 路径
func getBackingFile(diskPath string) string {
	type qemuInfo struct {
		BackingFile string `json:"backing-filename"`
	}

	cmd := exec.Command("qemu-img", "info", "-U", "--output=json", diskPath)
	output, err := cmd.Output()
	if err != nil {
		return ""
	}

	var info qemuInfo
	if err := json.Unmarshal(output, &info); err != nil {
		return ""
	}

	return info.BackingFile
}

// sanitizeName 清理名称，只保留英文字母、数字、连字符和下划线
func sanitizeName(name string) string {
	reg := regexp.MustCompile("[^a-zA-Z0-9_-]")
	cleaned := reg.ReplaceAllString(name, "-")
	// 去掉开头的连字符
	cleaned = regexp.MustCompile("^-+").ReplaceAllString(cleaned, "")
	if cleaned == "" {
		cleaned = "vm"
	}
	return cleaned
}

// sanitizeHostname 清理主机名，符合 RFC 952/1123 规范
// 只允许小写字母、数字、连字符，不能以连字符开头或结尾
func sanitizeHostname(name string) string {
	// 转小写
	name = strings.ToLower(name)
	// 只保留合法字符
	reg := regexp.MustCompile("[^a-z0-9-]")
	name = reg.ReplaceAllString(name, "-")
	// 去掉开头和结尾的连字符
	name = regexp.MustCompile("^-+").ReplaceAllString(name, "")
	name = regexp.MustCompile("-+$").ReplaceAllString(name, "")
	// 合并连续连字符
	name = regexp.MustCompile("-{2,}").ReplaceAllString(name, "-")
	if name == "" {
		name = "vm"
	}
	// 限制长度 64
	if len(name) > 64 {
		name = name[:64]
		name = regexp.MustCompile("-+$").ReplaceAllString(name, "")
	}
	return name
}

// generateProjectMAC generates a MAC address based on project ID.
// MAC format: 52:54:00:{project_id_hi}:{project_id_lo}:{random}
// All VMs in the same project share the first 5 bytes, enabling nwfilter
// to match project traffic using MAC prefix filtering.
// The last byte uses crypto/rand to avoid collisions when creating multiple VMs concurrently.
func generateProjectMAC(projectID uint) string {
	byte3 := (projectID >> 8) & 0xff
	byte4 := projectID & 0xff
	var b [1]byte
	rand.Read(b[:])
	byte5 := b[0]
	if byte5 == 0 {
		byte5 = 1
	}
	return fmt.Sprintf("52:54:00:%02x:%02x:%02x", byte3, byte4, byte5)
}

// --- RBD Snapshot Helpers ---

// getRBDPath returns the RBD path for a VM (e.g., "rbdpool/libvirt-vm01")
func (s *VMService) getRBDPath(vm *models.VM) string {
	poolName := "rbdpool"
	if config.C != nil && config.C.Ceph.PoolName != "" {
		poolName = config.C.Ceph.PoolName
	}
	return fmt.Sprintf("%s/libvirt-%s", poolName, vm.LibvirtName)
}

// rbdSnapCreate creates an RBD snapshot and protects it
func rbdSnapCreate(rbdPath, snapName string) error {
	// rbd snap create {pool/image}@{snap_name}
	cmd := exec.Command("rbd", "snap", "create", fmt.Sprintf("%s@%s", rbdPath, snapName))
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rbd snap create failed: %s: %w", string(output), err)
	}
	// rbd snap protect {pool/image}@{snap_name}
	cmd = exec.Command("rbd", "snap", "protect", fmt.Sprintf("%s@%s", rbdPath, snapName))
	if output, err := cmd.CombinedOutput(); err != nil {
		// protect is optional for rollback, just log warning
		fmt.Printf("Warning: rbd snap protect failed (non-fatal): %s\n", string(output))
	}
	return nil
}

// rbdSnapDelete unprotects and removes an RBD snapshot
func rbdSnapDelete(rbdPath, snapName string) error {
	snapSpec := fmt.Sprintf("%s@%s", rbdPath, snapName)
	// rbd snap unprotect
	cmd := exec.Command("rbd", "snap", "unprotect", snapSpec)
	cmd.CombinedOutput() // ignore error if not protected
	// rbd snap rm
	cmd = exec.Command("rbd", "snap", "rm", snapSpec)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rbd snap rm failed: %s: %w", string(output), err)
	}
	return nil
}

// rbdSnapRollback rolls back an RBD snapshot (VM must be stopped)
func rbdSnapRollback(rbdPath, snapName string) error {
	snapSpec := fmt.Sprintf("%s@%s", rbdPath, snapName)
	cmd := exec.Command("rbd", "snap", "rollback", snapSpec)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rbd snap rollback failed: %s: %w", string(output), err)
	}
	return nil
}

// --- Local Snap → Ceph Backup Helpers ---

// getLocalSnapCephPath returns the RBD image path for a local VM snapshot backup
// e.g., "rbdpool/localsnap-{id}-{snapshotName}"
func (s *VMService) getLocalSnapCephPath(vm *models.VM, snapshotName string) string {
	poolName := "rbdpool"
	if config.C != nil && config.C.Ceph.PoolName != "" {
		poolName = config.C.Ceph.PoolName
	}
	return fmt.Sprintf("%s/localsnap-%d-%s", poolName, vm.ID, snapshotName)
}

// localSnapBackupToCeph converts local qcow2 disk to raw and imports to Ceph RBD


// getDataDiskRBDPath returns Ceph RBD path for a data disk
func (s *VMService) getDataDiskRBDPath(vm *models.VM, device string) string {
	poolName := "rbdpool"
	if config.C != nil && config.C.Ceph.PoolName != "" {
		poolName = config.C.Ceph.PoolName
	}
	return fmt.Sprintf("%s/libvirt-%s-%s", poolName, vm.LibvirtName, device)
}

func (s *VMService) getDataDiskRBDPathFromLibvirtName(libvirtName, device string) string {
	poolName := "rbdpool"
	if config.C != nil && config.C.Ceph.PoolName != "" {
		poolName = config.C.Ceph.PoolName
	}
	return fmt.Sprintf("%s/libvirt-%s-%s", poolName, libvirtName, device)
}

// getLocalSnapDataCephPath returns Ceph RBD path for a local data disk snapshot backup
func (s *VMService) getLocalSnapDataCephPath(vm *models.VM, snapshotName, device string) string {
	poolName := "rbdpool"
	if config.C != nil && config.C.Ceph.PoolName != "" {
		poolName = config.C.Ceph.PoolName
	}
	return fmt.Sprintf("%s/localsnap-%d-%s-%s", poolName, vm.ID, snapshotName, device)
}

// --- Helper wrappers for local/remote node operations ---

func (s *VMService) rbdSnapCreateOnNode(nodeName, rbdPath, snapName string) error {
	if !s.isLocalNode(nodeName) {
		return s.getAgent().RBDSnapCreate(nodeName, rbdPath, snapName)
	}
	return rbdSnapCreate(rbdPath, snapName)
}

func (s *VMService) rbdSnapDeleteOnNode(nodeName, rbdPath, snapName string) error {
	if !s.isLocalNode(nodeName) {
		return s.getAgent().RBDSnapDelete(nodeName, rbdPath, snapName)
	}
	return rbdSnapDelete(rbdPath, snapName)
}

func (s *VMService) rbdSnapRollbackOnNode(nodeName, rbdPath, snapName string) error {
	if !s.isLocalNode(nodeName) {
		return s.getAgent().RBDSnapRollback(nodeName, rbdPath, snapName)
	}
	return rbdSnapRollback(rbdPath, snapName)
}

func (s *VMService) localSnapBackupOnNode(nodeName, diskPath, rbdImagePath string) error {
	if !s.isLocalNode(nodeName) {
		return s.getAgent().LocalSnapToCeph(nodeName, "", diskPath, rbdImagePath)
	}
	return localSnapBackupToCeph(diskPath, rbdImagePath)
}

func (s *VMService) localSnapDeleteOnNode(nodeName, rbdImagePath string) error {
	if !s.isLocalNode(nodeName) {
		return s.getAgent().LocalSnapDeleteFromCeph(nodeName, rbdImagePath)
	}
	return localSnapDeleteFromCeph(rbdImagePath)
}

func (s *VMService) resumeVMOnNode(nodeName, libvirtName string) {
	if !s.isLocalNode(nodeName) {
		s.getAgent().ResumeVM(nodeName, libvirtName)
	} else {
		s.libvirt.ResumeVM(libvirtName)
	}
}
func localSnapBackupToCeph(diskPath, rbdImagePath string) error {
	tmpRaw := fmt.Sprintf("/tmp/localsnap-%d.raw", time.Now().UnixNano())
	defer os.Remove(tmpRaw)

	// Step 1: qemu-img convert qcow2 → raw
	cmd := exec.Command("qemu-img", "convert", "-f", "qcow2", "-O", "raw", diskPath, tmpRaw)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img convert failed: %s: %w", string(output), err)
	}

	// Step 2: rbd import raw → Ceph
	cmd = exec.Command("rbd", "import", tmpRaw, rbdImagePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rbd import failed: %s: %w", string(output), err)
	}

	return nil
}

// localSnapRestoreFromCeph exports RBD image to raw and converts back to qcow2
func localSnapRestoreFromCeph(rbdImagePath, diskPath string) error {
	tmpRaw := fmt.Sprintf("/tmp/localsnap-restore-%d.raw", time.Now().UnixNano())
	defer os.Remove(tmpRaw)

	// Step 1: rbd export Ceph → raw
	cmd := exec.Command("rbd", "export", rbdImagePath, tmpRaw)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rbd export failed: %s: %w", string(output), err)
	}

	// Step 2: qemu-img convert raw → qcow2 (overwrite original)
	newDisk := diskPath + ".new"
	cmd = exec.Command("qemu-img", "convert", "-f", "raw", "-O", "qcow2", tmpRaw, newDisk)
	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(newDisk)
		return fmt.Errorf("qemu-img convert to qcow2 failed: %s: %w", string(output), err)
	}

	// Step 3: Replace original disk
	if err := os.Rename(newDisk, diskPath); err != nil {
		os.Remove(newDisk)
		return fmt.Errorf("replace disk failed: %w", err)
	}

	return nil
}

// localSnapDeleteFromCeph removes the backup RBD image from Ceph
func localSnapDeleteFromCeph(rbdImagePath string) error {
	cmd := exec.Command("rbd", "rm", rbdImagePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rbd rm failed: %s: %w", string(output), err)
	}
	return nil
}


// attachDiskWithRestart stops VM, attaches disk persistently, then starts VM.
// This is needed because i440fx machine type does not support PCI hotplug.
func (s *VMService) attachDiskWithRestart(id uint, nodeName, libvirtName, diskPath, device, storageType, cephPoolImage string, agent *AgentClient) error {
	// Force stop VM (virsh destroy for immediate shutdown)
	if err := agent.ForceStopVM(nodeName, libvirtName); err != nil {
		return fmt.Errorf("停止虚拟机失败: %w", err)
	}
	time.Sleep(3 * time.Second)

	// Attach disk persistently (--persistent flag writes to XML)
	if err := agent.DiskHotAttach(nodeName, libvirtName, diskPath, device, storageType, cephPoolImage); err != nil {
		// Try to start VM even if attach fails
		_ = agent.StartVM(nodeName, libvirtName)
		return fmt.Errorf("挂载磁盘失败: %w", err)
	}

	// Start VM
	if err := agent.StartVM(nodeName, libvirtName); err != nil {
		return fmt.Errorf("启动虚拟机失败: %w", err)
	}

	// Update VM status in DB
	s.db.Model(&models.VM{}).Where("id = ?", id).Update("status", models.VMStatusRunning)

	return nil
}

// AddDataDisk adds a data disk to a running VM (hot-plug)
func (s *VMService) AddDataDisk(id uint, req dto.AddDataDiskRequest) (*models.VMDisk, error) {
	// 1. Get VM
	vm, err := s.Get(id)
	if err != nil {
		return nil, fmt.Errorf("虚拟机不存在")
	}
	if vm.Status != models.VMStatusRunning {
		return nil, fmt.Errorf("虚拟机必须处于运行状态才能添加数据盘")
	}

	// 2. Check existing data disks count
	var existingCount int64
	s.db.Model(&models.VMDisk{}).Where("vm_id = ? AND disk_type = ?", vm.ID, "data").Count(&existingCount)
	if existingCount >= 3 {
		return nil, fmt.Errorf("数据盘数量已达上限(3)")
	}

	// 3. Determine next available device
	devices := []string{"vdb", "vdc", "vdd"}
	var usedDevices []string
	var existingDisks []models.VMDisk
	s.db.Where("vm_id = ?", vm.ID).Find(&existingDisks)
	for _, d := range existingDisks {
		usedDevices = append(usedDevices, d.Device)
	}
	var device string
	for _, dev := range devices {
		found := false
		for _, used := range usedDevices {
			if used == dev {
				found = true
				break
			}
		}
		if !found {
			device = dev
			break
		}
	}
	if device == "" {
		return nil, fmt.Errorf("无可用设备槽位")
	}

	// 4. Determine storage type (inherit from VM)
	storageType := vm.StorageType
	if storageType == "" {
		storageType = models.StorageTypeLocal
	}

	nodeName := vm.NodeName
	libvirtName := vm.LibvirtName
	agent := s.getAgent()

	// 5. Create disk image
	var diskPath string
	var diskFormat string
	if storageType == models.StorageTypeCephRBD {
		cephCfg := config.C.Ceph
		poolImage := fmt.Sprintf("%s/%s-%s", cephCfg.PoolName, libvirtName, device)
		diskPath = poolImage
		diskFormat = "rbd"
		// Create RBD image via agent
		if err := agent.DiskRBDCreate(nodeName, poolImage, req.SizeGB); err != nil {
			return nil, fmt.Errorf("创建Ceph RBD镜像失败: %w", err)
		}
		// Attach disk (stop -> attach-disk --persistent -> start)
		if err := s.attachDiskWithRestart(vm.ID, nodeName, libvirtName, "", device, storageType, poolImage, agent); err != nil {
			// Cleanup RBD on failure
			_ = agent.RBDDiskDelete(nodeName, poolImage)
			return nil, fmt.Errorf("挂载磁盘失败: %w", err)
		}
	} else {
		diskPath = fmt.Sprintf("/opt/nomad/virt/%s-%s.img", libvirtName, device)
		diskFormat = "qcow2"
		// Create local qcow2
		if err := agent.DiskCreate(nodeName, diskPath, "", req.SizeGB); err != nil {
			return nil, fmt.Errorf("创建本地磁盘失败: %w", err)
		}
		// Attach disk (stop -> attach-disk --persistent -> start)
		if err := s.attachDiskWithRestart(vm.ID, nodeName, libvirtName, diskPath, device, storageType, "", agent); err != nil {
			// Cleanup disk on failure
			_ = agent.DiskDelete(nodeName, diskPath)
			return nil, fmt.Errorf("挂载磁盘失败: %w", err)
		}
	}

	// 6. Auto-mount if requested (format + mount + fstab via qemu-guest-agent)
	// Wait for qemu-guest-agent to be ready after VM restart, with retries
	mountPath := ""
	if req.AutoMount {
		mountPath = req.MountPath
		if mountPath == "" {
			mountPath = fmt.Sprintf("/mnt/data%d", existingCount+1)
		}
		formatCmd := fmt.Sprintf(
			"mkfs.ext4 -F /dev/%s && mkdir -p %s && mount /dev/%s %s && echo \"/dev/%s %s ext4 defaults 0 0\" >> /etc/fstab",
			device, mountPath, device, mountPath, device, mountPath,
		)
		// Retry guest-exec up to 5 times (qemu-guest-agent may not be ready immediately after VM start)
		var mountErr error
		for attempt := 0; attempt < 5; attempt++ {
			if attempt > 0 {
				time.Sleep(3 * time.Second)
			}
			result, err := agent.GuestExec(nodeName, libvirtName, formatCmd, 60)
			if err != nil {
				mountErr = err
				log.Printf("Warning: auto-mount guest-exec attempt %d/%d failed for VM %s disk %s: %v",
					attempt+1, 5, vm.Name, device, err)
				continue
			}
			if result.ExitCode != 0 {
				mountErr = fmt.Errorf("exit=%d stderr=%s", result.ExitCode, result.Stderr)
				log.Printf("Warning: auto-mount attempt %d/%d failed for VM %s disk %s: %v",
					attempt+1, 5, vm.Name, device, mountErr)
				continue
			}
			mountErr = nil
			log.Printf("Auto-mount succeeded for VM %s disk %s at %s (attempt %d)", vm.Name, device, mountPath, attempt+1)
			break
		}
		if mountErr != nil {
			log.Printf("Warning: auto-mount failed after all retries for VM %s disk %s: %v", vm.Name, device, mountErr)
		}
	}

	// 7. Create DB record
	dataDisk := &models.VMDisk{
		VMID:        vm.ID,
		DiskType:    "data",
		StorageType: storageType,
		SizeGB:      req.SizeGB,
		DiskPath:    diskPath,
		Device:      device,
		Format:      diskFormat,
		AutoMount:   req.AutoMount,
		MountPath:   mountPath,
	}
	if err := s.db.Create(dataDisk).Error; err != nil {
		return nil, fmt.Errorf("保存磁盘记录失败: %w", err)
	}

	return dataDisk, nil
}

// ResizeDisk resizes a VM disk (supports both system and data disks)
func (s *VMService) ResizeDisk(id, diskID uint, newSizeGB int) error {
	// 1. Get VM
	vm, err := s.Get(id)
	if err != nil {
		return fmt.Errorf("虚拟机不存在")
	}

	// 2. Get disk
	var disk models.VMDisk
	if err := s.db.Where("id = ? AND vm_id = ?", diskID, id).First(&disk).Error; err != nil {
		return fmt.Errorf("磁盘不存在")
	}

	// 3. Validate new size
	if newSizeGB <= disk.SizeGB {
		return fmt.Errorf("新大小(%dGB)必须大于当前大小(%dGB)", newSizeGB, disk.SizeGB)
	}

	// 4. Resize via agent
	nodeName := vm.NodeName
	agent := s.getAgent()
	storageType := disk.StorageType

	if storageType == models.StorageTypeCephRBD {
		if err := agent.DiskResize(nodeName, vm.LibvirtName, disk.DiskPath, newSizeGB, storageType, disk.DiskPath); err != nil {
			return fmt.Errorf("扩容Ceph RBD磁盘失败: %w", err)
		}
	} else {
		// For local disks, must stop VM first (file is locked by QEMU)
		if err := agent.ForceStopVM(nodeName, vm.LibvirtName); err != nil {
			return fmt.Errorf("停止虚拟机失败: %w", err)
		}
		time.Sleep(2 * time.Second)
		if err := agent.DiskResize(nodeName, vm.LibvirtName, disk.DiskPath, newSizeGB, storageType, ""); err != nil {
			// Try to restart VM
			_ = agent.StartVM(nodeName, vm.LibvirtName)
			return fmt.Errorf("扩容本地磁盘失败: %w", err)
		}
		// Restart VM
		if err := agent.StartVM(nodeName, vm.LibvirtName); err != nil {
			return fmt.Errorf("启动虚拟机失败: %w", err)
		}
	}

	// 5. Update DB
	if err := s.db.Model(&disk).Update("size_gb", newSizeGB).Error; err != nil {
		return fmt.Errorf("更新磁盘大小失败: %w", err)
	}

	return nil
}


// BatchValidateCreate 批量创建前验证
func (s *VMService) BatchValidateCreate(items []dto.BatchCreateVMItem) *dto.BatchValidateResponse {
	resp := &dto.BatchValidateResponse{Valid: true, Items: make([]dto.BatchValidateItem, len(items))}
	nameSet := make(map[string]bool)

	// Pre-load existing VM names
	var existingVMs []models.VM
	s.db.Where("deleted_at IS NULL").Select("name").Find(&existingVMs)
	existNameSet := make(map[string]bool)
	for _, v := range existingVMs {
		existNameSet[v.Name] = true
	}

	// Pre-load reference data
	var projects []models.Project
	s.db.Where("deleted_at IS NULL").Find(&projects)
	projectMap := make(map[string]uint)
	for _, p := range projects {
		projectMap[p.DisplayName] = p.ID
	}

	var nodes []string
	if s.nomadService != nil {
		nodes = s.agentClient.GetNodes()
	}

	var images []models.Image
	s.db.Where("deleted_at IS NULL AND status = ?", models.ImageStatusActive).Find(&images)
	imageMap := make(map[string]uint)
	for _, img := range images {
		imageMap[img.Name] = img.ID
	}

	var flavors []models.Flavor
	s.db.Where("enabled = ?", true).Find(&flavors)
	flavorMap := make(map[string]uint)
	for _, f := range flavors {
		flavorMap[f.DisplayName] = f.ID
	}

	var networks []models.Network
	s.db.Where("deleted_at IS NULL AND status = ?", "active").Find(&networks)
	networkMap := make(map[string]string)
	for _, n := range networks {
		if n.BridgeName != "" {
			networkMap[n.BridgeName] = n.Name
		}
	}

	nameRegex := regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9\-]{1,63}$`)
	hostnameRegex := regexp.MustCompile(`^[a-z0-9][a-z0-9\-\.]{0,62}$`)
	yesOrNo := map[string]bool{"是": true, "否": false, "yes": true, "no": false, "Y": true, "N": true, "y": true, "n": true}

	for i, item := range items {
		vi := dto.BatchValidateItem{Index: item.Index, Name: item.Name}

		if item.Name == "" {
			vi.Errors = append(vi.Errors, "VM name is required")
		} else if !nameRegex.MatchString(item.Name) {
			vi.Errors = append(vi.Errors, "VM name format invalid (alphanumeric and hyphens only, 2-64 chars)")
		} else if nameSet[item.Name] {
			vi.Errors = append(vi.Errors, "Duplicate VM name")
		} else if existNameSet[item.Name] {
			vi.Errors = append(vi.Errors, fmt.Sprintf("VM name [%s] already exists", item.Name))
		} else {
			nameSet[item.Name] = true
		}

		if item.Hostname != "" && !hostnameRegex.MatchString(item.Hostname) {
			vi.Errors = append(vi.Errors, "Hostname format invalid (lowercase alphanumeric, hyphens, dots)")
		}

		if item.ProjectName == "" {
			vi.Errors = append(vi.Errors, "Project is required")
		} else if _, ok := projectMap[item.ProjectName]; !ok {
			vi.Errors = append(vi.Errors, fmt.Sprintf("Project [%s] not found", item.ProjectName))
		}

		if item.NodeName != "" {
			found := false
			for _, n := range nodes {
				if n == item.NodeName {
					found = true
					break
				}
			}
			if !found {
				vi.Errors = append(vi.Errors, fmt.Sprintf("Node [%s] not found", item.NodeName))
			}
		}

		if item.ImageName == "" {
			vi.Errors = append(vi.Errors, "Image is required")
		} else if _, ok := imageMap[item.ImageName]; !ok {
			vi.Errors = append(vi.Errors, fmt.Sprintf("Image [%s] not found or inactive", item.ImageName))
		}

		if item.FlavorName == "" {
			vi.Errors = append(vi.Errors, "Flavor is required")
		} else if _, ok := flavorMap[item.FlavorName]; !ok {
			vi.Errors = append(vi.Errors, fmt.Sprintf("Flavor [%s] not found or disabled", item.FlavorName))
		}

		if item.StorageType != "local" && item.StorageType != "ceph-rbd" {
			vi.Errors = append(vi.Errors, "Storage type must be local or ceph-rbd")
		}

		if item.DiskSizeGB < 10 || item.DiskSizeGB > 1000 {
			vi.Errors = append(vi.Errors, "System disk must be 10-1000 GB")
		}

		for _, size := range []int{item.DataDisk1GB, item.DataDisk2GB, item.DataDisk3GB} {
			if size < 0 {
				vi.Errors = append(vi.Errors, "Data disk size cannot be negative")
				break
			}
			if size > 0 && (size < 1 || size > 2000) {
				vi.Errors = append(vi.Errors, "Data disk must be 1-2000 GB")
				break
			}
		}

		if item.Bridge != "" {
			if _, ok := networkMap[item.Bridge]; !ok {
				vi.Errors = append(vi.Errors, fmt.Sprintf("Network [%s] not found", item.Bridge))
			}
		}

		if item.RootPassword == "" || len(item.RootPassword) < 6 {
			vi.Errors = append(vi.Errors, "Root password required (min 6 chars)")
		}

		if item.CreateUser != "" {
			if _, ok := yesOrNo[item.CreateUser]; !ok {
				vi.Errors = append(vi.Errors, "Create user field must be YES or NO")
			} else if yesOrNo[item.CreateUser] {
				if item.UserName == "" {
					vi.Errors = append(vi.Errors, "Username is required when creating user")
				}
				if item.UserPassword == "" || len(item.UserPassword) < 6 {
					vi.Errors = append(vi.Errors, "User password required (min 6 chars)")
				}
			}
		}

		resp.Items[i] = vi
		if len(vi.Errors) > 0 {
			resp.Valid = false
		}
	}

	return resp
}

// BatchCreate 批量创建虚拟机
func (s *VMService) BatchCreate(items []dto.BatchCreateVMItem, creatorID uint) *dto.BatchResponse {
	result := &dto.BatchResponse{Total: len(items)}

	for _, item := range items {
		var project models.Project
		s.db.Where("display_name = ? AND deleted_at IS NULL", item.ProjectName).First(&project)

		var image models.Image
		s.db.Where("name = ? AND status = ?", item.ImageName, models.ImageStatusActive).First(&image)

		var flavor models.Flavor
		s.db.Where("display_name = ? AND enabled = ?", item.FlavorName, true).First(&flavor)

		req := &VMCreateRequest{
			Name:         item.Name,
			ProjectID:    project.ID,
			Hostname:     item.Hostname,
			NodeName:     item.NodeName,
			ImageID:      image.ID,
			FlavorID:     flavor.ID,
			StorageType:  item.StorageType,
			DiskSize:     item.DiskSizeGB,
			NetworkMode:  "nat",
			Bridge:       item.Bridge,
			RootPassword: item.RootPassword,
		}

		if item.DataDisk1GB > 0 {
			req.DataDisks = append(req.DataDisks, dto.DataDiskCreateInfo{SizeGB: item.DataDisk1GB})
		}
		if item.DataDisk2GB > 0 {
			req.DataDisks = append(req.DataDisks, dto.DataDiskCreateInfo{SizeGB: item.DataDisk2GB})
		}
		if item.DataDisk3GB > 0 {
			req.DataDisks = append(req.DataDisks, dto.DataDiskCreateInfo{SizeGB: item.DataDisk3GB})
		}

		if item.CreateUser != "" && (item.CreateUser == "YES" || item.CreateUser == "yes" || item.CreateUser == "Y" || item.CreateUser == "y") {
			req.UserName = item.UserName
			req.UserPassword = item.UserPassword
		}

		_, err := s.Create(req, creatorID)
		ri := dto.BatchResultItem{Name: item.Name}
		if err != nil {
			ri.Success = false
			ri.Message = err.Error()
		} else {
			ri.Success = true
		}
		result.Items = append(result.Items, ri)
	}

	for _, ri := range result.Items {
		if ri.Success {
			result.Success++
		} else {
			result.Failed++
		}
	}

	return result
}

// GetRecoveryOptions 获取故障恢复选项
func (s *VMService) GetRecoveryOptions(id uint) (*dto.RecoveryOptionsResponse, error) {
	var vm models.VM
	if err := s.db.Preload("Disks").First(&vm, id).Error; err != nil {
		return nil, errors.New("虚拟机不存在")
	}

	// 检查状态：只有 stopped/error/created 才能恢复
	if vm.Status != models.VMStatusStopped && vm.Status != models.VMStatusError && vm.Status != models.VMStatusCreated {
		return nil, fmt.Errorf("虚拟机状态为 %s，只有 stopped/error/created 状态才可恢复", vm.Status)
	}

	resp := &dto.RecoveryOptionsResponse{
		Eligible:    true,
		StorageType: vm.StorageType,
		VMName:      vm.Name,
		CPUCores:    vm.CPU,
		MemoryMB:    vm.Memory,
	}

	// 本地存储：查询快照
	if vm.StorageType == models.StorageTypeLocal {
		var snapshots []models.VMSnapshot
		s.db.Where("vm_id = ?", vm.ID).Order("created_at DESC").Find(&snapshots)

		if len(snapshots) == 0 {
			resp.Eligible = false
			resp.NoSnapshotReason = "该虚拟机为本地存储且无快照备份，无法进行故障恢复或冷迁移。请先为虚拟机创建快照。"
		} else {
			resp.DataLossWarning = "将从所选快照恢复磁盘数据到目标节点，恢复过程中虚拟机将重新创建。"
			for _, snap := range snapshots {
				resp.Snapshots = append(resp.Snapshots, dto.SnapshotOption{
					SnapshotID:   snap.ID,
					Name:         snap.Name,
					SnapshotName: snap.SnapshotName,
					Description:  snap.Description,
					CreatedAt:    snap.CreatedAt.Format("2006-01-02 15:04:05"),
				})
			}
		}
	}

	// 获取节点列表
	if s.nomadService == nil {
		return nil, errors.New("Nomad 服务不可用")
	}
	nodes, err := s.nomadService.GetNodes()
	if err != nil {
		return nil, fmt.Errorf("获取节点列表失败: %w", err)
	}

	// 解析源节点的 Nomad 名称
	sourceNomadNode := vm.NodeName
	if sourceNomadNode != "" && s.nomadService != nil {
		sourceNomadNode = s.nomadService.ResolveNodeName(vm.NodeName)
	}

	for _, node := range nodes {
		opt := dto.RecoveryNodeOption{
			NodeName: node.Name,
			Status:   node.Status,
		}
		if node.Resources != nil {
			opt.AvailableCores = node.Resources.Cores
			opt.AvailableMemory = node.Resources.MemoryMB
			if node.Resources.AllocatedMem > 0 {
				opt.AvailableMemory -= node.Resources.AllocatedMem
			}
		}
		// 标记源节点
		if node.Name == sourceNomadNode {
			opt.IsSourceNode = true
		}
		// 查询该节点上的所有活跃网络
		var networks []models.Network
		s.db.Where("node_name = ? AND status = ?", node.Name, models.NetworkStatusActive).
			Find(&networks)
		for _, n := range networks {
			opt.Networks = append(opt.Networks, dto.RecoveryNetworkOption{
				NetworkName: n.Name,
				BridgeName: n.BridgeName,
				Subnet:      n.Subnet,
				Gateway:     n.Gateway,
			})
		}
		resp.Nodes = append(resp.Nodes, opt)
	}

	// 填充源 VM 网络名称
	if vm.Bridge != "" {
		var origNet models.Network
		if s.db.Where("bridge_name = ? AND node_name = ?", vm.Bridge, vm.NodeName).First(&origNet).Error == nil {
			resp.OriginalNetwork = origNet.Name
		}
	}

	return resp, nil
}

// DisasterRecover 故障恢复
func (s *VMService) DisasterRecover(id uint, req *dto.DisasterRecoverRequest) error {
	if s.nomadService == nil {
		return errors.New("Nomad 服务不可用")
	}

	var vm models.VM
	if err := s.db.Preload("Disks").First(&vm, id).Error; err != nil {
		return errors.New("虚拟机不存在")
	}

	// 校验状态
	if vm.Status != models.VMStatusStopped && vm.Status != models.VMStatusError && vm.Status != models.VMStatusCreated {
		return fmt.Errorf("虚拟机状态为 %s，只有 stopped/error/created 状态才可恢复", vm.Status)
	}

	// 解析目标节点 Nomad 名称
	targetNomadNode := req.TargetNode
	if s.nomadService != nil {
		targetNomadNode = s.nomadService.ResolveNodeName(req.TargetNode)
	}

	// 解析源节点
	sourceNomadNode := vm.NodeName
	if sourceNomadNode != "" && s.nomadService != nil {
		sourceNomadNode = s.nomadService.ResolveNodeName(vm.NodeName)
	}

	// 目标节点不能与源节点相同
	if targetNomadNode == sourceNomadNode && sourceNomadNode != "" {
		return errors.New("目标节点不能与当前节点相同")
	}

	// 检查目标节点健康
	if s.agentClient != nil {
		if _, err := s.agentClient.NodeHealth(targetNomadNode); err != nil {
			return fmt.Errorf("目标节点 %s 不可达: %w", req.TargetNode, err)
		}
	}

	// 检查目标节点资源
	nodes, err := s.nomadService.GetNodes()
	if err != nil {
		return fmt.Errorf("获取节点列表失败: %w", err)
	}
	for _, node := range nodes {
		if node.Name == targetNomadNode && node.Resources != nil {
			availMem := node.Resources.MemoryMB - node.Resources.AllocatedMem
			if vm.CPU > 0 && vm.Memory > 0 {
				if node.Resources.Cores < vm.CPU {
					return fmt.Errorf("目标节点可用 CPU 核心数不足（需要 %d，可用 %d）", vm.CPU, node.Resources.Cores)
				}
				if availMem < vm.Memory {
					return fmt.Errorf("目标节点可用内存不足（需要 %dMB，可用约 %dMB）", vm.Memory, availMem)
				}
			}
		}
	}

	var libvirtName, jobID, diskPath, diskFormat string
	var cloudInitUserData, cloudInitMetaData, cloudInitNetworkConfig string
	var dataDiskParams []DataDiskParams
	var isRestart bool

	if vm.StorageType == models.StorageTypeCephRBD {
		// Ceph RBD：复用已有磁盘，跳过创建
		libvirtName = vm.LibvirtName
		cephCfg := config.C.Ceph
		diskPath = fmt.Sprintf("%s/libvirt-%s", cephCfg.PoolName, libvirtName)
		diskFormat = "rbd"

		// 构建数据盘参数（使用已有路径）
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" {
				dataDiskParams = append(dataDiskParams, DataDiskParams{
					StorageType: dd.StorageType,
					SizeGB:      dd.SizeGB,
					Device:      dd.Device,
					DiskPath:    dd.DiskPath,
					AutoMount:   dd.AutoMount,
					MountPath:   dd.MountPath,
				})
			}
		}
	} else {
		libvirtName = fmt.Sprintf("cm-%s-%d", sanitizeName(vm.Name), time.Now().Unix())
		diskPath = fmt.Sprintf("/opt/nomad/virt/%s.img", libvirtName)
		diskFormat = "qcow2"

			if req.SnapshotID > 0 {
				// 本地存储 + 快照恢复：将 Ceph 快照转为 RBD 镜像，VM 以 Ceph RBD 存储
				var snapshot models.VMSnapshot
				if err := s.db.First(&snapshot, req.SnapshotID).Error; err != nil {
					return errors.New("快照不存在")
				}
				if snapshot.VMID != vm.ID {
					return errors.New("快照不属于该虚拟机")
				}
				rbdBackupPath := s.getLocalSnapCephPath(&vm, snapshot.SnapshotName)
				cephCfg := config.C.Ceph
				newRBDPath := fmt.Sprintf("%s/libvirt-%s", cephCfg.PoolName, libvirtName)
				// 将快照 RBD 镜像重命名为 VM 的 RBD 镜像
				fmt.Printf("快照恢复: rbd mv %s -> %s\n", rbdBackupPath, newRBDPath)
				cmd := exec.Command("rbd", "mv", rbdBackupPath, newRBDPath)
				if output, err := cmd.CombinedOutput(); err != nil {
					return fmt.Errorf("rbd mv 失败: %s: %w", string(output), err)
				}
				diskPath = newRBDPath
				diskFormat = "rbd"
				isRestart = true

				// 数据盘也从 Ceph 快照恢复为 RBD 镜像
				for _, dd := range vm.Disks {
					if dd.DiskType == "data" {
						ddSnapPath := s.getLocalSnapDataCephPath(&vm, snapshot.SnapshotName, dd.Device)
						newDDRBDPath := s.getDataDiskRBDPathFromLibvirtName(libvirtName, dd.Device)
						fmt.Printf("快照恢复数据盘: rbd mv %s -> %s\n", ddSnapPath, newDDRBDPath)
						cmd := exec.Command("rbd", "mv", ddSnapPath, newDDRBDPath)
						if output, err := cmd.CombinedOutput(); err != nil {
							fmt.Printf("Warning: 数据盘 %s rbd mv 失败: %s\n", dd.Device, string(output))
						} else {
							dataDiskParams = append(dataDiskParams, DataDiskParams{
								StorageType: models.StorageTypeCephRBD,
								SizeGB:      dd.SizeGB,
								Device:      dd.Device,
								DiskPath:    newDDRBDPath,
								AutoMount:   dd.AutoMount,
								MountPath:   dd.MountPath,
							})
						}
					}
				}
		} else {
			return errors.New("本地存储虚拟机无快照备份，无法进行故障恢复")
		}
	}

	jobID = fmt.Sprintf("cm-vm-%s-%d", sanitizeName(vm.Name), time.Now().Unix())

	// 查找网络信息：优先使用用户选择的网络，否则用 VM 原始网络
	bridge := vm.Bridge
	subnet := ""
	gateway := ""
	var networkName string
	if req.TargetNetwork != "" {
		var targetNet models.Network
		if err := s.db.Where("name = ? AND node_name = ?", req.TargetNetwork, req.TargetNode).First(&targetNet).Error; err == nil {
			bridge = targetNet.BridgeName
			subnet = targetNet.Subnet
			gateway = targetNet.Gateway
			networkName = targetNet.Name
		}
	}
	if bridge == "" {
		bridge = "virbr0"
	}
	if subnet == "" {
		var net models.Network
		if err := s.db.Where("bridge_name = ?", bridge).First(&net).Error; err == nil {
			subnet = net.Subnet
			gateway = net.Gateway
			networkName = net.Name
		}
	}
	if networkName == "" {
		networkName = "default"
	}

		// 判断是否需要 cloud-init 网络重配（目标网络与源网络不同时）
		networkChanged := false
		if req.TargetNetwork != "" && vm.Bridge != "" {
			var origNet models.Network
			if s.db.Where("bridge_name = ? AND node_name = ?", vm.Bridge, vm.NodeName).First(&origNet).Error == nil {
				networkChanged = origNet.Name != req.TargetNetwork
			}
		}
		if networkChanged && vm.MACAddress != "" {
			newInstanceID := fmt.Sprintf("recovery-%s-%d", libvirtName, time.Now().Unix())
			hostname := vm.Hostname
			if hostname == "" {
				hostname = libvirtName
			}
			ciConfig := &CloudInitConfig{
				HostName:   hostname,
				InstanceID: newInstanceID,
				NoReboot:   true,
			}
			cloudInitUserData, cloudInitMetaData = s.buildCloudInitData(libvirtName, ciConfig)
			cloudInitNetworkConfig = fmt.Sprintf(
				"network:\n  version: 2\n  ethernets:\n    match:\n      macaddress: '%s'\n    dhcp4: true\n    dhcp6: false\n",
				vm.MACAddress)
			fmt.Printf("Network changed: %s -> %s, cloud-init network reconfig enabled\n", vm.Bridge, bridge)
		}

	// 自定义网桥时在目标节点添加 DHCP 绑定
	if bridge != "virbr0" && s.agentClient != nil && vm.MACAddress != "" && vm.IPAddress != "" {
				if networkName != "" {
			if err := s.agentClient.DHCPHostAdd(targetNomadNode, networkName, vm.MACAddress, vm.IPAddress); err != nil {
				fmt.Printf("Warning: failed to add DHCP host binding on recovery: %v\n", err)
			}
		}
	}

	// 构建参数
	isRestart = isRestart || vm.StorageType == models.StorageTypeCephRBD
	// 快照恢复转 Ceph 时，使用 ceph-rbd 作为存储类型
	storageType := vm.StorageType
	if req.SnapshotID > 0 && diskFormat == "rbd" {
		storageType = models.StorageTypeCephRBD
	}
	jobParams := &VMJobParams{
		JobID:             jobID,
		LibvirtName:       libvirtName,
		Hostname:          vm.Hostname,
		CPU:               vm.CPU,
		MemoryMB:          vm.Memory,
		DiskSizeGB:        vm.DiskSize / 1024, // MB to GB
		StorageType:       storageType,
		NetworkMode:       vm.NetworkMode,
		Bridge:            bridge,
		NetworkName:       networkName,
		CloudInitUserData: cloudInitUserData,
		CloudInitMetaData: cloudInitMetaData,
		RootPassword:      req.RootPassword,
		PreferNode:        targetNomadNode,
		ProjectID:         vm.ProjectID,
		MACAddress:        vm.MACAddress,
		Subnet:            subnet,
		Gateway:           gateway,
		IsRestart:              isRestart,
		SkipDiskCreate:         isRestart,
		CloudInitNetworkConfig: cloudInitNetworkConfig,
		DataDisks:              dataDiskParams,
	}

	// 构建并提交 Nomad Job
	nomadJob, err := BuildVMJob(jobParams)
	if err != nil {
		return fmt.Errorf("构建 Nomad Job 失败: %w", err)
	}

	// Best-effort 停止旧 Nomad job
	if vm.NomadJobID != "" {
		s.nomadService.StopJob(vm.NomadJobID, true)
	}

	// 清理旧节点上的残留 VM 定义（用旧 libvirtName），防止 agent sync 覆盖 node_name
	oldLibvirtName := vm.LibvirtName
	if s.agentClient != nil && sourceNomadNode != "" && sourceNomadNode != targetNomadNode {
		if err := s.agentClient.DeleteVM(sourceNomadNode, oldLibvirtName); err != nil {
			fmt.Printf("Warning: failed to undefine VM %s on old node %s: %v\n", oldLibvirtName, sourceNomadNode, err)
		} else {
			fmt.Printf("Cleaned up stale VM definition %s on old node %s\n", oldLibvirtName, sourceNomadNode)
		}
		// 清理源节点上的端口映射规则
		portCount := s.cleanupPortForwards(&vm)
		if portCount > 0 {
			fmt.Printf("Cleaned up %d port forwarding rules for VM %s\n", portCount, vm.Name)
		}
		// 清理源节点上的旧本地磁盘文件
		oldDiskPath := vm.DiskPath
		for _, dd := range vm.Disks {
			if dd.DiskType == "data" && dd.DiskPath != "" && !strings.HasPrefix(dd.DiskPath, "rbdpool/") {
				go func(p, node string) {
					if err := s.agentClient.DeleteDisk(node, p); err != nil {
						fmt.Printf("Warning: failed to delete old data disk %s on %s: %v\n", p, node, err)
					} else {
						fmt.Printf("Cleaned up old data disk %s on %s\n", p, node)
					}
				}(dd.DiskPath, sourceNomadNode)
			}
		}
		if oldDiskPath != "" && !strings.HasPrefix(oldDiskPath, "rbdpool/") {
			go func(p, node string) {
				if err := s.agentClient.DeleteDisk(node, p); err != nil {
					fmt.Printf("Warning: failed to delete old disk %s on %s: %v\n", p, node, err)
				} else {
					fmt.Printf("Cleaned up old disk %s on %s\n", p, node)
				}
			}(oldDiskPath, sourceNomadNode)
		}
	}

	_, err = s.nomadService.RegisterJob(nomadJob)
	if err != nil {
		return fmt.Errorf("提交 Nomad Job 失败: %w", err)
	}
	fmt.Printf("Disaster recovery job %s submitted for VM %s -> node %s\n", jobID, vm.Name, targetNomadNode)

	// 更新数据库
	updates := map[string]interface{}{
		"node_name":    req.TargetNode,
		"nomad_job_id": jobID,
		"status":       models.VMStatusScheduling,
	}

	if vm.StorageType == models.StorageTypeLocal {
		updates["libvirt_name"] = libvirtName
		updates["disk_path"] = diskPath
		// 快照恢复时转为 Ceph RBD 存储
		if req.SnapshotID > 0 && diskFormat == "rbd" {
			updates["storage_type"] = models.StorageTypeCephRBD
		}
	}

	s.db.Model(&vm).Updates(updates)

	// 本地存储时更新磁盘记录
	if vm.StorageType == models.StorageTypeLocal {
		s.db.Model(&models.VMDisk{}).Where("vm_id = ? AND disk_type = ?", vm.ID, "system").
			Updates(map[string]interface{}{
				"disk_path":    diskPath,
				"format":       diskFormat,
			})
		// 快照恢复转 Ceph 时更新系统盘 storage_type
		if req.SnapshotID > 0 && diskFormat == "rbd" {
			s.db.Model(&models.VMDisk{}).Where("vm_id = ? AND disk_type = ?", vm.ID, "system").
				Updates(map[string]interface{}{"storage_type": models.StorageTypeCephRBD})
		}
		for _, dd := range dataDiskParams {
			diskUpdate := map[string]interface{}{
				"disk_path": dd.DiskPath,
			}
			if dd.StorageType == models.StorageTypeCephRBD {
				diskUpdate["format"] = "rbd"
				diskUpdate["storage_type"] = models.StorageTypeCephRBD
			} else {
				diskUpdate["format"] = "qcow2"
				diskUpdate["storage_type"] = "local"
			}
			s.db.Model(&models.VMDisk{}).Where("vm_id = ? AND disk_path = ?", vm.ID, dd.DiskPath).
				Updates(diskUpdate)
		}
	}

	// 快照恢复后清理该 VM 的所有其他快照（DB + Ceph 备份）
	if req.SnapshotID > 0 && diskFormat == "rbd" {
		var snapshots []models.VMSnapshot
		s.db.Where("vm_id = ? AND id != ?", id, req.SnapshotID).Find(&snapshots)
		for _, snap := range snapshots {
			// 清理 Ceph 上的系统盘备份
			sysBackupPath := s.getLocalSnapCephPath(&vm, snap.SnapshotName)
			cmd := exec.Command("rbd", "rm", sysBackupPath)
			cmd.CombinedOutput()
		}
		for _, snap := range snapshots {
			// 清理 Ceph 上的数据盘备份
			for _, dd := range vm.Disks {
				if dd.DiskType == "data" {
					ddBackupPath := s.getLocalSnapDataCephPath(&vm, snap.SnapshotName, dd.Device)
					cmd := exec.Command("rbd", "rm", ddBackupPath)
					cmd.CombinedOutput()
				}
			}
		}
		// 删除 DB 记录
		if len(snapshots) > 0 {
			var snapIDs []uint
			for _, snap := range snapshots {
				snapIDs = append(snapIDs, snap.ID)
			}
			s.db.Where("id IN ?", snapIDs).Delete(&models.VMSnapshot{})
			fmt.Printf("Cleaned up %d old snapshots for VM %d\n", len(snapIDs), id)
		}
	}

	return nil
}
