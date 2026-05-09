package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"bdc/cloud-manager/config"
	"bdc/cloud-manager/app/cloud/models"
	"gorm.io/gorm"
)

// ImageService handles image management operations
type ImageService struct {
	db            *gorm.DB
	imageDir      string // /var/lib/libvirt/images
	supportedExts map[string]bool
}

// NewImageService creates a new image service
func NewImageService(db *gorm.DB) *ImageService {
	return &ImageService{
		db:       db,
		imageDir: "/var/lib/libvirt/images",
		supportedExts: map[string]bool{
			".qcow2": true,
			".raw":   true,
			".iso":   true,
		},
	}
}

// ImageInfo from qemu-img info command
type qemuImageInfo struct {
	Filename     string `json:"filename"`
	Format       string `json:"format"`
	VirtualSize  int64  `json:"virtual-size"`
	ActualSize   int64  `json:"actual-size"`
	DirtyFlag    bool   `json:"dirty-flag"`
	BackingFile  string `json:"backing-filename,omitempty"`
}

// List returns paginated list of images
// For image management: only shows base images by default
// category filter can override to show other non-vm-disk categories
func (s *ImageService) List(page, pageSize int, keyword, format, status, category string) ([]*models.Image, int64, error) {
	var images []*models.Image
	var total int64

	query := s.db.Model(&models.Image{})

	if keyword != "" {
		query = query.Where("name LIKE ? OR path LIKE ?",
			"%"+keyword+"%", "%"+keyword+"%")
	}

	if format != "" {
		query = query.Where("format = ?", format)
	}

	if status != "" {
		query = query.Where("status = ?", status)
	}

	if category != "" {
		query = query.Where("category = ?", category)
	} else {
		// Only show base images by default for image management
		query = query.Where("category = ?", models.ImageCategoryBase)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Order("name ASC").Offset(offset).Limit(pageSize).Find(&images).Error; err != nil {
		return nil, 0, err
	}

	return images, total, nil
}

// Get returns an image by ID
func (s *ImageService) Get(id uint) (*models.Image, error) {
	var image models.Image
	if err := s.db.First(&image, id).Error; err != nil {
		return nil, err
	}
	return &image, nil
}

// SyncResult contains sync operation results
type SyncResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Removed int `json:"removed"`
	Errors  int `json:"errors"`
}

// SyncFromDisk scans the image directory and syncs to database
func (s *ImageService) SyncFromDisk() (*SyncResult, error) {
	result := &SyncResult{}

	// Check if directory exists
	if _, err := os.Stat(s.imageDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("image directory %s does not exist", s.imageDir)
	}

	// Get existing images from database
	existingImages := make(map[string]*models.Image)
	var dbImages []*models.Image
	if err := s.db.Find(&dbImages).Error; err != nil {
		return nil, err
	}
	for _, img := range dbImages {
		existingImages[img.Path] = img
	}

	foundPaths := make(map[string]bool)

	// Walk the directory tree recursively
	err := filepath.Walk(s.imageDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip files/dirs we can't access
		}
		if info.IsDir() {
			return nil // Continue walking into directories
		}

		ext := strings.ToLower(filepath.Ext(info.Name()))
		if !s.supportedExts[ext] {
			return nil
		}

		foundPaths[path] = true

		// Get image info using qemu-img
		imgInfo, err := s.getQemuImageInfo(path)
		if err != nil {
			result.Errors++
			return nil
		}

		// Determine category
		category := s.determineCategory(info.Name(), imgInfo.Format, imgInfo.BackingFile)

		// Check if already in database
		if existing, exists := existingImages[path]; exists {
			// Update existing
			updates := map[string]interface{}{
				"virtual_size": imgInfo.VirtualSize,
				"actual_size":  imgInfo.ActualSize,
				"format":       imgInfo.Format,
				"category":     category,
				"status":       models.ImageStatusActive,
			}
			if err := s.db.Model(existing).Updates(updates).Error; err == nil {
				result.Updated++
			} else {
				result.Errors++
			}
		} else {
			// Create new
			image := &models.Image{
				Name:        info.Name(),
				Path:        path,
				Format:      imgInfo.Format,
				VirtualSize: imgInfo.VirtualSize,
				ActualSize:  imgInfo.ActualSize,
				Status:      models.ImageStatusActive,
				Category:    category,
			}
			if err := s.db.Create(image).Error; err == nil {
				result.Added++
			} else {
				result.Errors++
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk image directory: %w", err)
	}

	// Mark images that no longer exist on disk (skip RBD-synced images, they live in Ceph)
	for path, img := range existingImages {
		if !foundPaths[path] && !img.RbdSynced {
			if err := s.db.Model(img).Update("status", models.ImageStatusError).Error; err != nil {
				result.Errors++
			} else {
				result.Removed++
			}
		}
	}

	// Update usage counts
	s.updateUsageCounts()

	return result, nil
}

// getQemuImageInfo runs qemu-img info command
func (s *ImageService) getQemuImageInfo(path string) (*qemuImageInfo, error) {
	cmd := exec.Command("qemu-img", "info", "--output=json", path)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("qemu-img info failed: %w", err)
	}

	var info qemuImageInfo
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("failed to parse qemu-img output: %w", err)
	}

	return &info, nil
}

