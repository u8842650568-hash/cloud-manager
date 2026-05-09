package models

import (
	"encoding/json"
)

// AuditLog represents an audit log entry
type AuditLog struct {
	BaseModel
	UserID  uint   `gorm:"not null;index" json:"user_id"`
	User    *User  `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Module  string `gorm:"size:50;not null;index" json:"module"`
	Action  string `gorm:"size:50;not null;index" json:"action"`
	Resource string `gorm:"size:100;index" json:"resource"`
	Details json.RawMessage `gorm:"type:json" json:"details,omitempty"`
	IP      string `gorm:"size:64" json:"ip"`
	UserAgent string `gorm:"size:512" json:"user_agent"`
	Status  string `gorm:"size:20;not null" json:"status"` // success, failure
	Error   string `gorm:"size:512" json:"error,omitempty"`
}

const (
	AuditStatusSuccess = "success"
	AuditStatusFailure = "failure"
)

// TableName specifies the table name for AuditLog
func (AuditLog) TableName() string {
	return "cloud_audit_logs"
}

// Audit modules
const (
	ModuleAuth    = "auth"
	ModuleUser    = "user"
	ModuleRole    = "role"
	ModuleProject = "project"
	ModuleVM      = "vm"
	ModuleJob     = "job"
	ModuleTemplate = "template"
	ModuleCluster = "cluster"
	ModulePort    = "port"
	ModuleAlert   = "alert"
	ModuleNotification = "notification"
)
