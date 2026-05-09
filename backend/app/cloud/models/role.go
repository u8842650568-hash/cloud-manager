package models

// Role represents a user role
type Role struct {
	BaseModel
	Name        string `gorm:"size:64;not null;uniqueIndex" json:"name"`
	DisplayName string `gorm:"size:128;not null" json:"display_name"`
	Description string `gorm:"size:512" json:"description"`
	Status      string `gorm:"size:20;not null;default:active" json:"status"`

	// Relations
	Permissions []Permission `gorm:"many2many:role_permissions;" json:"permissions,omitempty"`
	Users       []User       `gorm:"many2many:user_roles;" json:"users,omitempty"`
}

const (
	RoleStatusActive   = "active"
	RoleStatusDisabled = "disabled"
)

// TableName specifies the table name for Role
func (Role) TableName() string {
	return "cloud_roles"
}
