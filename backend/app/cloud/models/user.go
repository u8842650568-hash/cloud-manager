package models

import (
	"encoding/json"
	"strings"
)

// User represents a system user
type User struct {
	BaseModel
	Username string          `gorm:"size:64;not null;uniqueIndex" json:"username"`
	Email    string          `gorm:"size:128;not null;uniqueIndex" json:"email"`
	Password string          `gorm:"size:255;not null" json:"-"`
	Nickname string          `gorm:"size:64" json:"nickname"`
	Avatar   string          `gorm:"size:255" json:"avatar"`
	Status   string          `gorm:"size:20;not null;default:active" json:"status"`
	Metadata json.RawMessage `gorm:"type:json" json:"metadata,omitempty"`

	// Relations
	Roles       []Role       `gorm:"many2many:user_roles;" json:"roles,omitempty"`
	Projects    []Project    `gorm:"foreignKey:OwnerID" json:"projects,omitempty"`
	CreatedVMs  []VM         `gorm:"foreignKey:CreatorID" json:"-"`
	CreatedJobs []Job        `gorm:"foreignKey:CreatorID" json:"-"`
	AuditLogs   []AuditLog   `gorm:"foreignKey:UserID" json:"-"`
}

const (
	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
	UserStatusLocked   = "locked"
)

// TableName specifies the table name for User
func (User) TableName() string {
	return "cloud_users"
}

// HasPermission checks if user has a specific permission
func (u *User) HasPermission(perm string) bool {
	for _, role := range u.Roles {
		for _, p := range role.Permissions {
			if matchPermission(p.Code, perm) {
				return true
			}
		}
	}
	return false
}

// matchPermission checks if permission pattern matches
// Supports wildcard: vm:*:* matches vm:create:write
func matchPermission(pattern, target string) bool {
	patternParts := strings.Split(pattern, ":")
	targetParts := strings.Split(target, ":")

	if len(patternParts) != 3 || len(targetParts) != 3 {
		return false
	}

	for i := 0; i < 3; i++ {
		if patternParts[i] != "*" && patternParts[i] != targetParts[i] {
			return false
		}
	}
	return true
}
