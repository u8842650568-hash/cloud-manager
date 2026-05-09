package dto

// NetworkListRequest 网络列表请求
type NetworkListRequest struct {
	Page     int    `form:"page,default=1"`
	PageSize int    `form:"pageSize,default=10"`
	NodeName string `form:"node_name"`
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
}

// NetworkCreateRequest 创建网络请求
type NetworkCreateRequest struct {
	Name        string `json:"name" binding:"required,min=1,max=64"`
	NodeName    string `json:"node_name" binding:"required"`
	Subnet      string `json:"subnet" binding:"required"`
	Gateway     string `json:"gateway" binding:"required"`
	DHCPStart   string `json:"dhcp_start"`
	DHCEnd      string `json:"dhcp_end"`
	Description string `json:"description"`
	AutoStart   *bool  `json:"auto_start"`
	ProjectID   uint   `json:"project_id"`
}

// NetworkUpdateRequest 更新网络请求（仅限未被使用的网络）
type NetworkUpdateRequest struct {
	Subnet      string `json:"subnet" binding:"required"`
	Gateway     string `json:"gateway" binding:"required"`
	DHCPStart   string `json:"dhcp_start"`
	DHCEnd      string `json:"dhcp_end"`
	Description string `json:"description"`
}

// NetworkResponse 网络响应
type NetworkResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	BridgeName  string `json:"bridge_name"`
	Description string `json:"description"`
	Subnet      string `json:"subnet"`
	Gateway     string `json:"gateway"`
	DHCPStart   string `json:"dhcp_start"`
	DHCEnd      string `json:"dhcp_end"`
	Status      string `json:"status"`
	NodeName    string `json:"node_name"`
	AutoStart   bool   `json:"auto_start"`
	ProjectID   uint   `json:"project_id"`
	ProjectName string `json:"project_name,omitempty"`
	CreatorName string `json:"creator_name,omitempty"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// NetworkInfo represents network info from libvirt (for sync)
type NetworkInfo struct {
	Name       string `json:"name"`
	BridgeName string `json:"bridge_name"`
	Status     string `json:"status"`
	AutoStart  bool   `json:"auto_start"`
	Subnet     string `json:"subnet"`
	Gateway    string `json:"gateway"`
	DHCPStart  string `json:"dhcp_start"`
	DHCEnd     string `json:"dhcp_end"`
}
