package models

// Flavor represents a predefined VM specification (instance type)
type Flavor struct {
	BaseModel
	Name        string `gorm:"size:64;not null;uniqueIndex" json:"name"`  // e.g. "standard-2c4g"
	DisplayName string `gorm:"size:128;not null" json:"display_name"`     // e.g. "标准型 2C4G"
	CPU         int    `gorm:"not null" json:"cpu"`                        // cores
	Memory      int    `gorm:"not null" json:"memory"`                     // MB
	Description string `gorm:"size:256" json:"description"`
	SortOrder   int    `gorm:"default:0" json:"sort_order"`                // display order
	Enabled     bool   `gorm:"default:true" json:"enabled"`                // available for selection
}

// TableName specifies the table name
func (Flavor) TableName() string {
	return "cloud_flavors"
}
