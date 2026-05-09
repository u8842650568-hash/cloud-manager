package models

// PortForward represents a port forwarding rule
type PortForward struct {
	BaseModel
	Name        string  `gorm:"size:128;not null" json:"name"`
	ProjectID   uint    `gorm:"not null;index" json:"project_id"`
	Project     *Project `gorm:"foreignKey:ProjectID" json:"project,omitempty"`
	VMID        *uint    `gorm:"index" json:"vm_id,omitempty"`
	VM          *VM      `gorm:"foreignKey:VMID" json:"vm,omitempty"`
	JobID       *uint    `gorm:"index" json:"job_id,omitempty"`
	Job         *Job     `gorm:"foreignKey:JobID;references:ID" json:"job,omitempty"`

	// Port configuration
	ExternalPort int     `gorm:"not null;index" json:"external_port"` // 1000-65535
	InternalPort int     `gorm:"not null" json:"internal_port"`
	Protocol     string  `gorm:"size:10;not null;default:tcp" json:"protocol"` // tcp, udp
	TargetIP     string  `gorm:"size:64;not null" json:"target_ip"`

	// Status
	Status       string  `gorm:"size:20;not null;default:active" json:"status"`
	Synced       bool    `gorm:"default:false" json:"synced"` // Synced to iptables/nftables
	NodeName     string  `gorm:"size:64;index" json:"node_name"` // Node where the iptables rule is applied

	// Metadata
	Description  string  `gorm:"size:512" json:"description"`
	CreatorID    uint    `gorm:"not null" json:"creator_id"`
	Creator      *User   `gorm:"foreignKey:CreatorID" json:"creator,omitempty"`
}

const (
	PortProtocolTCP  = "tcp"
	PortProtocolUDP  = "udp"

	PortStatusActive   = "active"
	PortStatusDisabled = "disabled"
)

// TableName specifies the table name for PortForward
func (PortForward) TableName() string {
	return "cloud_port_forwards"
}
