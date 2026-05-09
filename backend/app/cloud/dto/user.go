package dto

// UserListRequest 用户列表请求
type UserListRequest struct {
	Page     int    `form:"page,default=1"`
	PageSize int    `form:"pageSize,default=10"`
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
}

// UserCreateRequest 创建用户请求
type UserCreateRequest struct {
	Username string `json:"username" binding:"required,min=3,max=64"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	RoleIDs  []uint `json:"role_ids"`
}

// UserUpdateRequest 更新用户请求
type UserUpdateRequest struct {
	Email    string `json:"email" binding:"omitempty,email"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Status   string `json:"status"`
	RoleIDs  []uint `json:"role_ids"`
}

// UserResponse 用户响应
type UserResponse struct {
	ID         uint    `json:"id"`
	Username   string  `json:"username"`
	Email      string  `json:"email"`
	Nickname   string  `json:"nickname"`
	Avatar     string  `json:"avatar"`
	Status     string  `json:"status"`
	CreatedAt  string  `json:"created_at"`
	Roles      []RoleInfo `json:"roles"`
}

// RoleInfo 角色信息
type RoleInfo struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}