// determineCategory determines image category based on name and properties
func (s *ImageService) determineCategory(filename, format, backingFile string) string {
	// ISO files
	if format == "iso" || strings.ToLower(filepath.Ext(filename)) == ".iso" {
		return models.ImageCategoryISO
	}

	// Has backing file = vm-disk (VM disk created from base image)
	if backingFile != "" {
		return models.ImageCategoryVMDisk
	}

	// Check filename patterns for base images
	lowerName := strings.ToLower(filename)
	basePatterns := []string{"base", "template", "ubuntu", "centos", "debian", "rocky", "fedora", "alpine", "windows"}
	for _, pattern := range basePatterns {
		if strings.Contains(lowerName, pattern) {
			return models.ImageCategoryBase
		}
	}

	return models.ImageCategoryUnknown
}

// updateUsageCounts updates usage count for all images
func (s *ImageService) updateUsageCounts() error {
	// Reset all counts
	if err := s.db.Model(&models.Image{}).Where("1 = 1").Update("usage_count", 0).Error; err != nil {
		return err
	}

	// Count VM disk usage
	var vmDisks []struct {
		DiskPath string
		Count    int
	}
	s.db.Model(&models.VM{}).
		Where("disk_path IS NOT NULL AND disk_path != '' AND status != ?", models.VMStatusPendingDelete).
		Select("disk_path, count(*) as count").
		Group("disk_path").
		Find(&vmDisks)

	for _, item := range vmDisks {
		// Try to match with and without leading slash
		path := item.DiskPath
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		s.db.Model(&models.Image{}).
			Where("path = ? OR path = ?", item.DiskPath, path).
			UpdateColumn("usage_count", gorm.Expr("usage_count + ?", item.Count))
	}

	// Count template disk usage
	var templateDisks []struct {
		DiskPath string
		Count    int
	}
	s.db.Model(&models.VMTemplate{}).
		Where("disk_path IS NOT NULL AND disk_path != ''").
		Select("disk_path, count(*) as count").
		Group("disk_path").
		Find(&templateDisks)

	for _, item := range templateDisks {
		// Try to match with and without leading slash
		path := item.DiskPath
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		s.db.Model(&models.Image{}).
			Where("path = ? OR path = ?", item.DiskPath, path).
			UpdateColumn("usage_count", gorm.Expr("usage_count + ?", item.Count))
	}

	return nil
}

// ImageUsage contains usage information for an image
type ImageUsage struct {
	VMs       []ImageUsageItem `json:"vms"`
	Templates []ImageUsageItem `json:"templates"`
}

// ImageUsageItem represents a single usage reference
type ImageUsageItem struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"` // For VMs: running/stopped, for Templates: category
}

// GetUsage returns what resources use this image
func (s *ImageService) GetUsage(id uint) (*ImageUsage, error) {
	image, err := s.Get(id)
	if err != nil {
		return nil, err
	}

	usage := &ImageUsage{
		VMs:       []ImageUsageItem{},
		Templates: []ImageUsageItem{},
	}

	// Prepare path variants for matching (with and without leading slash)
	pathWithSlash := image.Path
	pathWithoutSlash := strings.TrimPrefix(image.Path, "/")

	// Find VMs using this image
	var vms []*models.VM
	s.db.Where("(disk_path = ? OR disk_path = ?) AND status != ?",
		pathWithSlash, pathWithoutSlash, models.VMStatusPendingDelete).Find(&vms)
	for _, vm := range vms {
		usage.VMs = append(usage.VMs, ImageUsageItem{
			ID:   vm.ID,
			Name: vm.Name,
			Type: vm.Status,
		})
	}

	// Find templates using this image
	var templates []*models.VMTemplate
	s.db.Where("disk_path = ? OR disk_path = ?", pathWithSlash, pathWithoutSlash).Find(&templates)
	for _, tmpl := range templates {
		usage.Templates = append(usage.Templates, ImageUsageItem{
			ID:   tmpl.ID,
			Name: tmpl.DisplayName,
			Type: tmpl.Category,
		})
	}

	return usage, nil
}

