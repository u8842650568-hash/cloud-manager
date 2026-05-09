package apis

import (
	"fmt"
	"net/http"
	"time"

	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"
	"bdc/cloud-manager/config"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AgentSyncController handles agent sync requests
type AgentSyncController struct {
	db          *gorm.DB
	syncToken   string
	agentClient *service.AgentClient
}

// NewAgentSyncController creates a new agent sync controller
func NewAgentSyncController(db *gorm.DB, syncToken string, agentClient *service.AgentClient) *AgentSyncController {
	return &AgentSyncController{db: db, syncToken: syncToken, agentClient: agentClient}
}

// SyncPayload represents the data pushed by agents
type SyncPayload struct {
	NodeName  string        `json:"node_name"`
	Timestamp int64         `json:"timestamp"`
	VMs       []SyncVM      `json:"vms"`
	NodeStats *NodeStats    `json:"node_stats,omitempty"`
	Networks  []SyncNetwork `json:"networks,omitempty"`
}

// SyncVM represents a single VM's state from the agent
type SyncVM struct {
	Name       string `json:"name"`
	UUID       string `json:"uuid"`
	Status     string `json:"status"`
	CPU        int    `json:"cpu"`
	MemoryMB   int    `json:"memory_mb"`
	DiskPath   string `json:"disk_path"`
	MACAddress string `json:"mac_address"`
	IPAddress  string `json:"ip_address"`
	VNCPort    int    `json:"vnc_port"`
}

// NodeStats represents node resource stats
type NodeStats struct {
	CPUCount       int   `json:"cpu_count"`
	MemoryTotalMB  int   `json:"memory_total_mb"`
	DiskTotalBytes int64 `json:"disk_total_bytes"`
	DiskUsedBytes  int64 `json:"disk_used_bytes"`
}

// SyncNetwork represents a network from agent sync
type SyncNetwork struct {
	Name       string `json:"name"`
	BridgeName string `json:"bridge_name"`
	Status     string `json:"status"`
	AutoStart  bool   `json:"auto_start"`
	Gateway    string `json:"gateway"`
	Netmask    string `json:"netmask"`
	DHCPStart  string `json:"dhcp_start"`
	DHCEnd     string `json:"dhcp_end"`
}

// SyncResponse is the response for a sync request
type SyncResponse struct {
	Synced  int `json:"synced"`
	Updated int `json:"updated"`
	Created int `json:"created"`
}

// SyncVMs handles POST /api/v1/agent/sync
func (c *AgentSyncController) SyncVMs(ctx *gin.Context) {
	// Verify sync token
	token := ctx.GetHeader("X-Sync-Token")
	if token == "" {
		token = ctx.GetHeader("Authorization")
		if len(token) > 7 && token[:7] == "Bearer " {
			token = token[7:]
		}
	}
	if token != c.syncToken {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "invalid sync token"})
		return
	}

	var payload SyncPayload
	if err := ctx.ShouldBindJSON(&payload); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload: " + err.Error()})
		return
	}

	if payload.NodeName == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "node_name required"})
		return
	}

	synced := 0
	updated := 0
	created := 0

	// Resolve agent node name to canonical name (e.g. consul-204 → nomad-204)
	canonicalNodeName := payload.NodeName
	if c.agentClient != nil {
		canonicalNodeName = c.agentClient.ResolveNodeName(payload.NodeName)
	}

	for _, vm := range payload.VMs {
		synced++

		// Try to find existing VM by libvirt_name (skip pending_delete)
		var existing models.VM
		result := c.db.Where("libvirt_name = ? AND status != ? AND deleted_at IS NULL",
			vm.Name, models.VMStatusPendingDelete).First(&existing)

		if result.Error == nil {
			// Detect IP change for port forwarding sync
			ipChanged := vm.IPAddress != "" && existing.IPAddress != "" &&
				vm.IPAddress != existing.IPAddress

			// Update existing VM (only if not pending_delete)
			updates := map[string]interface{}{
				"ip_address": vm.IPAddress,
				"node_name":  canonicalNodeName,
			}
			// Don't override status - status is managed by user actions (start/stop/force-stop)
			// Only sync cpu/memory from libvirt if VM is running;
			// for stopped VMs, libvirt shows OLD specs which would overwrite pending flavor changes
			if existing.Status == models.VMStatusRunning {
				if vm.CPU > 0 {
					updates["cpu"] = vm.CPU
				}
				if vm.MemoryMB > 0 {
					updates["memory"] = vm.MemoryMB
				}
			}
			if vm.DiskPath != "" {
				updates["disk_path"] = vm.DiskPath
			}
			if err := c.db.Model(&existing).Updates(updates).Error; err != nil {
				fmt.Printf("Agent sync: failed to update VM %s: %v\n", vm.Name, err)
				continue
			}
			updated++

			// Sync port forwards if IP changed
			if ipChanged && existing.ID > 0 {
				oldIP := existing.IPAddress
				newIP := vm.IPAddress
				go func(vmID uint, old, newIP string) {
					portSvc := service.NewPortForwardService(c.db, c.agentClient)
					portSvc.SyncByVMID(vmID, old, newIP)
				}(existing.ID, oldIP, newIP)
			}
		} else if result.Error == gorm.ErrRecordNotFound {
			// Skip if this libvirt domain belongs to a pending_delete VM
			var pendingVM models.VM
			if c.db.Where("libvirt_name = ? AND status = ? AND deleted_at IS NULL", vm.Name, models.VMStatusPendingDelete).First(&pendingVM).Error == nil {
				continue
			}
			// Auto-register VM not in cloud_vms (like block-chain-server)
			// Only create if it has a meaningful name and is running or stopped
			if vm.Name != "" && (vm.Status == "running" || vm.Status == "stopped") {
				// Check if VM with this UUID already exists (may be soft-deleted)
				var existingByUUID models.VM
				if c.db.Unscoped().Where("uuid = ?", vm.UUID).First(&existingByUUID).Error == nil {
					continue
				}

				newVM := models.VM{
					Name:        vm.Name,
					LibvirtName: vm.Name,
					UUID:        vm.UUID,
					Status:      agentStatusToVMStatus(vm.Status),
					NodeName:    canonicalNodeName,
					IPAddress:   vm.IPAddress,
					CPU:         vm.CPU,
					Memory:      vm.MemoryMB,
					DiskPath:    vm.DiskPath,
					NetworkMode: "bridge",
					Bridge:      "virbr0",
					ProjectID:   1, // Default project
					CreatorID:   1, // Admin user
				}
				if err := c.db.Create(&newVM).Error; err != nil {
					fmt.Printf("Agent sync: failed to create VM %s: %v\n", vm.Name, err)
					continue
				}
				created++
			}
		}
	}

	fmt.Printf("Agent sync from %s: synced=%d updated=%d created=%d\n",
		payload.NodeName, synced, updated, created)


	// Sync networks from agent
	for _, sn := range payload.Networks {
		var existing models.Network
		result := c.db.Where("name = ? AND node_name = ?", sn.Name, canonicalNodeName).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			subnet := ""
			if sn.Gateway != "" && sn.Netmask != "" {
				subnet = sn.Gateway + "/" + sn.Netmask
			}
			network := models.Network{
				Name:       sn.Name,
				BridgeName: sn.BridgeName,
				Subnet:     subnet,
				Gateway:    sn.Gateway,
				DHCPStart:  sn.DHCPStart,
				DHCEnd:     sn.DHCEnd,
				Status:     sn.Status,
				NodeName:   canonicalNodeName,
				AutoStart:  sn.AutoStart,
				ProjectID:  1,
				CreatorID:  1,
			}
			c.db.Create(&network)
		} else if result.Error == nil {
			updates := map[string]interface{}{
				"bridge_name": sn.BridgeName,
				"status":      sn.Status,
				"dhcp_start":  sn.DHCPStart,
				"dhc_end":     sn.DHCEnd,
			}
			if sn.Gateway != "" {
				updates["gateway"] = sn.Gateway
			}
			if sn.Netmask != "" && sn.Gateway != "" {
				updates["subnet"] = sn.Gateway + "/" + sn.Netmask
			}
			c.db.Model(&existing).Updates(updates)
		}
	}

	ctx.JSON(http.StatusOK, SyncResponse{
		Synced:  synced,
		Updated: updated,
		Created: created,
	})
}

// GetTime handles GET /api/v1/agent/time
func (c *AgentSyncController) GetTime(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, gin.H{
		"timestamp": time.Now().UnixNano(),
	})
}

// agentStatusToVMStatus maps agent VM status to cloud_vms status
func agentStatusToVMStatus(status string) string {
	switch status {
	case "running":
		return string(models.VMStatusRunning)
	case "stopped", "shut off":
		return string(models.VMStatusStopped)
	case "paused", "suspended":
		return string(models.VMStatusStopped)
	case "crashed", "error":
		return string(models.VMStatusError)
	default:
		return string(models.VMStatusError)
	}
}

// RegisterAgentRoutes registers agent sync routes (outside JWT middleware)
func RegisterAgentRoutes(r *gin.RouterGroup, db *gorm.DB) {
	syncToken := ""
	if config.C != nil && config.C.Agent.SyncToken != "" {
		syncToken = config.C.Agent.SyncToken
	}
	agentClient, _ := service.NewAgentClient()
	ctrl := NewAgentSyncController(db, syncToken, agentClient)
	{
		r.POST("/sync", ctrl.SyncVMs)
		r.GET("/time", ctrl.GetTime)
	}
}
