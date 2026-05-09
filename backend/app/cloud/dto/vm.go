package dto

// BatchVMDeleteRequest 批量删除虚拟机请求
type BatchVMDeleteRequest struct {
	IDs    []uint `json:"ids" binding:"required,min=1,dive,required"`
	Reason string `json:"reason"`
}

// VMListRequest 虚拟机列表请求
type VMListRequest struct {
	Page       int    `form:"page,default=1"`
	PageSize   int    `form:"pageSize,default=10"`
	ProjectID  uint   `form:"project_id"`
	Keyword    string `form:"keyword"`
	Status     string `form:"status"`
}

// VMCreateRequest 创建虚拟机请求
type VMCreateRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=64"`
	ProjectID   uint   `json:"project_id" binding:"required"`
	Hostname    string `json:"hostname"`  // Custom hostname / 自定义主机名,留空则自动生成
	NodeName    string `json:"node_name"` // Target node / 目标节点，留空则使用本地节点

	// Source selection (mutually exclusive - exactly one required)
	// 源选择（互斥 - 必须且只能设置其中一个）
	TemplateID uint `json:"template_id"` // Use template / 使用模板
	ImageID    uint `json:"image_id"`    // Use base image (qcow2) / 使用基础镜像

	// Hardware config / 硬件配置
	FlavorID    uint   `json:"flavor_id"`                           // 规格ID，优先使用
	CPU         int    `json:"cpu" binding:"omitempty,min=1,max=128"`
	Memory      int    `json:"memory" binding:"omitempty,min=512,max=262144"` // MB
	DiskSize    int    `json:"disk_size" binding:"min=10,max=1000"` // GB（系统盘）
	StorageType string `json:"storage_type"`                       // "local" or "ceph-rbd", default "local"

	DataDisks     []DataDiskCreateInfo `json:"data_disks" binding:"max=3,dive"` // 可选数据盘，最多3块


	// Network / 网络
	NetworkMode     string `json:"network_mode"`          // always NAT
	Bridge          string `json:"bridge"`                // ignored, kept for API compat

	// Account configuration / 账户配置
	RootPassword string `json:"root_password" binding:"required,min=6,max=64"`
	UserName     string `json:"user_name"`    // Optional normal user / 可选普通用户
	UserPassword string `json:"user_password"` // Normal user password / 普通用户密码
}


// DataDiskCreateInfo 数据盘创建请求
type DataDiskCreateInfo struct {
	SizeGB     int    `json:"size_gb" binding:"required,min=1,max=4000"`
	AutoMount  bool   `json:"auto_mount"`
	MountPath  string `json:"mount_path"`
}

// AddDataDiskRequest 添加数据盘请求（运行中VM热添加）
type AddDataDiskRequest struct {
	SizeGB    int    `json:"size_gb" binding:"required,min=1,max=4000"`
	AutoMount bool   `json:"auto_mount"`
	MountPath string `json:"mount_path"`
}

// ResizeDiskRequest 磁盘扩容请求
type ResizeDiskRequest struct {
	SizeGB int `json:"size_gb" binding:"required,min=1,max=4000"`
}

// VMSyncRequest 同步虚拟机请求
type VMSyncRequest struct {
	ProjectID uint `json:"project_id"` // 目标项目 ID，为 0 时使用默认项目
}

// VMUpdateRequest 更新虚拟机请求（规格变更）
type VMUpdateRequest struct {
	FlavorID    uint   `json:"flavor_id"` // 变更到指定规格
	CPU         int    `json:"cpu" binding:"omitempty,min=1,max=128"`
	Memory      int    `json:"memory" binding:"omitempty,min=512,max=262144"`
}

