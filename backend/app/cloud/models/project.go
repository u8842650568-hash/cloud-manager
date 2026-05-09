package models

import (
	"encoding/json"
)

// Project represents a project space
type Project struct {
	BaseModel
	Name        string          `gorm:"size:64;not null;uniqueIndex" json:"name"`
	DisplayName string          `gorm:"size:128;not null" json:"display_name"`
	Description string          `gorm:"size:512" json:"description"`
	OwnerID     uint            `gorm:"not null;index" json:"owner_id"`
	Owner       *User           `gorm:"foreignKey:OwnerID" json:"owner,omitempty"`
	Status      string          `gorm:"size:20;not null;default:active" json:"status"` // active, disabled, archived
	Metadata    json.RawMessage `gorm:"type:json" json:"metadata,omitempty"`

	// Relations
	VMs     []VM      `gorm:"foreignKey:ProjectID" json:"vms,omitempty"`
	Jobs    []Job     `gorm:"foreignKey:ProjectID" json:"jobs,omitempty"`
	Ports   []PortForward `gorm:"foreignKey:ProjectID" json:"ports,omitempty"`

	// Stats (computed, not persisted)
	VMCount     int `json:"vm_count,omitempty" gorm:"-"`
	JobCount    int `json:"job_count,omitempty" gorm:"-"`
	RunningJobs int `json:"running_jobs,omitempty" gorm:"-"`
}

const (
	ProjectStatusActive   = "active"
	ProjectStatusDisabled = "disabled"
	ProjectStatusArchived = "archived"
)

// TableName specifies the table name for Project
func (Project) TableName() string {
	return "cloud_projects"
}

// CanDelete checks if project can be deleted (no associated resources)
func (p *Project) CanDelete() bool {
	return p.VMCount == 0 && p.JobCount == 0 && len(p.Ports) == 0
}