// Delete removes an image from database and disk
func (s *ImageService) Delete(id uint) error {
	image, err := s.Get(id)
	if err != nil {
		return err
	}

	// Check if in use
	usage, err := s.GetUsage(id)
	if err != nil {
		return err
	}

	if len(usage.VMs) > 0 || len(usage.Templates) > 0 {
		return errors.New("镜像正在被使用，无法删除")
	}

	// Check if image is a backing file for other images
	var backingCount int64
	s.db.Model(&models.Image{}).
		Where("id != ? AND path LIKE ?", id, image.Path+"%").
		Count(&backingCount)
	if backingCount > 0 {
		return errors.New("该镜像被其他镜像作为基础镜像使用，无法删除")
	}

	// Delete RBD image if synced
	if image.RbdSynced {
		s.DeleteRBD(id)
	}

	// Delete from database first
	if err := s.db.Delete(&models.Image{}, id).Error; err != nil {
		return err
	}

	// Delete file from disk
	if _, err := os.Stat(image.Path); err == nil {
		if err := os.Remove(image.Path); err != nil {
			// Log but don't fail - database record is already deleted
			fmt.Printf("Warning: failed to delete image file %s: %v\n", image.Path, err)
		}
	}

	return nil
}

// Register registers an existing image file from disk
// Registered images are always base images (for creating VMs)
func (s *ImageService) Register(path, name, category, description string) (*models.Image, error) {
	// Check if path exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("镜像文件不存在: %s", path)
	}

	// Check if already registered
	var count int64
	s.db.Model(&models.Image{}).Where("path = ?", path).Count(&count)
	if count > 0 {
		return nil, errors.New("该镜像已注册")
	}

	// Get image info
	info, err := s.getQemuImageInfo(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取镜像信息: %w", err)
	}

	// Determine name
	if name == "" {
		name = filepath.Base(path)
	}

	// Determine category - default to base for image management
	if category == "" {
		// Auto-detect but force to base for registered images
		detected := s.determineCategory(name, info.Format, info.BackingFile)
		// ISO files keep their category, others become base
		if detected == models.ImageCategoryISO {
			category = models.ImageCategoryISO
		} else {
			category = models.ImageCategoryBase
		}
	}

	// Validate category - only allow base and iso for registered images
	validCategories := map[string]bool{
		models.ImageCategoryBase: true,
		models.ImageCategoryISO:  true,
	}
	if !validCategories[category] {
		category = models.ImageCategoryBase
	}

	image := &models.Image{
		Name:        name,
		Path:        path,
		Format:      info.Format,
		VirtualSize: info.VirtualSize,
		ActualSize:  info.ActualSize,
		Status:      models.ImageStatusActive,
		Category:    category,
		Description: description,
	}

	if err := s.db.Create(image).Error; err != nil {
		return nil, err
	}

	// Async sync to Ceph RBD for base images
	if image.Category == models.ImageCategoryBase {
		s.AsyncSyncToRBD(image.ID)
	}

	return image, nil
}

// UploadResult contains upload operation result
type UploadResult struct {
	Image      *models.Image
	Size       int64
	AlreadyExists bool
}

// Upload uploads an image file to the image directory
// Uploaded images are always base images (for creating VMs)
func (s *ImageService) Upload(fileContent []byte, filename, category, description string) (*UploadResult, error) {
	// Determine target path
	targetPath := filepath.Join(s.imageDir, filename)

	// Check if file already exists
	if _, err := os.Stat(targetPath); err == nil {
		// Check if already registered
		var existing models.Image
		if err := s.db.Where("path = ?", targetPath).First(&existing).Error; err == nil {
			return &UploadResult{Image: &existing, AlreadyExists: true}, nil
		}
	}

	// Write file to disk
	if err := os.WriteFile(targetPath, fileContent, 0644); err != nil {
		return nil, fmt.Errorf("写入文件失败: %w", err)
	}

	// Get image info
	info, err := s.getQemuImageInfo(targetPath)
	if err != nil {
		// If qemu-img fails, try to remove the file
		os.Remove(targetPath)
		return nil, fmt.Errorf("无法读取镜像信息: %w", err)
	}

	// Determine category - default to base for uploaded images
	if category == "" {
		// Auto-detect but force to base for uploaded images
		detected := s.determineCategory(filename, info.Format, info.BackingFile)
		// ISO files keep their category, others become base
		if detected == models.ImageCategoryISO {
			category = models.ImageCategoryISO
		} else {
			category = models.ImageCategoryBase
		}
	}

	// Validate category - only allow base and iso for uploaded images
	validCategories := map[string]bool{
		models.ImageCategoryBase: true,
		models.ImageCategoryISO:  true,
	}
	if !validCategories[category] {
		category = models.ImageCategoryBase
	}

	// Create image record
	image := &models.Image{
		Name:        filename,
		Path:        targetPath,
		Format:      info.Format,
		VirtualSize: info.VirtualSize,
		ActualSize:  info.ActualSize,
		Status:      models.ImageStatusActive,
		Category:    category,
		Description: description,
	}

	if err := s.db.Create(image).Error; err != nil {
		os.Remove(targetPath)
		return nil, err
	}

	// Async sync to Ceph RBD for base images
	if image.Category == models.ImageCategoryBase {
		s.AsyncSyncToRBD(image.ID)
	}

	return &UploadResult{Image: image, Size: int64(len(fileContent))}, nil
}