// VMResponse 虚拟机响应
type VMResponse struct {
	ID            uint       `json:"id"`
	Name          string     `json:"name"`
	UUID          string     `json:"uuid"`
	ProjectID     uint       `json:"project_id"`
	ProjectName   string     `json:"project_name,omitempty"`
	CreatorID     uint       `json:"creator_id"`
	CreatorName   string     `json:"creator_name,omitempty"`
	TemplateID    uint       `json:"template_id"`
	TemplateName  string     `json:"template_name,omitempty"`
	ImageID       uint       `json:"image_id"`
	ImageName     string     `json:"image_name,omitempty"`
	FlavorID      uint       `json:"flavor_id"`
	FlavorName    string     `json:"flavor_name,omitempty"`
	CPU           int        `json:"cpu"`
	Memory        int        `json:"memory"`
	MemoryGB      int        `json:"memory_gb"`
	DiskSize      int        `json:"disk_size"`
	DiskSizeGB    int        `json:"disk_size_gb"`
	DiskPath      string     `json:"disk_path"`
	StorageType   string     `json:"storage_type"`
	NetworkMode     string     `json:"network_mode"`
	IPAddress       string     `json:"ip_address"`
	MACAddress    string     `json:"mac_address"`
	Bridge        string     `json:"bridge"`
	Status        string     `json:"status"`
	NodeName      string     `json:"node_name"`
	SSHPort       int        `json:"ssh_port"`
	Hostname      string     `json:"hostname"`
	Description   string     `json:"description"`
	NomadJobID    string     `json:"nomad_job_id"`
	DeleteReason  string     `json:"delete_reason,omitempty"`
	DeletedAt     string     `json:"deleted_at_zero,omitempty"`
	DataDisks     []DiskInfo `json:"data_disks,omitempty"`
	CreatedAt     string     `json:"created_at"`
	UpdatedAt     string     `json:"updated_at"`
}

// DiskInfo 磁盘信息
type DiskInfo struct {
	ID          uint   `json:"id"`
	DiskType    string `json:"disk_type"`    // system / data
	SizeGB      int    `json:"size_gb"`
	DiskPath    string `json:"disk_path"`
	Device      string `json:"device"`       // vda, vdb, ...
	Format      string `json:"format"`
	StorageType string `json:"storage_type"` // local / ceph-rbd
	AutoMount   bool   `json:"auto_mount"`   // 是否自动挂载
	MountPath   string `json:"mount_path"`   // 挂载路径（如 /mnt/data1）
}

// VMSnapshotURIRequest 快照URI请求
type VMSnapshotURIRequest struct {
	ID         uint `uri:"id"`
	SnapshotID uint `uri:"snapshot_id"`
}

// VMSnapshotCreateRequest 创建快照请求
type VMSnapshotCreateRequest struct {
	Name        string `json:"name" binding:"required,min=1,max=64"`
	Description string `json:"description,max=500"`
}

// VMSnapshotResponse 快照响应
type VMSnapshotResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Size        int64  `json:"size"`
	CreatedAt   string `json:"created_at"`
}

// TemplateListRequest 模板列表请求
type TemplateListRequest struct {
	Page     int    `form:"page,default=1"`
	PageSize int    `form:"pageSize,default=10"`
	Keyword  string `form:"keyword"`
	Status   string `form:"status"`
	Category string `form:"category"`
}

// TemplateCreateRequest 创建模板请求
type TemplateCreateRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=64"`
	DisplayName string `json:"display_name" binding:"required,max=128"`
	Description string `json:"description,max=512"`
	Category    string `json:"category,max=64"`
	CPU         int    `json:"cpu" binding:"min=1,max=128"`
	Memory      int    `json:"memory" binding:"min=512,max=262144"`
	DiskSize    int    `json:"disk_size" binding:"min=10,max=1000"`
	DiskPath    string `json:"disk_path" binding:"required,max=255"`
	ImageFormat string `json:"image_format" binding:"required,oneof=qcow2 raw"`
	UEFIEnabled bool   `json:"uefi_enabled"`
	NetworkMode string `json:"network_mode" binding:"omitempty,oneof=bridge nat"`
	Bridge      string `json:"bridge" binding:"omitempty,max=64"`
}

// TemplateUpdateRequest 更新模板请求
type TemplateUpdateRequest struct {
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
}

// TemplateResponse 模板响应
type TemplateResponse struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	CPU         int    `json:"cpu"`
	Memory      int    `json:"memory"`
	DiskSize    int    `json:"disk_size"`
	DiskPath    string `json:"disk_path"`
	ImageFormat string `json:"image_format"`
	UEFIEnabled bool   `json:"uefi_enabled"`
	NetworkMode string `json:"network_mode"`
	Bridge      string `json:"bridge"`
	Status      string `json:"status"`
	VMCount     int    `json:"vm_count"`
	CreatedAt   string `json:"created_at"`
}

