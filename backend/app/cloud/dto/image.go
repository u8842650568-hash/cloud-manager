package dto

// ImageListRequest query parameters for listing images
type ImageListRequest struct {
	Page     int    `form:"page" binding:"min=1"`
	PageSize int    `form:"pageSize" binding:"min=1,max=100"`
	Keyword  string `form:"keyword"`
	Format   string `form:"format"`   // qcow2, raw, iso
	Status   string `form:"status"`   // active, syncing, error
	Category string `form:"category"` // base, snapshot, iso, unknown
}

// ImageRegisterRequest request to register an existing image
type ImageRegisterRequest struct {
	Path        string `json:"path" binding:"required"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

// ImageResponse single image response
type ImageResponse struct {
	ID            uint    `json:"id"`
	Name          string  `json:"name"`
	Path          string  `json:"path"`
	RbdPath       string  `json:"rbd_path"`
	RbdSynced     bool    `json:"rbd_synced"`
	Format        string  `json:"format"`
	VirtualSize   int64   `json:"virtual_size"`    // bytes
	ActualSize    int64   `json:"actual_size"`     // bytes
	VirtualSizeGB float64 `json:"virtual_size_gb"` // GB for display
	ActualSizeGB  float64 `json:"actual_size_gb"`  // GB for display
	Checksum      string  `json:"checksum"`
	Status        string  `json:"status"`
	UsageCount    int     `json:"usage_count"`
	Category      string  `json:"category"`
	Description   string  `json:"description"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
}

// ImageSyncResponse sync operation result
type ImageSyncResponse struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Removed int `json:"removed"`
	Errors  int `json:"errors"`
}

// ImageUsageResponse usage information for an image
type ImageUsageResponse struct {
	VMs       []ImageUsageItemResponse `json:"vms"`
	Templates []ImageUsageItemResponse `json:"templates"`
}

// ImageUsageItemResponse single usage item
type ImageUsageItemResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}
