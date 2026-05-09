package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
)

// StringSlice is a custom type for handling JSON string slices in database
type StringSlice []string

// Scan implements sql.Scanner interface
func (s *StringSlice) Scan(value interface{}) error {
	if value == nil {
		*s = []string{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("failed to unmarshal StringSlice value")
	}
	return json.Unmarshal(bytes, s)
}

// Value implements driver.Valuer interface
func (s StringSlice) Value() (driver.Value, error) {
	if len(s) == 0 {
		return nil, nil
	}
	return json.Marshal(s)
}

// IntSlice is a custom type for handling JSON int slices in database
type IntSlice []int

// Scan implements sql.Scanner interface
func (s *IntSlice) Scan(value interface{}) error {
	if value == nil {
		*s = []int{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("failed to unmarshal IntSlice value")
	}
	return json.Unmarshal(bytes, s)
}

// Value implements driver.Valuer interface
func (s IntSlice) Value() (driver.Value, error) {
	if len(s) == 0 {
		return nil, nil
	}
	return json.Marshal(s)
}

// Job represents a Nomad job
type Job struct {
	BaseModel
	Name        string          `gorm:"size:128;not null;index" json:"name"`
	JobID       string          `gorm:"type:varchar(128);column:nomad_job_id;not null;uniqueIndex" json:"job_id"` // Nomad job ID
	ProjectID   uint            `gorm:"not null;index" json:"project_id"`
	Project     *Project        `gorm:"foreignKey:ProjectID" json:"project,omitempty"`
	CreatorID   uint            `gorm:"not null;index" json:"creator_id"`
	Creator     *User           `gorm:"foreignKey:CreatorID" json:"creator,omitempty"`

	// Job Configuration
	Type        string          `gorm:"size:20;not null" json:"type"` // service, batch, system
	Priority    int             `gorm:"default:50" json:"priority"`
	Datacenters StringSlice     `gorm:"type:json" json:"datacenters"`
	TaskGroups  json.RawMessage `gorm:"type:json" json:"task_groups"` // Task groups config
	JobConfig   json.RawMessage `gorm:"type:json" json:"job_config"`  // Full Nomad job HCL/JSON

	// Status
	Status      string          `gorm:"size:20;not null;index" json:"status"`
	NomadStatus string          `gorm:"size:20;index" json:"nomad_status"` // Status from Nomad

	// Deployment
	DeployedNodes StringSlice   `gorm:"type:json" json:"deployed_nodes,omitempty"`

	// Metadata
	Description string          `gorm:"size:512" json:"description"`
	Tags        StringSlice     `gorm:"type:json" json:"tags,omitempty"`

	// Relations
	Allocations []JobAllocation `gorm:"foreignKey:DatabaseJobID" json:"allocations,omitempty"`
}

const (
	JobTypeService = "service"
	JobTypeBatch   = "batch"
	JobTypeSystem  = "system"
)

const (
	JobStatusPending   = "pending"
	JobStatusRunning   = "running"
	JobStatusComplete  = "complete"
	JobStatusFailed    = "failed"
	JobStatusStopped   = "stopped"
	JobStatusLost      = "lost"
)

// TableName specifies the table name for Job
func (Job) TableName() string {
	return "cloud_jobs"
}

// JobAllocation represents a Nomad allocation
type JobAllocation struct {
	BaseModel
	DatabaseJobID uint    `gorm:"column:job_id;not null;index" json:"job_id"` // Foreign key to Job.ID
	Job           *Job    `gorm:"foreignKey:DatabaseJobID" json:"job,omitempty"`
	AllocID       string  `gorm:"size:128;not null;uniqueIndex" json:"alloc_id"` // Nomad alloc ID
	TaskName      string  `gorm:"size:128" json:"task_name"`
	NodeID        string  `gorm:"size:128" json:"node_id"`
	NodeName      string  `gorm:"size:128" json:"node_name"`
	Status        string     `gorm:"size:50" json:"status"`
	Healthy       bool       `gorm:"default:false" json:"healthy"`
	IPAddresses   StringSlice `gorm:"type:json" json:"ip_addresses,omitempty"`
	Ports         IntSlice    `gorm:"type:json" json:"ports,omitempty"`
}

// TableName specifies the table name for JobAllocation
func (JobAllocation) TableName() string {
	return "cloud_job_allocations"
}
