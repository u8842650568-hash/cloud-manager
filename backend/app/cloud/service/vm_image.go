package service

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"bdc/cloud-manager/app/cloud/dto"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/config"

	"gorm.io/gorm"
)

// VMImageService handles VM-to-image conversion.
// Backend orchestrates the flow; heavy operations are delegated to the agent on host nodes.
type VMImageService struct {
	db           *gorm.DB
	vmService    *VMService
	imageService *ImageService
	agentClient  *AgentClient
}

// NewVMImageService creates a new VMImageService
func NewVMImageService(db *gorm.DB, nomadService *NomadService, agentClient *AgentClient) *VMImageService {
	return &VMImageService{
		db:           db,
		vmService:    NewVMService(db, nomadService),
		imageService: NewImageService(db),
		agentClient:  agentClient,
	}
}

// MakeImage converts a VM's disk into a standalone base image.
// The VM must be stopped. Disk is flattened, personalization cleaned, distributed to all nodes + Ceph RBD.
func (s *VMImageService) MakeImage(vmID uint, req *dto.MakeImageRequest) (*dto.MakeImageResponse, error) {
	// 1. Validate VM exists
	vm, err := s.vmService.Get(vmID)
	if err != nil {
		return nil, fmt.Errorf("虚拟机不存在: %w", err)
	}

	// 2. Validate VM state - only stopped VMs can make image
	if vm.Status == models.VMStatusPendingDelete {
		return nil, errors.New("该虚拟机正在删除中，无法制作镜像")
	}
	if vm.Status == models.VMStatusScheduling {
		return nil, errors.New("该虚拟机正在调度中，请稍后再试")
	}
	if vm.Status != models.VMStatusStopped && vm.Status != models.VMStatusCreated {
		return nil, errors.New("请先停止虚拟机后再制作镜像，运行中的虚拟机无法保证数据一致性")
	}

	// 3. Sanitize image name
	imageName := strings.TrimSpace(req.Name)
	if !strings.HasSuffix(strings.ToLower(imageName), ".qcow2") {
		imageName += ".qcow2"
	}
	imageName = strings.ReplaceAll(imageName, " ", "-")

	targetPath := filepath.Join("/opt/nomad/virt/images", imageName)

	// 4. Check no duplicate name in database
	var count int64
	s.db.Model(&models.Image{}).Where("name = ?", imageName).Count(&count)
	if count > 0 {
		return nil, fmt.Errorf("同名镜像已存在: %s", imageName)
	}

	// Resolve agent node name from VM's node name
	agentNode := s.agentClient.ResolveNodeName(vm.NodeName)

	// 5. Flatten disk based on storage type
	log.Printf("[MakeImage] Flattening disk for VM %s (storage=%s, node=%s)", vm.LibvirtName, vm.StorageType, agentNode)

	if vm.StorageType == "ceph-rbd" {
		rbdPath := s.getSystemDiskPath(vm)
		if rbdPath == "" {
			return nil, fmt.Errorf("找不到虚拟机的 RBD 系统盘路径")
		}

		// Flatten RBD COW clone
		if err := s.agentClient.ImageFlattenRBD(agentNode, rbdPath); err != nil {
			return nil, fmt.Errorf("RBD 磁盘独立化失败: %w", err)
		}

		// Export RBD to local qcow2
		log.Printf("[MakeImage] Exporting RBD %s to %s", rbdPath, targetPath)
		if err := s.agentClient.ImageExportRBD(agentNode, rbdPath, targetPath); err != nil {
			return nil, fmt.Errorf("RBD 导出失败: %w", err)
		}
	} else {
		// Local qcow2: convert to standalone (merge backing file)
		sourcePath := vm.DiskPath
		log.Printf("[MakeImage] Flattening local disk %s -> %s", sourcePath, targetPath)
		if err := s.agentClient.ImageFlattenLocal(agentNode, sourcePath, targetPath); err != nil {
			return nil, fmt.Errorf("本地磁盘独立化失败: %w", err)
		}
	}

	// 6. Clean personalization data (agent has qemu-nbd + mount access)
	log.Printf("[MakeImage] Cleaning personalization data from %s on %s", targetPath, agentNode)
	if err := s.agentClient.ImageCleanPersonalization(agentNode, targetPath); err != nil {
		log.Printf("[MakeImage] WARNING: clean personalization failed (non-fatal): %v", err)
	}

	// 7. Distribute to other nodes via SCP
	log.Printf("[MakeImage] Distributing %s to all nodes", targetPath)
	if err := s.distributeToNodes(vm.NodeName, targetPath); err != nil {
		log.Printf("[MakeImage] WARNING: distribution had errors: %v", err)
	}

	// 8. Import to Ceph RBD (any node can do it - RBD is cluster-wide)
	rbdPath := ""
	if config.C.Ceph.PoolName != "" {
		log.Printf("[MakeImage] Importing to Ceph RBD")
		baseName := strings.TrimSuffix(imageName, filepath.Ext(imageName))
		baseName = strings.ReplaceAll(baseName, ".", "-")
		baseName = strings.ReplaceAll(baseName, " ", "-")
		baseName = strings.ToLower(baseName)

		rbdPath, err = s.agentClient.ImageImportRBD(agentNode, targetPath, config.C.Ceph.PoolName, baseName)
		if err != nil {
			log.Printf("[MakeImage] WARNING: RBD import failed (image still usable locally): %v", err)
		}
	}

	// 9. Register in database
	log.Printf("[MakeImage] Registering image %s in database", imageName)
	image := &models.Image{
		Name:        imageName,
		Path:        targetPath,
		RbdPath:     rbdPath,
		RbdSynced:   rbdPath != "",
		Format:      "qcow2",
		VirtualSize: 0,
		ActualSize:  0,
		Status:      models.ImageStatusActive,
		Category:    models.ImageCategoryBase,
		Description: req.Description,
	}

	// Get actual sizes via agent (try qemu-img info on the node)
	info, err := s.getImageQemuInfo(agentNode, targetPath)
	if err == nil {
		image.VirtualSize = info.VirtualSize
		image.ActualSize = info.ActualSize
		image.Format = info.Format
	}

	if err := s.db.Create(image).Error; err != nil {
		return nil, fmt.Errorf("注册镜像失败: %w", err)
	}

	log.Printf("[MakeImage] Image created successfully: ID=%d, Name=%s, RBD=%s", image.ID, imageName, rbdPath)

	return &dto.MakeImageResponse{
		ImageID:   image.ID,
		ImageName: imageName,
		Status:    "completed",
		Message:   fmt.Sprintf("镜像 %s 制作完成", imageName),
	}, nil
}

