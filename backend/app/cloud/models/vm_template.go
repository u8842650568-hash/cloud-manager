package models

import (
	"encoding/json"
)

// VMTemplate represents a VM template
type VMTemplate struct {
	BaseModel
	Name        string          `gorm:"size:128;not null;uniqueIndex" json:"name"`
	DisplayName string          `gorm:"size:128;not null" json:"display_name"`
	Description string          `gorm:"size:512" json:"description"`
	Category    string          `gorm:"size:64" json:"category"` // e.g., "Linux", "Windows", "Database"

	// Template Configuration
	CPU         int             `gorm:"not null;default:2" json:"cpu"`
	Memory      int             `gorm:"not null;default:4096" json:"memory"` // MB
	DiskSize    int             `gorm:"not null" json:"disk_size"`           // GB
	DiskPath    string          `gorm:"size:255;not null" json:"disk_path"`
	ImageFormat string          `gorm:"size:20;not null" json:"image_format"` // qcow2, raw, iso
	UEFIEnabled bool            `gorm:"not null;default:true" json:"uefi_enabled"`

	// Network
	NetworkMode string          `gorm:"size:20;not null;default:bridge" json:"network_mode"`
	Bridge      string          `gorm:"size:64;default:virbr0" json:"bridge"`

	// Metadata
	Metadata    json.RawMessage `gorm:"type:json" json:"metadata,omitempty"`

	// Status
	Status      string          `gorm:"size:20;not null;default:active" json:"status"`
	OSInfo      json.RawMessage `gorm:"type:json" json:"os_info,omitempty"` // OS name, version, etc.

	// Stats
	VMCount     int             `gorm:"default:0" json:"vm_count"`
}

const (
	TemplateStatusActive   = "active"
	TemplateStatusDisabled = "disabled"
)

const (
	ImageFormatQCOW2 = "qcow2"
	ImageFormatRAW   = "raw"
	ImageFormatISO   = "iso"
)

// TableName specifies the table name for VMTemplate
func (VMTemplate) TableName() string {
	return "cloud_vm_templates"
}
