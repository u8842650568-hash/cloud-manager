package dto

// FlavorListRequest 规格列表请求
type FlavorListRequest struct {
	Page     int  `form:"page,default=1"`
	PageSize int  `form:"pageSize,default=20"`
	Keyword  string `form:"keyword"`
	Enabled  *bool `form:"enabled"`
}

// FlavorCreateRequest 创建规格请求
type FlavorCreateRequest struct {
	Name        string `json:"name" binding:"required,min=1,max=64"`
	DisplayName string `json:"display_name" binding:"required,max=128"`
	CPU         int    `json:"cpu" binding:"required,min=1,max=128"`
	Memory      int    `json:"memory" binding:"required,min=256,max=262144"` // MB
	Description string `json:"description" max:"256"`
	SortOrder   int    `json:"sort_order"`
	Enabled     *bool  `json:"enabled"`
}

// FlavorUpdateRequest 更新规格请求
type FlavorUpdateRequest struct {
	DisplayName string `json:"display_name"`
	CPU         int    `json:"cpu" binding:"omitempty,min=1,max=128"`
	Memory      int    `json:"memory" binding:"omitempty,min=256,max=262144"`
	Description string `json:"description"`
	SortOrder   *int   `json:"sort_order"`
	Enabled     *bool  `json:"enabled"`
}

// FlavorResponse 规格响应
type FlavorResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	CPU         int    `json:"cpu"`
	Memory      int    `json:"memory"`
	MemoryGB    string `json:"memory_gb"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	Enabled     bool   `json:"enabled"`
	VMCount     int64  `json:"vm_count"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}
