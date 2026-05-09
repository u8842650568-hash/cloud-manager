package models

// NomadJobDescription Nomad集群作业描述（用户自定义）
type NomadJobDescription struct {
	ID          uint   `gorm:"primarykey" json:"id"`
	JobID       string `gorm:"size:255;uniqueIndex;not null" json:"job_id"`
	Description string `gorm:"size:512" json:"description"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}