// getSystemDiskPath returns the RBD path for the VM's system disk from its disk records.
func (s *VMImageService) getSystemDiskPath(vm *models.VM) string {
	for _, disk := range vm.Disks {
		if disk.DiskType == "system" && disk.StorageType == "ceph-rbd" {
			return disk.DiskPath
		}
	}
	if vm.StorageType == "ceph-rbd" && vm.LibvirtName != "" {
		cephCfg := config.C.Ceph
		return fmt.Sprintf("%s/libvirt-%s", cephCfg.PoolName, vm.LibvirtName)
	}
	return ""
}

// imageQemuInfo holds image size info
type imageQemuInfo struct {
	VirtualSize int64  `json:"virtual_size"`
	ActualSize  int64  `json:"actual_size"`
	Format      string `json:"format"`
}

// getImageQemuInfo gets qemu-img info from the agent
func (s *VMImageService) getImageQemuInfo(nodeName, imagePath string) (*imageQemuInfo, error) {
	result, err := s.agentClient.ImageInfo(nodeName, imagePath)
	if err != nil {
		return nil, err
	}
	info := &imageQemuInfo{}
	if v, ok := result["format"]; ok {
		info.Format = fmt.Sprintf("%v", v)
	}
	if v, ok := result["virtual_size"]; ok {
		switch n := v.(type) {
		case float64:
			info.VirtualSize = int64(n)
		case int64:
			info.VirtualSize = n
		}
	}
	if v, ok := result["actual_size"]; ok {
		switch n := v.(type) {
		case float64:
			info.ActualSize = int64(n)
		case int64:
			info.ActualSize = n
		}
	}
	return info, nil
}

// distributeToNodes delegates image distribution to the agent on the source node
func (s *VMImageService) distributeToNodes(sourceNodeName, filePath string) error {
	// nodeMap is derived from agent node configuration;
	// in production, these should be loaded from config.C.Agent.Nodes.
	nodeMap := map[string]string{
		"nomad-node1": "10.0.0.1",
		"nomad-node2": "10.0.0.2",
		"nomad-node3": "10.0.0.3",
	}

	var targets []string
	for name, ip := range nodeMap {
		if name == sourceNodeName {
			continue
		}
		targets = append(targets, ip)
	}

	if len(targets) == 0 {
		return nil
	}

	agentNode := s.agentClient.ResolveNodeName(sourceNodeName)
	return s.agentClient.ImageDistribute(agentNode, filePath, targets)
}
