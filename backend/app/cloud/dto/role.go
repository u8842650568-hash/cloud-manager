package dto

// RoleListRequest 角色列表请求
type RoleListRequest struct {
	Page     int    `form:"page,default=1"`
	PageSize int    `form:"pageSize,default=10"`
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
}

// RoleCreateRequest 创建角色请求
type RoleCreateRequest struct {
	Name        string   `json:"name" binding:"required,min=2,max=64"`
	DisplayName string   `json:"displayName" binding:"required"`
	Description string   `json:"description"`
	PermissionCodes []string `json:"permission_codes"`
}

// RoleUpdateRequest 更新角色请求
type RoleUpdateRequest struct {
	DisplayName string   `json:"displayName"`
	Description string   `json:"description"`
	PermissionCodes []string `json:"permission_codes"`
	Status      string   `json:"status"`
}

// RoleResponse 角色响应
type RoleResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	Permissions []PermissionInfo `json:"permissions,omitempty"`
}

// PermissionInfo 权限信息
type PermissionInfo struct {
	ID       uint   `json:"id"`
	Code     string `json:"code"`
	Module   string `json:"module"`
	Resource string `json:"resource"`
	Operation string `json:"operation"`
}

// AssignRolePermissionRequest 分配权限请求
type AssignRolePermissionRequest struct {
	PermissionCodes []string `json:"permission_codes" binding:"required"`
}
