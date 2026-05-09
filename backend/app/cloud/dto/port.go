package dto

// PortForwardListRequest 端口转发列表请求
type PortForwardListRequest struct {
	Page      int    `form:"page,default=1"`
	PageSize  int    `form:"pageSize,default=10"`
	ProjectID uint   `form:"project_id"`
	VMID      uint   `form:"vm_id"`
	JobID     uint   `form:"job_id"`
	NodeName  string `form:"node_name"`
	Status    string `form:"status"`
	Keyword   string `form:"keyword"`
}

// PortForwardCreateRequest 创建端口转发请求
type PortForwardCreateRequest struct {
	Name         string `json:"name" binding:"required,min=2,max=64"`
	Protocol     string `json:"protocol" binding:"omitempty,oneof=tcp udp"`
	ExternalPort int    `json:"external_port" binding:"required,min=1000,max=65535"`
	InternalPort int    `json:"internal_port" binding:"required,min=1,max=65535"`
	TargetIP     string `json:"target_ip" binding:"omitempty,ip"`
	ProjectID    uint   `json:"project_id" binding:"required"`
	VMID         uint   `json:"vm_id"`
	JobID        uint   `json:"job_id"`
	Description  string `json:"description,max=500"`
}

// PortForwardResponse 端口转发响应
type PortForwardResponse struct {
	ID           uint   `json:"id"`
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	ExternalPort int    `json:"external_port"`
	InternalPort int    `json:"internal_port"`
	TargetIP     string `json:"target_ip"`
	NodeName     string `json:"node_name,omitempty"`
	ProjectID    uint   `json:"project_id"`
	ProjectName  string `json:"project_name,omitempty"`
	VMID         uint   `json:"vm_id,omitempty"`
	VMName       string `json:"vm_name,omitempty"`
	Status       string `json:"status"`
	Synced       bool   `json:"synced"`
	Description  string `json:"description"`
	CreatorID    uint   `json:"creator_id"`
	CreatedAt    string `json:"created_at"`
}

// BatchPortStatusRequest 批量更新端口转发状态请求
type BatchPortStatusRequest struct {
	IDs    []uint `json:"ids" binding:"required,min=1,dive,required"`
	Status string `json:"status" binding:"required,oneof=active disabled"`
}

// ServiceListRequest 服务列表请求
type ServiceListRequest struct {
	Keyword string `form:"keyword"`
}

// ServiceInfo 服务信息
type ServiceInfo struct {
	Name      string   `json:"name"`
	Instances []string `json:"instances"`
	Status    string   `json:"status"`
	Address   string   `json:"address"`
	Port      int      `json:"port"`
}

// KVListRequest KV 列表请求
type KVListRequest struct {
	Prefix string `form:"prefix"`
}

// KVPutRequest KV 写入请求
type KVPutRequest struct {
	Key   string `json:"key" binding:"required"`
	Value string `json:"value" binding:"required"`
}
