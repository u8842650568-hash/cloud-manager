package models

// Permission represents a permission in format: module:resource:operation
type Permission struct {
	BaseModel
	Code        string `gorm:"size:100;not null;uniqueIndex" json:"code"`
	Module      string `gorm:"size:50;not null;index" json:"module"`
	Resource    string `gorm:"size:50;not null;index" json:"resource"`
	Operation   string `gorm:"size:50;not null;index" json:"operation"`
	Description string `gorm:"size:255" json:"description"`
}

// TableName specifies the table name for Permission
func (Permission) TableName() string {
	return "cloud_permissions"
}

// Built-in permissions
const (
	// User permissions
	PermUserList     = "user:list:read"
	PermUserCreate   = "user:create:write"
	PermUserUpdate   = "user:update:write"
	PermUserDelete   = "user:delete:write"
	PermUserResetPwd = "user:resetpwd:write"

	// Role permissions
	PermRoleList   = "role:list:read"
	PermRoleCreate = "role:create:write"
	PermRoleUpdate = "role:update:write"
	PermRoleDelete = "role:delete:write"
	PermRoleAssign = "role:assign:write"

	// Project permissions
	PermProjectList   = "project:list:read"
	PermProjectCreate = "project:create:write"
	PermProjectUpdate = "project:update:write"
	PermProjectDelete = "project:delete:write"

	// VM permissions
	PermVMList   = "vm:list:read"
	PermVMCreate = "vm:create:write"
	PermVMUpdate = "vm:update:write"
	PermVMDelete = "vm:delete:write"
	PermVMStart  = "vm:start:write"
	PermVMStop   = "vm:stop:write"
	PermVMRestart = "vm:restart:write"
	PermVMConsole = "vm:console:read"
	PermVMSnapshot = "vm:snapshot:write"

	// Flavor permissions
	PermFlavorList   = "flavor:list:read"
	PermFlavorCreate = "flavor:create:write"
	PermFlavorUpdate = "flavor:update:write"
	PermFlavorDelete = "flavor:delete:write"

	// Job permissions
	PermJobList = "job:list:read"
	PermJobCreate = "job:create:write"
	PermJobUpdate = "job:update:write"
	PermJobDelete = "job:delete:write"
	PermJobStart  = "job:start:write"
	PermJobStop   = "job:stop:write"
	PermJobLogs   = "job:logs:read"
	PermJobExec   = "job:exec:read"

	// Template permissions
	PermTemplateList   = "template:list:read"
	PermTemplateCreate = "template:create:write"
	PermTemplateUpdate = "template:update:write"
	PermTemplateDelete = "template:delete:write"

	// Image permissions
	PermImageList    = "image:list:read"
	PermImageSync    = "image:sync:write"
	PermImageCreate  = "image:create:write"
	PermImageDelete  = "image:delete:write"

	// Disk permissions
	PermDiskList   = "disk:list:read"
	PermDiskDelete = "disk:delete:write"

	// Cluster permissions
	PermClusterList = "cluster:list:read"
	PermClusterNode = "cluster:node:read"

	// Port forwarding permissions
	PermPortList   = "port:list:read"
	PermPortCreate = "port:create:write"
	PermPortDelete = "port:delete:write"

	// Alert permissions
	PermAlertList   = "alert:list:read"
	PermAlertCreate = "alert:create:write"
	PermAlertUpdate = "alert:update:write"
	PermAlertDelete = "alert:delete:write"
	PermAlertResolve = "alert:resolve:write"

	// Notification permissions
	PermNotificationList   = "notification:list:read"
	PermNotificationCreate = "notification:create:write"
	PermNotificationUpdate = "notification:update:write"
	PermNotificationDelete = "notification:delete:write"

	// Audit log permissions
	PermAuditLogList = "audit:list:read"
	PermAuditLogExport = "audit:export:read"

	// Console/Service discovery
	PermServiceList   = "service:list:read"
	PermServiceUpdate = "service:update:write"

	// Network permissions
	PermNetworkList   = "network:list:read"
	PermNetworkCreate = "network:create:write"
	PermNetworkDelete = "network:delete:write"
)

var AllPermissions = []string{
	// User
	PermUserList, PermUserCreate, PermUserUpdate, PermUserDelete, PermUserResetPwd,
	// Role
	PermRoleList, PermRoleCreate, PermRoleUpdate, PermRoleDelete, PermRoleAssign,
	// Project
	PermProjectList, PermProjectCreate, PermProjectUpdate, PermProjectDelete,
	// VM
	PermVMList, PermVMCreate, PermVMUpdate, PermVMDelete, PermVMStart, PermVMStop, PermVMRestart, PermVMConsole, PermVMSnapshot,
	// Job
	PermJobList, PermJobCreate, PermJobUpdate, PermJobDelete, PermJobStart, PermJobStop, PermJobLogs, PermJobExec,
	// Template
	PermTemplateList, PermTemplateCreate, PermTemplateUpdate, PermTemplateDelete,
	// Image
	PermImageList, PermImageSync, PermImageCreate, PermImageDelete,
	// Disk
	PermDiskList, PermDiskDelete,
	// Alert
	PermAlertList, PermAlertCreate, PermAlertUpdate, PermAlertDelete, PermAlertResolve,
	// Audit
	PermAuditLogList,
	// Cluster
	PermClusterList, PermClusterNode,
	// Port
	PermPortList, PermPortCreate, PermPortDelete,
	// Service
		PermServiceList, PermServiceUpdate,
	// Network
	PermNetworkList, PermNetworkCreate, PermNetworkDelete,
	// Flavor
	PermFlavorList, PermFlavorCreate, PermFlavorUpdate, PermFlavorDelete,
}
