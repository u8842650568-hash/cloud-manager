package dto

// ProjectListRequest 项目列表请求
type ProjectListRequest struct {
	Page     int    `form:"page,default=1"`
	PageSize int    `form:"pageSize,default=10"`
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
	OwnerID  uint   `form:"owner_id"`
}

// ProjectCreateRequest 创建项目请求
type ProjectCreateRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=64"`
	DisplayName string `json:"display_name" binding:"required,max=128"`
	Description string `json:"description,max=512"`
}

// ProjectUpdateRequest 更新项目请求
type ProjectUpdateRequest struct {
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// ProjectResponse 项目响应
type ProjectResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	OwnerID     uint   `json:"owner_id"`
	OwnerName   string `json:"owner_name,omitempty"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`

	// 统计信息
	VMCount     int `json:"vm_count,omitempty"`
	JobCount    int `json:"job_count,omitempty"`
	RunningJobs int `json:"running_jobs,omitempty"`
}