// CreateDisk creates a new disk image using qemu-img
// If backingFile is not empty, creates an incremental disk with the backing file
// If backingFile is empty, creates an empty disk with the specified size
func (s *ImageService) CreateDisk(destPath string, backingFile string, sizeGB int) error {
	// Ensure destination directory exists
	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}

	// Build qemu-img command arguments
	args := []string{"create", "-f", "qcow2"}

	if backingFile != "" {
		// Create incremental disk with backing file
		// Verify backing file exists
		if _, err := os.Stat(backingFile); os.IsNotExist(err) {
			return fmt.Errorf("backing file does not exist: %s", backingFile)
		}
		args = append(args, "-b", backingFile, "-F", "qcow2")
		if sizeGB > 0 {
			args = append(args, destPath, fmt.Sprintf("%dG", sizeGB))
		} else {
			args = append(args, destPath)
		}
	} else {
		// Create empty disk with specified size
		if sizeGB <= 0 {
			return errors.New("disk size must be greater than 0")
		}
		args = append(args, destPath, fmt.Sprintf("%dG", sizeGB))
	}

	// Execute qemu-img command
	cmd := exec.Command("qemu-img", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("qemu-img create failed: %w, output: %s", err, string(output))
	}

	return nil
}

// GetByID returns an image by ID (alias for Get method)
func (s *ImageService) GetByID(id uint) (*models.Image, error) {
	return s.Get(id)
}

// GetBaseImages returns all available base images (category = 'base-image')
func (s *ImageService) GetBaseImages() ([]*models.Image, error) {
	var images []*models.Image
	err := s.db.Where("category = ? AND status = ?", models.ImageCategoryBase, models.ImageStatusActive).
		Order("name ASC").
		Find(&images).Error
	if err != nil {
		return nil, err
	}
	return images, nil
}

// GetISOImages returns all available ISO images (category = 'iso')
func (s *ImageService) GetISOImages() ([]*models.Image, error) {
	var images []*models.Image
	err := s.db.Where("category = ? AND status = ?", models.ImageCategoryISO, models.ImageStatusActive).
		Order("name ASC").
		Find(&images).Error
	if err != nil {
		return nil, err
	}
	return images, nil
}

