package models

import (
	"encoding/json"
	"time"
)

// VM represents a virtual machine
type VM struct {
	BaseModel
	Name         string          `gorm:"size:128;not null;index" json:"name"`
	UUID         string          `gorm:"size:64;uniqueIndex" json:"uuid"`
	ProjectID    uint            `gorm:"not null;index" json:"project_id"`
	Project      *Project        `gorm:"foreignKey:ProjectID" json:"project,omitempty"`
	CreatorID    uint            `gorm:"not null;index" json:"creator_id"`
	Creator      *User           `gorm:"foreignKey:CreatorID" json:"creator,omitempty"`
	TemplateID   *uint           `gorm:"index" json:"template_id"`  // 改为指针类型，允许 NULL
	Template     *VMTemplate     `gorm:"foreignKey:TemplateID" json:"template,omitempty"`
	ImageID      *uint           `gorm:"index" json:"image_id"`
	Image        *Image          `gorm:"foreignKey:ImageID" json:"image,omitempty"`
	FlavorID     *uint           `gorm:"index" json:"flavor_id"`
	Flavor       *Flavor         `gorm:"foreignKey:FlavorID" json:"flavor,omitempty"`

	// VM Configuration
	CPU          int             `gorm:"not null;default:2" json:"cpu"`
	Memory       int             `gorm:"not null;default:4096" json:"memory"` // MB
	DiskSize     int             `gorm:"not null" json:"disk_size"`           // GB
	DiskPath     string          `gorm:"size:255" json:"disk_path"`
	StorageType  string          `gorm:"size:20;not null;default:local" json:"storage_type"` // local or ceph-rbd
	NetworkMode     string          `gorm:"size:20;not null;default:nat" json:"network_mode"` // bridge, nat
	IPAddress       string          `gorm:"size:64;index" json:"ip_address"`
	MACAddress      string          `gorm:"size:64" json:"mac_address"`
	Bridge          string          `gorm:"size:64;default:virbr0" json:"bridge"`

	// Status
	Status       string          `gorm:"size:20;not null;index" json:"status"`
	NodeName     string          `gorm:"size:64;index" json:"node_name"`
	LibvirtName  string          `gorm:"size:128" json:"libvirt_name"`
	Hostname     string          `gorm:"size:128" json:"hostname"`

	// Nomad scheduling
	NomadJobID   string          `gorm:"size:128;index" json:"nomad_job_id"`

	// Deletion
	DeletedAtZero *time.Time     `gorm:"index" json:"deleted_at_zero,omitempty"` // For tracking cooling period
	DeleteReason  string          `gorm:"size:255" json:"delete_reason,omitempty"`

	// Metadata
	Metadata     json.RawMessage `gorm:"type:json" json:"metadata,omitempty"`
	SSHPort      int             `gorm:"index" json:"ssh_port,omitempty"`
	Description  string          `gorm:"size:512" json:"description"`

	// Relations
	Snapshots    []VMSnapshot    `gorm:"foreignKey:VMID" json:"snapshots,omitempty"`
	PortForwards []PortForward   `gorm:"foreignKey:VMID" json:"port_forwards,omitempty"`
	Disks        []VMDisk        `gorm:"foreignKey:VMID" json:"disks,omitempty"`
}

const (
	VMStatusCreated       = "created"
	VMStatusRunning       = "running"
	VMStatusStopped       = "stopped"
	VMStatusSuspended     = "suspended"
	VMStatusPendingDelete = "pending_delete"
	VMStatusError         = "error"
	VMStatusScheduling    = "scheduling"
)

const (
	NetworkModeBridge    = "bridge"
	NetworkModeNAT       = "nat"
	NetworkModeIsolated  = "isolated"
)

const (
	StorageTypeLocal   = "local"
	StorageTypeCephRBD = "ceph-rbd"
)

// TableName specifies the table name for VM
func (VM) TableName() string {
	return "cloud_vms"
}

// IsPendingDelete checks if VM is in pending delete status
func (v *VM) IsPendingDelete() bool {
	return v.Status == VMStatusPendingDelete
}

// CanRestore checks if VM can be restored (within cooling period)
func (v *VM) CanRestore(coolingHours int) bool {
	if !v.IsPendingDelete() || v.DeletedAtZero == nil {
		return false
	}
	return time.Since(*v.DeletedAtZero).Hours() < float64(coolingHours)
}

// VMSnapshot represents a VM snapshot
type VMSnapshot struct {
	BaseModel
	VMID       uint    `gorm:"not null;index" json:"vm_id"`
	VM         *VM     `gorm:"foreignKey:VMID" json:"vm,omitempty"`
	Name       string  `gorm:"size:128;not null" json:"name"`
	Description string `gorm:"size:512" json:"description"`
	SnapshotName string `gorm:"size:128;not null" json:"snapshot_name"` // libvirt snapshot name
	Size       int64   `json:"size"` // bytes
	CreatorID  uint    `gorm:"not null" json:"creator_id"`
	Creator    *User   `gorm:"foreignKey:CreatorID" json:"creator,omitempty"`
}

// TableName specifies the table name for VMSnapshot
func (VMSnapshot) TableName() string {
	return "cloud_vm_snapshots"
}

// VMDisk represents a VM disk (system disk + data disks)
type VMDisk struct {
	BaseModel
	VMID        uint   `gorm:"not null;index" json:"vm_id"`
	VM          *VM    `gorm:"foreignKey:VMID" json:"vm,omitempty"`
	DiskType    string `gorm:"size:20;not null;default:system" json:"disk_type"` // system, data
	StorageType string `gorm:"size:20;not null;default:local" json:"storage_type"` // local, ceph-rbd
	SizeGB      int    `gorm:"not null" json:"size_gb"`
	DiskPath    string `gorm:"size:255" json:"disk_path"`
	Device      string `gorm:"size:20" json:"device"`    // vda, vdb, vdc, ...
	Format      string `gorm:"size:20;default:qcow2" json:"format"`
	AutoMount   bool   `gorm:"default:false" json:"auto_mount"` // 自动格式化挂载
	MountPath   string `gorm:"size:255" json:"mount_path"`      // 挂载路径
}

// TableName specifies the table name for VMDisk
func (VMDisk) TableName() string {
	return "cloud_vm_disks"
}
