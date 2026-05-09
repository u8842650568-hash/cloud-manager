package dto

import "encoding/json"

// JobListRequest 作业列表请求
type JobListRequest struct {
	Page      int    `form:"page,default=1"`
	PageSize  int    `form:"pageSize,default=10"`
	ProjectID uint   `form:"project_id"`
	Keyword   string `form:"keyword"`
	Status    string `form:"status"`
}

// JobCreateRequest 创建作业请求
type JobCreateRequest struct {
	Name        string          `json:"name" binding:"required,min=2,max=64"`
	ProjectID   uint            `json:"project_id" binding:"required"`
	Type        string          `json:"type" binding:"required,oneof=service batch system"`
	Priority    int             `json:"priority" binding:"min=1,max=100"`
	Datacenters []string        `json:"datacenters"`
	TaskGroups  json.RawMessage `json:"task_groups" binding:"required"`
}

// JobResponse 作业响应
type JobResponse struct {
	ID          uint             `json:"id"`
	JobID       string           `json:"job_id"`
	Name        string           `json:"name"`
	Type        string           `json:"type"`
	Priority    int              `json:"priority"`
	Datacenters []string         `json:"datacenters"`
	Status      string           `json:"status"`
	NomadStatus string           `json:"nomad_status"`
	ProjectID   uint             `json:"project_id"`
	ProjectName string           `json:"project_name,omitempty"`
	CreatorID   uint             `json:"creator_id"`
	CreatorName string           `json:"creator_name,omitempty"`
	TaskGroups  json.RawMessage   `json:"task_groups,omitempty"`
	CreatedAt   string           `json:"created_at"`
	UpdatedAt   string           `json:"updated_at"`
}

// AllocationResponse 分配响应
type AllocationResponse struct {
	ID          uint     `json:"id"`
	AllocID     string   `json:"alloc_id"`
	JobID       string   `json:"job_id"`
	JobName     string   `json:"job_name,omitempty"`
	TaskName    string   `json:"task_name"`
	NodeID      string   `json:"node_id"`
	NodeName    string   `json:"node_name"`
	Status      string   `json:"status"`
	Healthy     bool     `json:"healthy"`
	IPAddresses []string `json:"ip_addresses"`
	Ports       []int    `json:"ports"`
	CreatedAt   string   `json:"created_at"`
}

// LogRequest 日志请求
type LogRequest struct {
	Offset int `form:"offset,default=0"`
	Limit  int `form:"limit,default=1000"`
}