// MakeImageRequest 制作镜像请求（将 VM 磁盘转换为基础镜像）
type MakeImageRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=128"`
	Description string `json:"description"`
}

// MakeImageResponse 制作镜像响应
type MakeImageResponse struct {
	ImageID   uint   `json:"image_id"`
	ImageName string `json:"image_name"`
	Status    string `json:"status"`
	Message   string `json:"message"`
}

// BatchCreateVMItem 批量创建单台虚拟机参数
type BatchCreateVMItem struct {
	Index          int     `json:"index"`
	Name           string  `json:"name"`
	ProjectName    string  `json:"project_name"`
	Hostname       string  `json:"hostname"`
	NodeName       string  `json:"node_name"`
	ImageName      string  `json:"image_name"`
	FlavorName     string  `json:"flavor_name"`
	StorageType    string  `json:"storage_type"`
	DiskSizeGB     int     `json:"disk_size_gb"`
	DataDisk1GB    int     `json:"data_disk1_gb"`
	DataDisk2GB    int     `json:"data_disk2_gb"`
	DataDisk3GB    int     `json:"data_disk3_gb"`
	NetworkMode    string  `json:"network_mode"`
	Bridge         string  `json:"bridge"`
	RootPassword   string  `json:"root_password"`
	CreateUser     string  `json:"create_user"`
	UserName       string  `json:"user_name"`
	UserPassword   string  `json:"user_password"`
}

// BatchCreateVMRequest 批量创建虚拟机请求
type BatchCreateVMRequest struct {
	Items []BatchCreateVMItem `json:"items" binding:"required,min=1,max=10,dive"`
}

// BatchValidateResponse 批量验证响应
type BatchValidateResponse struct {
	Valid   bool     `json:"valid"`
	Errors  []string `json:"errors,omitempty"`
	Items   []BatchValidateItem `json:"items"`
}

// BatchValidateItem 单条验证结果
type BatchValidateItem struct {
	Index  int     `json:"index"`
	Name   string  `json:"name"`
	Errors []string `json:"errors,omitempty"`
}

// DisasterRecoverRequest 故障恢复请求
type DisasterRecoverRequest struct {
	TargetNode    string `json:"target_node" binding:"required"`
	RootPassword  string `json:"root_password"`    // 本地存储无快照时必填
	TargetNetwork string `json:"target_network"`   // 目标节点上的网络
	SnapshotID    uint   `json:"snapshot_id"`      // 本地存储快照恢复时必填
}

// RecoveryNetworkOption 目标节点上的网络
type RecoveryNetworkOption struct {
	NetworkName string `json:"network_name"`
	BridgeName  string `json:"bridge_name"`
	Subnet      string `json:"subnet"`
	Gateway     string `json:"gateway"`
}

// RecoveryNodeOption 可选目标节点
type RecoveryNodeOption struct {
	NodeName        string                   `json:"node_name"`
	Status          string                   `json:"status"`
	AvailableCores  int                      `json:"available_cores"`
	AvailableMemory int                      `json:"available_memory"`
	IsSourceNode    bool                     `json:"is_source_node"`
	Networks        []RecoveryNetworkOption  `json:"networks"`
}

// RecoveryOptionsResponse 故障恢复选项
type RecoveryOptionsResponse struct {
	Eligible         bool                 `json:"eligible"`
	Reason           string               `json:"reason,omitempty"`
	StorageType      string               `json:"storage_type"`
	VMName           string               `json:"vm_name"`
	CPUCores         int                  `json:"cpu_cores"`
	MemoryMB         int                  `json:"memory_mb"`
	DataLossWarning  string               `json:"data_loss_warning,omitempty"`
	Snapshots        []SnapshotOption     `json:"snapshots,omitempty"`
	NoSnapshotReason string               `json:"no_snapshot_reason,omitempty"`
	OriginalNetwork  string               `json:"original_network,omitempty"`
	Nodes            []RecoveryNodeOption `json:"nodes"`
}

// SnapshotOption 快照选项（故障恢复用）
type SnapshotOption struct {
	SnapshotID   uint   `json:"snapshot_id"`
	Name         string `json:"name"`
	SnapshotName string `json:"snapshot_name"`
	Description  string `json:"description"`
	CreatedAt    string `json:"created_at"`
}
