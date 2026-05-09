package models

// Network represents a libvirt virtual bridge network
type Network struct {
	BaseModel
	Name        string `gorm:"size:64;not null;uniqueIndex:idx_name_node" json:"name"`
	BridgeName  string `gorm:"size:64" json:"bridge_name"`
	Description string `gorm:"size:512" json:"description"`
	Subnet      string `gorm:"size:64" json:"subnet"`
	Gateway     string `gorm:"size:64" json:"gateway"`
	DHCPStart   string `gorm:"size:64" json:"dhcp_start"`
	DHCEnd      string `gorm:"size:64" json:"dhcp_end"`
	Status      string `gorm:"size:20;not null;index" json:"status"`
	NodeName    string `gorm:"size:64;uniqueIndex:idx_name_node" json:"node_name"`
	AutoStart   bool   `gorm:"default:true" json:"auto_start"`
	ProjectID   uint   `gorm:"not null;index" json:"project_id"`
	CreatorID   uint   `gorm:"not null;index" json:"creator_id"`

	// Relations
	Project *Project `gorm:"foreignKey:ProjectID" json:"-"`
	Creator *User    `gorm:"foreignKey:CreatorID" json:"-"`
}

// Network status constants
const (
	NetworkStatusActive   = "active"
	NetworkStatusInactive = "inactive"
	NetworkStatusError    = "error"
)

// TableName specifies the table name
func (Network) TableName() string {
	return "cloud_networks"
}