// SyncToRBD syncs a base image to Ceph RBD as a protected snapshot
// Creates: {pool}/{base_image_dir}/{sanitizedName} with snapshot @v1 (protected)
func (s *ImageService) SyncToRBD(imageID uint) error {
	image, err := s.Get(imageID)
	if err != nil {
		return fmt.Errorf("镜像不存在: %w", err)
	}

	// Only sync base images
	if image.Category != models.ImageCategoryBase {
		return fmt.Errorf("只支持同步基础镜像，当前类型: %s", image.Category)
	}

	// Check local file exists
	if _, err := os.Stat(image.Path); os.IsNotExist(err) {
		return fmt.Errorf("本地镜像文件不存在: %s", image.Path)
	}

	cephCfg := config.C.Ceph
	if cephCfg.PoolName == "" || cephCfg.BaseImageDir == "" {
		return fmt.Errorf("Ceph 配置不完整（需要 pool_name 和 base_image_dir）")
	}

	// Sanitize image name for RBD: remove extension, replace dots/spaces with hyphens
	baseName := strings.TrimSuffix(image.Name, filepath.Ext(image.Name))
	baseName = strings.ReplaceAll(baseName, ".", "-")
	baseName = strings.ReplaceAll(baseName, " ", "-")
	baseName = strings.ToLower(baseName)

	rbdImage := fmt.Sprintf("%s/%s/%s", cephCfg.PoolName, cephCfg.BaseImageDir, baseName)
	snapName := "v1"
	rbdSnapPath := fmt.Sprintf("%s@%s", rbdImage, snapName)

	// Mark as syncing
	s.db.Model(image).Updates(map[string]interface{}{
		"rbd_synced": false,
		"status":     models.ImageStatusSyncing,
	})

	log.Printf("[RBD Sync] Starting sync image %d (%s) to %s", imageID, image.Name, rbdSnapPath)

	// Step 1: Remove existing image if exists (ignore errors)
	exec.Command("rbd", "snap", "unprotect", rbdSnapPath).Run()
	exec.Command("rbd", "snap", "rm", rbdSnapPath).Run()
	exec.Command("rbd", "rm", rbdImage).Run()

	// Step 2: Convert qcow2 to raw and import into RBD
	convertCmd := exec.Command("bash", "-c",
		fmt.Sprintf(`qemu-img convert -f %s -O raw "%s" - | rbd import - %s --image-feature layering`,
			image.Format, image.Path, rbdImage))
	if output, err := convertCmd.CombinedOutput(); err != nil {
		s.db.Model(image).Update("status", models.ImageStatusActive)
		return fmt.Errorf("转换导入 RBD 失败: %w, output: %s", err, string(output))
	}

	// Step 3: Create snapshot
	if output, err := exec.Command("rbd", "snap", "create", rbdSnapPath).CombinedOutput(); err != nil {
		exec.Command("rbd", "rm", rbdImage).Run()
		s.db.Model(image).Update("status", models.ImageStatusActive)
		return fmt.Errorf("创建 RBD 快照失败: %w, output: %s", err, string(output))
	}

	// Step 4: Protect snapshot (required for cloning)
	if output, err := exec.Command("rbd", "snap", "protect", rbdSnapPath).CombinedOutput(); err != nil {
		exec.Command("rbd", "snap", "rm", rbdSnapPath).Run()
		exec.Command("rbd", "rm", rbdImage).Run()
		s.db.Model(image).Update("status", models.ImageStatusActive)
		return fmt.Errorf("保护 RBD 快照失败: %w, output: %s", err, string(output))
	}

	// Step 5: Update database
	if err := s.db.Model(image).Updates(map[string]interface{}{
		"rbd_path":   rbdSnapPath,
		"rbd_synced": true,
		"status":     models.ImageStatusActive,
	}).Error; err != nil {
		return err
	}

	log.Printf("[RBD Sync] Image %d synced to RBD: %s", imageID, rbdSnapPath)
	return nil
}

// DeleteRBD removes the RBD image and snapshot for a given image
func (s *ImageService) DeleteRBD(imageID uint) error {
	image, err := s.Get(imageID)
	if err != nil {
		return err
	}

	if image.RbdPath == "" {
		return nil // nothing to delete
	}

	_ = config.C.Ceph
	rbdImage := strings.Split(image.RbdPath, "@")[0]

	log.Printf("[RBD Sync] Deleting RBD image for %d: %s", imageID, image.RbdPath)

	// Unprotect → remove snapshot → remove image
	exec.Command("rbd", "snap", "unprotect", image.RbdPath).Run()
	exec.Command("rbd", "snap", "rm", image.RbdPath).Run()
	exec.Command("rbd", "rm", rbdImage).Run()

	// Update database
	s.db.Model(image).Updates(map[string]interface{}{
		"rbd_path":   "",
		"rbd_synced": false,
	})

	return nil
}

// SyncAllToRBD syncs all base images that haven't been synced to RBD yet
func (s *ImageService) SyncAllToRBD() (synced int, failed int, errors []string) {
	var images []*models.Image
	s.db.Where("category = ? AND status = ? AND (rbd_synced = false OR rbd_synced IS NULL)",
		models.ImageCategoryBase, models.ImageStatusActive).Find(&images)

	for _, img := range images {
		if err := s.SyncToRBD(img.ID); err != nil {
			failed++
			errors = append(errors, fmt.Sprintf("镜像 %s: %v", img.Name, err))
		} else {
			synced++
		}
	}
	return
}

// AsyncSyncToRBD syncs image to RBD in a goroutine
func (s *ImageService) AsyncSyncToRBD(imageID uint) {
	go func() {
		time.Sleep(2 * time.Second) // brief delay to let DB transaction commit
		if err := s.SyncToRBD(imageID); err != nil {
			log.Printf("[RBD Sync] Async sync failed for image %d: %v", imageID, err)
		}
	}()
}
