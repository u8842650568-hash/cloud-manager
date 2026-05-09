package models

// Image represents a VM disk image (qcow2, raw, iso)
type Image struct {
	BaseModel
	Name        string `gorm:"size:255;not null;index" json:"name"`
	Path        string `gorm:"size:512;not null;uniqueIndex" json:"path"`
	RbdPath     string `gorm:"size:512" json:"rbd_path"`                   // Ceph RBD snapshot path, e.g. "rbdpool/base-images/ubuntu-24-04@v1"
	RbdSynced   bool   `gorm:"default:false" json:"rbd_synced"`             // whether synced to Ceph RBD
	Format      string `gorm:"size:20;not null" json:"format"`              // qcow2, raw, iso
	VirtualSize int64  `gorm:"not null" json:"virtual_size"`                // bytes
	ActualSize  int64  `gorm:"not null" json:"actual_size"`                 // bytes
	Checksum    string `gorm:"size:128" json:"checksum"`
	Status      string `gorm:"size:20;not null" json:"status"` // active, syncing, error
	UsageCount  int    `gorm:"default:0" json:"usage_count"`
	Category    string `gorm:"size:64" json:"category"` // base, vm-disk, iso, unknown
	Description string `gorm:"size:512" json:"description"`
}

const (
	ImageStatusActive   = "active"
	ImageStatusSyncing  = "syncing"
	ImageStatusError    = "error"
)

const (
	ImageCategoryBase    = "base"
	ImageCategoryVMDisk  = "vm-disk"
	ImageCategoryISO     = "iso"
	ImageCategoryUnknown = "unknown"
)

// TableName specifies the table name for Image
func (Image) TableName() string {
	return "cloud_images"
}
