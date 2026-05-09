package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"bdc/cloud-manager/app/cloud/apis"
	"bdc/cloud-manager/app/cloud/middleware"
	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/app/cloud/service"
	"bdc/cloud-manager/config"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	// Load configuration - support CONFIG_PATH env var for local development
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config/settings.yml"
	}
	config.MustLoad(configPath)

	// Set gin mode
	if config.C.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Initialize database
	db, err := initDB()
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Auto migrate
	if err := models.AutoMigrate(db); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	// Skip InitJobTables - tables should be manually created once
	// if err := models.InitJobTables(db); err != nil {
	// 	log.Printf("Warning: Failed to initialize job tables: %v", err)
	// }

	// Initialize services
	jwtService := service.NewJWTService()
	nomadService, err := service.NewNomadService()
	if err != nil {
		log.Printf("Warning: Failed to initialize Nomad service: %v", err)
		nomadService = nil
	}

	// Initialize job service (needed by controllers and auto-sync)
	var jobService *service.JobService
	if nomadService != nil {
		jobService = service.NewJobService(db, nomadService)

		// Auto-sync Nomad jobs on startup
		log.Println("Auto-syncing Nomad jobs on startup...")
		if err := jobService.SyncNomadJobs(); err != nil {
			log.Printf("Warning: Failed to auto-sync Nomad jobs: %v", err)
		} else {
			log.Println("Nomad jobs synced successfully")
		}
	}

	// Initialize Consul service
	var consulCtrl *apis.ConsulController
	if config.C.Consul.Addr != "" {
		consulCtrl, err = apis.NewConsulController(config.C.Consul.Addr)
		if err != nil {
			log.Printf("Warning: Failed to initialize Consul service: %v", err)
			consulCtrl = nil
		}
	}

	// Initialize router
	r := gin.Default()

	// Initialize agent client (for VM image operations via agent)
	agentCli, _ := service.NewAgentClient()

	// Global middleware
	r.Use(middleware.AuditMiddleware(db))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "database": "connected"})
	})

	// API routes
	v1 := r.Group("/api/v1")
	{
		// Agent sync endpoints (token auth, NOT JWT)
		apis.RegisterAgentRoutes(v1.Group("/agent"), db)

		// Initialize controllers
		authCtrl := apis.NewAuthController(db)
		userCtrl := apis.NewUserController(db)
		roleCtrl := apis.NewRoleController(db)
		projectCtrl := apis.NewProjectController(db)
		vmCtrl := apis.NewVMController(db, nomadService, agentCli)
		vncCtrl := apis.NewVNCController(db, nomadService)
		templateCtrl := apis.NewTemplateController(db)
		imageCtrl := apis.NewImageController(db)
		diskCtrl := apis.NewDiskController(db)
		jobCtrl := apis.NewJobController(db, nomadService)
		portCtrl := apis.NewPortForwardController(db)
		alertCtrl := apis.NewAlertController(db, config.C.Prometheus.Addr)
		networkCtrl := apis.NewNetworkController(db, nomadService)
		flavorCtrl := apis.NewFlavorController(db)

		var clusterCtrl *apis.ClusterController
		if nomadService != nil {
			clusterCtrl = apis.NewClusterController(nomadService)
		}

		// Public routes (no auth required)
		auth := v1.Group("/auth")
		{
			auth.POST("/login", authCtrl.Login)
			auth.POST("/register", authCtrl.Register)
		}

		// Protected routes (auth required)
		protected := v1.Group("")
		protected.Use(middleware.AuthMiddleware(jwtService))
		{
			// Auth routes
			auth := protected.Group("/auth")
			{
				auth.GET("/me", authCtrl.GetCurrentUser)
				auth.POST("/logout", authCtrl.Logout)
				auth.PUT("/password", authCtrl.ChangePassword)
			}

			// User management
			users := protected.Group("/users")
			{
				users.GET("", middleware.PermissionMiddleware(db, models.PermUserList), userCtrl.List)
				users.GET("/:id", middleware.PermissionMiddleware(db, models.PermUserList), userCtrl.Get)
				users.POST("", middleware.PermissionMiddleware(db, models.PermUserCreate), userCtrl.Create)
				users.PUT("/:id", middleware.PermissionMiddleware(db, models.PermUserUpdate), userCtrl.Update)
				users.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermUserDelete), userCtrl.Delete)
				users.POST("/:id/password", middleware.PermissionMiddleware(db, models.PermUserUpdate), userCtrl.ResetPassword)
			}

			// Role management
			roles := protected.Group("/roles")
			{
				roles.GET("", middleware.PermissionMiddleware(db, models.PermRoleList), roleCtrl.List)
				roles.GET("/:id", middleware.PermissionMiddleware(db, models.PermRoleList), roleCtrl.Get)
				roles.POST("", middleware.PermissionMiddleware(db, models.PermRoleCreate), roleCtrl.Create)
				roles.PUT("/:id", middleware.PermissionMiddleware(db, models.PermRoleUpdate), roleCtrl.Update)
				roles.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermRoleDelete), roleCtrl.Delete)
				roles.GET("/permissions", roleCtrl.ListPermissions)
				roles.PUT("/:id/permissions", middleware.PermissionMiddleware(db, models.PermRoleUpdate), roleCtrl.AssignPermissions)
			}

			// Project management
			projects := protected.Group("/projects")
			{
				projects.GET("", middleware.PermissionMiddleware(db, models.PermProjectList), projectCtrl.List)
				projects.GET("/:id", middleware.PermissionMiddleware(db, models.PermProjectList), projectCtrl.Get)
				projects.POST("", middleware.PermissionMiddleware(db, models.PermProjectCreate), projectCtrl.Create)
				projects.PUT("/:id", middleware.PermissionMiddleware(db, models.PermProjectUpdate), projectCtrl.Update)
				projects.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermProjectDelete), projectCtrl.Delete)
				projects.GET("/:id/stats", middleware.PermissionMiddleware(db, models.PermProjectList), projectCtrl.GetStats)
			}

			// Cluster management
			if clusterCtrl != nil {
				cluster := protected.Group("/cluster")
				{
					cluster.GET("/overview", middleware.PermissionMiddleware(db, models.PermClusterList), clusterCtrl.GetOverview)
					cluster.GET("/health", middleware.PermissionMiddleware(db, models.PermClusterList), clusterCtrl.GetHealth)
					cluster.GET("/nodes", middleware.PermissionMiddleware(db, models.PermClusterNode), clusterCtrl.ListNodes)
					cluster.GET("/nodes/:id", middleware.PermissionMiddleware(db, models.PermClusterNode), clusterCtrl.GetNode)
					cluster.GET("/nodes/:id/allocations", middleware.PermissionMiddleware(db, models.PermClusterNode), clusterCtrl.GetNodeAllocations)
					cluster.GET("/nodes/:id/resources", middleware.PermissionMiddleware(db, models.PermClusterNode), clusterCtrl.GetNodeResources)

					// Ceph cluster
					cluster.GET("/ceph/overview", middleware.PermissionMiddleware(db, models.PermClusterList), clusterCtrl.GetCephOverview)
					cluster.GET("/ceph/osds", middleware.PermissionMiddleware(db, models.PermClusterList), clusterCtrl.GetCephOSDs)
					cluster.GET("/ceph/pools", middleware.PermissionMiddleware(db, models.PermClusterList), clusterCtrl.GetCephPools)
				}
			}

			// Flavor (VM specs) management
			flavors := protected.Group("/flavors")
			{
				flavors.GET("", middleware.PermissionMiddleware(db, models.PermFlavorList), flavorCtrl.List)
				flavors.GET("/enabled", flavorCtrl.ListEnabled)
				flavors.GET("/:id", middleware.PermissionMiddleware(db, models.PermFlavorList), flavorCtrl.Get)
				flavors.POST("", middleware.PermissionMiddleware(db, models.PermFlavorCreate), flavorCtrl.Create)
				flavors.PUT("/:id", middleware.PermissionMiddleware(db, models.PermFlavorUpdate), flavorCtrl.Update)
				flavors.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermFlavorDelete), flavorCtrl.Delete)
			}

			// VM management
			vms := protected.Group("/vms")
			{
				// Batch operations (must be before /:id routes)
				vms.POST("/batch/start", middleware.PermissionMiddleware(db, models.PermVMStart), vmCtrl.BatchStart)
				vms.POST("/batch/restore", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.BatchRestore)
				vms.POST("/batch/stop", middleware.PermissionMiddleware(db, models.PermVMStop), vmCtrl.BatchStop)
				vms.POST("/batch/force-stop", middleware.PermissionMiddleware(db, models.PermVMStop), vmCtrl.BatchForceStop)
				vms.POST("/batch/restart", middleware.PermissionMiddleware(db, models.PermVMRestart), vmCtrl.BatchRestart)
				vms.POST("/batch/delete", middleware.PermissionMiddleware(db, models.PermVMDelete), vmCtrl.BatchDelete)
				vms.POST("/batch/force-delete", middleware.PermissionMiddleware(db, models.PermVMDelete), vmCtrl.BatchForceDelete)
					vms.POST("/batch/validate", middleware.PermissionMiddleware(db, models.PermVMCreate), vmCtrl.BatchValidate)
					vms.POST("/batch/create", middleware.PermissionMiddleware(db, models.PermVMCreate), vmCtrl.BatchCreate)

				vms.GET("", middleware.PermissionMiddleware(db, models.PermVMList), vmCtrl.List)
				vms.GET("/:id", middleware.PermissionMiddleware(db, models.PermVMList), vmCtrl.Get)
				vms.POST("", middleware.PermissionMiddleware(db, models.PermVMCreate), vmCtrl.Create)
				vms.PUT("/:id", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.Update)
				vms.PUT("/:id/description", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.UpdateDescription)
				vms.POST("/:id/start", middleware.PermissionMiddleware(db, models.PermVMStart), vmCtrl.Start)
				vms.POST("/:id/stop", middleware.PermissionMiddleware(db, models.PermVMStop), vmCtrl.Stop)
				vms.POST("/:id/force-stop", middleware.PermissionMiddleware(db, models.PermVMStop), vmCtrl.ForceStop)
				vms.POST("/:id/restart", middleware.PermissionMiddleware(db, models.PermVMRestart), vmCtrl.Restart)
				vms.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermVMDelete), vmCtrl.Delete)
				vms.DELETE("/:id/force", middleware.PermissionMiddleware(db, models.PermVMDelete), vmCtrl.ForceDelete)
				vms.POST("/:id/restore", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.Restore)
					vms.GET("/:id/recovery-options", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.GetRecoveryOptions)
					vms.POST("/:id/disaster-recover", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.DisasterRecover)
				vms.GET("/:id/console", middleware.PermissionMiddleware(db, models.PermVMConsole), vmCtrl.GetConsole)
				vms.POST("/:id/enable-vnc", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.EnableVNC)
				vms.GET("/:id/snapshots", middleware.PermissionMiddleware(db, models.PermVMSnapshot), vmCtrl.GetSnapshots)
				vms.POST("/:id/snapshots", middleware.PermissionMiddleware(db, models.PermVMSnapshot), vmCtrl.CreateSnapshot)
				vms.DELETE("/:id/snapshots/:snapshot_id", middleware.PermissionMiddleware(db, models.PermVMSnapshot), vmCtrl.DeleteSnapshot)
				vms.POST("/:id/snapshots/:snapshot_id/revert", middleware.PermissionMiddleware(db, models.PermVMSnapshot), vmCtrl.RevertSnapshot)
				vms.POST("/:id/sync", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.SyncStatus)
					vms.POST("/:id/disks", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.AddDisk)
					vms.PUT("/:id/disks/:disk_id", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.ResizeDisk)
					vms.POST("/:id/make-image", middleware.PermissionMiddleware(db, models.PermVMUpdate), vmCtrl.MakeImage)
				vms.POST("/sync/libvirt", middleware.PermissionMiddleware(db, models.PermVMCreate), vmCtrl.SyncLibvirt)
				// Image list endpoints for VM creation
				vms.GET("/images/base", middleware.PermissionMiddleware(db, models.PermVMList), vmCtrl.GetBaseImages)
				vms.GET("/images/iso", middleware.PermissionMiddleware(db, models.PermVMList), vmCtrl.GetISOImages)
				// VNC WebSocket endpoint
				vms.GET("/:id/vnc", middleware.PermissionMiddleware(db, models.PermVMConsole), vncCtrl.HandleVNCWebSocket)
			}

			// VM Template management
			templates := protected.Group("/templates")
			{
				templates.GET("", middleware.PermissionMiddleware(db, models.PermTemplateList), templateCtrl.List)
				templates.GET("/:id", middleware.PermissionMiddleware(db, models.PermTemplateList), templateCtrl.Get)
				templates.POST("", middleware.PermissionMiddleware(db, models.PermTemplateCreate), templateCtrl.Create)
				templates.PUT("/:id", middleware.PermissionMiddleware(db, models.PermTemplateUpdate), templateCtrl.Update)
				templates.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermTemplateDelete), templateCtrl.Delete)
			}

			// Image management
			images := protected.Group("/images")
			{
				images.GET("", middleware.PermissionMiddleware(db, models.PermImageList), imageCtrl.List)
				images.GET("/:id", middleware.PermissionMiddleware(db, models.PermImageList), imageCtrl.Get)
				images.POST("/sync", middleware.PermissionMiddleware(db, models.PermImageSync), imageCtrl.Sync)
				images.POST("/register", middleware.PermissionMiddleware(db, models.PermImageCreate), imageCtrl.Register)
				images.POST("/upload", middleware.PermissionMiddleware(db, models.PermImageCreate), imageCtrl.Upload)
				images.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermImageDelete), imageCtrl.Delete)
				images.GET("/:id/usage", middleware.PermissionMiddleware(db, models.PermImageList), imageCtrl.GetUsage)
				images.POST("/:id/sync-rbd", middleware.PermissionMiddleware(db, models.PermImageCreate), imageCtrl.SyncToRBD)
				images.POST("/sync-all-rbd", middleware.PermissionMiddleware(db, models.PermImageCreate), imageCtrl.SyncAllToRBD)
			}

			// Disk management (vm-disk category images)
			disks := protected.Group("/disks")
			{
				disks.GET("", middleware.PermissionMiddleware(db, models.PermDiskList), diskCtrl.List)
				disks.GET("/:id", middleware.PermissionMiddleware(db, models.PermDiskList), diskCtrl.Get)
				disks.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermDiskDelete), diskCtrl.Delete)
				disks.GET("/:id/usage", middleware.PermissionMiddleware(db, models.PermDiskList), diskCtrl.GetUsage)
			}

			// Job management (cloud-manager created jobs)
			jobs := protected.Group("/jobs")
			{
				jobs.GET("", middleware.PermissionMiddleware(db, models.PermJobList), jobCtrl.List)
				jobs.GET("/:id", middleware.PermissionMiddleware(db, models.PermJobList), jobCtrl.Get)
				jobs.POST("", middleware.PermissionMiddleware(db, models.PermJobCreate), jobCtrl.Create)
				jobs.POST("/:id/deploy", middleware.PermissionMiddleware(db, models.PermJobStart), jobCtrl.Deploy)
				jobs.POST("/:id/start", middleware.PermissionMiddleware(db, models.PermJobStart), jobCtrl.Start)
				jobs.POST("/:id/stop", middleware.PermissionMiddleware(db, models.PermJobStop), jobCtrl.Stop)
				jobs.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermJobDelete), jobCtrl.Delete)
				jobs.GET("/:id/allocations", middleware.PermissionMiddleware(db, models.PermJobList), jobCtrl.GetAllocations)
				jobs.GET("/:id/logs", middleware.PermissionMiddleware(db, models.PermJobLogs), jobCtrl.GetLogs)
				jobs.POST("/:id/sync", middleware.PermissionMiddleware(db, models.PermJobUpdate), jobCtrl.SyncStatus)
				jobs.POST("/sync/nomad", middleware.PermissionMiddleware(db, models.PermJobCreate), jobCtrl.SyncNomadJobs)
			}

			// Nomad cluster jobs (read-only from Nomad API + stop/purge)
			nomadJobCtrl := apis.NewNomadJobController(nomadService, jobService, db)
			nomadJobs := protected.Group("/nomad-jobs")
			{
				nomadJobs.GET("", middleware.PermissionMiddleware(db, models.PermJobList), nomadJobCtrl.ListNomadJobs)
				nomadJobs.GET("/:id", middleware.PermissionMiddleware(db, models.PermJobList), nomadJobCtrl.GetNomadJob)
				nomadJobs.GET("/:id/allocations", middleware.PermissionMiddleware(db, models.PermJobList), nomadJobCtrl.GetNomadJobAllocations)
				nomadJobs.POST("/sync", middleware.PermissionMiddleware(db, models.PermJobCreate), nomadJobCtrl.SyncNomadJobsToDB)
				nomadJobs.POST("/:id/stop", middleware.PermissionMiddleware(db, models.PermJobStop), nomadJobCtrl.StopNomadJob)
				nomadJobs.POST("/:id/purge", middleware.PermissionMiddleware(db, models.PermJobDelete), nomadJobCtrl.PurgeNomadJob)
				nomadJobs.PUT("/:id/description", middleware.PermissionMiddleware(db, models.PermJobUpdate), nomadJobCtrl.UpdateJobDescription)
			}

			// Port forwarding management
			ports := protected.Group("/ports")
			{

				// Batch operations
				ports.POST("/batch/delete", middleware.PermissionMiddleware(db, models.PermPortDelete), portCtrl.BatchDelete)
				ports.POST("/batch/status", middleware.PermissionMiddleware(db, models.PermPortCreate), portCtrl.BatchUpdateStatus)
				ports.GET("", middleware.PermissionMiddleware(db, models.PermPortList), portCtrl.List)
				ports.GET("/:id", middleware.PermissionMiddleware(db, models.PermPortList), portCtrl.Get)
				ports.POST("", middleware.PermissionMiddleware(db, models.PermPortCreate), portCtrl.Create)
				ports.PUT("/:id", middleware.PermissionMiddleware(db, models.PermPortCreate), portCtrl.Update)
				ports.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermPortDelete), portCtrl.Delete)
				ports.GET("/check", middleware.PermissionMiddleware(db, models.PermPortList), portCtrl.CheckPort)
				ports.GET("/available", middleware.PermissionMiddleware(db, models.PermPortList), portCtrl.GetAvailablePort)
				ports.POST("/sync", middleware.PermissionMiddleware(db, models.PermPortCreate), portCtrl.SyncAll)
			}

			// Consul service discovery
			if consulCtrl != nil {
				services := protected.Group("/services")
				{
					services.GET("", middleware.PermissionMiddleware(db, models.PermServiceList), consulCtrl.ListServices)
					services.GET("/:service_name", middleware.PermissionMiddleware(db, models.PermServiceList), consulCtrl.GetService)
					services.GET("/:service_name/health", middleware.PermissionMiddleware(db, models.PermServiceList), consulCtrl.GetServiceHealth)
					services.GET("/agent/info", middleware.PermissionMiddleware(db, models.PermServiceList), consulCtrl.GetAgentInfo)
				}

				// Consul KV store
				kv := protected.Group("/kv")
				{
					kv.GET("", middleware.PermissionMiddleware(db, models.PermServiceList), consulCtrl.ListKV)
					kv.GET("/:key", middleware.PermissionMiddleware(db, models.PermServiceList), consulCtrl.GetKV)
					kv.POST("", middleware.PermissionMiddleware(db, models.PermServiceUpdate), consulCtrl.PutKV)
					kv.DELETE("/:key", middleware.PermissionMiddleware(db, models.PermServiceUpdate), consulCtrl.DeleteKV)
				}
			}

			// Alert management
			alerts := protected.Group("/alerts")
			{
				alerts.GET("/rules", middleware.PermissionMiddleware(db, models.PermAlertList), alertCtrl.ListRules)
				alerts.GET("/rules/:id", middleware.PermissionMiddleware(db, models.PermAlertList), alertCtrl.GetRule)
				alerts.POST("/rules", middleware.PermissionMiddleware(db, models.PermAlertCreate), alertCtrl.CreateRule)
				alerts.PUT("/rules/:id", middleware.PermissionMiddleware(db, models.PermAlertUpdate), alertCtrl.UpdateRule)
				alerts.DELETE("/rules/:id", middleware.PermissionMiddleware(db, models.PermAlertDelete), alertCtrl.DeleteRule)
				alerts.POST("/rules/:id/enable", middleware.PermissionMiddleware(db, models.PermAlertUpdate), alertCtrl.EnableRule)
				alerts.POST("/rules/:id/disable", middleware.PermissionMiddleware(db, models.PermAlertUpdate), alertCtrl.DisableRule)
				alerts.GET("/history", middleware.PermissionMiddleware(db, models.PermAlertList), alertCtrl.ListHistory)
				alerts.POST("/history/:id/resolve", middleware.PermissionMiddleware(db, models.PermAlertResolve), alertCtrl.ResolveAlert)
				alerts.POST("/check", middleware.PermissionMiddleware(db, models.PermAlertCreate), alertCtrl.CheckAlerts)
			}

			// Network management
			nets := protected.Group("/networks")
			{
				nets.GET("", middleware.PermissionMiddleware(db, models.PermNetworkList), networkCtrl.List)
				nets.GET("/:id", middleware.PermissionMiddleware(db, models.PermNetworkList), networkCtrl.Get)
				nets.POST("", middleware.PermissionMiddleware(db, models.PermNetworkCreate), networkCtrl.Create)
				nets.DELETE("/:id", middleware.PermissionMiddleware(db, models.PermNetworkDelete), networkCtrl.Delete)
				nets.PUT("/:id", middleware.PermissionMiddleware(db, models.PermNetworkCreate), networkCtrl.Update)
				nets.POST("/sync", middleware.PermissionMiddleware(db, models.PermNetworkCreate), networkCtrl.Sync)
			}
		}
	}

	// Start scheduling checker (checks every 30s for VMs in "scheduling" status)
	if nomadService != nil {
		vmService := service.NewVMService(db, nomadService)
		go startSchedulingChecker(vmService)
	}

	// Start local VM sync (syncs local libvirt VMs every 5s)
	go startLocalVMSync(db, agentCli)

	// Start server
	addr := fmt.Sprintf(":%d", config.C.Server.Port)
	log.Printf("Starting CloudManager API server on %s", addr)
	log.Printf("  API: http://localhost%s/api/v1", addr)
	log.Printf("  Health: http://localhost%s/health", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// initDB initializes the database connection
func initDB() (*gorm.DB, error) {
	var logLevel logger.LogLevel
	switch config.C.Server.Mode {
	case "release":
		logLevel = logger.Silent
	default:
		logLevel = logger.Info
	}

	db, err := gorm.Open(mysql.Open(config.C.Database.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get database instance: %w", err)
	}

	// Connection pool settings
	sqlDB.SetMaxIdleConns(config.C.Database.MaxIdleConns)
	sqlDB.SetMaxOpenConns(config.C.Database.MaxOpenConns)

	// Test connection
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	log.Println("Database connected successfully")
	return db, nil
}

// startSchedulingChecker runs a periodic check for VMs in "scheduling" status
func startSchedulingChecker(vmService *service.VMService) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	log.Println("VM scheduling checker started (every 30s)")
	for range ticker.C {
		if err := vmService.CheckSchedulingVMs(); err != nil {
			log.Printf("Error checking scheduling VMs: %v", err)
		}
	}
}

// startLocalVMSync periodically syncs local libvirt VMs into the database every 5s
func startLocalVMSync(db *gorm.DB, agentCli *service.AgentClient) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	// Determine local node name from config
	localNodeName := ""
	if config.C != nil && config.C.Libvirt.NodeName != "" {
		localNodeName = config.C.Libvirt.NodeName
	}
	if localNodeName == "" {
		hostname, _ := os.Hostname()
		if hostname == "" {
			hostname = "localhost"
		}
		localNodeName = hostname
	}

	log.Printf("Local VM sync started (every 5s, node=%s)", localNodeName)
	for range ticker.C {
		syncLocalVMs(db, localNodeName, agentCli)
	}
}

// syncLocalVMs queries local libvirt and updates the database
func syncLocalVMs(db *gorm.DB, nodeName string, agentCli *service.AgentClient) {
	// Use virsh to list VMs
	cmd := exec.Command("virsh", "list", "--all", "--name")
	output, err := cmd.Output()
	if err != nil {
		return // silently skip if virsh not available
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	synced := 0
	updated := 0

	for _, line := range lines {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}


		// Get MAC address from virsh dumpxml
		var macAddr, ipAddr string
		xmlCmd := exec.Command("virsh", "dumpxml", name, "--inactive")
		xmlOutput, err := xmlCmd.Output()
		if err == nil {
			xmlStr := string(xmlOutput)
			// Extract MAC address
			if idx := strings.Index(xmlStr, "mac address="); idx != -1 {
				sub := xmlStr[idx+13:]
				if end := strings.Index(sub, "'"); end != -1 {
					macAddr = strings.ToLower(sub[:end])
				}
			}
		}

		// Try to get IP from ARP table
		if macAddr != "" {
			arpCmd := exec.Command("bash", "-c", fmt.Sprintf("arp -an | grep -i '%s' | head -1 | awk '{print $2}' | tr -d '()'", macAddr))
			arpOutput, err := arpCmd.Output()
			if err == nil {
				ipAddr = strings.TrimSpace(string(arpOutput))
			}
		}


		// Update or skip - only update existing VMs managed by cloud-manager
		synced++
		var existing models.VM
		result := db.Where("libvirt_name = ? AND status != ? AND deleted_at IS NULL",
			name, models.VMStatusPendingDelete).First(&existing)

		if result.Error == nil {
			updates := map[string]interface{}{
				"node_name": nodeName,
			}
			ipChanged := ipAddr != "" && existing.IPAddress != "" && ipAddr != existing.IPAddress
			if ipAddr != "" {
				updates["ip_address"] = ipAddr
			}
			// Don't override status - status is managed by user actions (start/stop/force-stop)
			if err := db.Model(&existing).Updates(updates).Error; err != nil {
				continue
			}
			updated++

			// IP 变化时同步关联的端口映射规则
			if ipChanged && existing.ID > 0 {
				oldIP := existing.IPAddress
				newIP := ipAddr
				go func(vmID uint, old, newIPStr string) {
					portSvc := service.NewPortForwardService(db, agentCli)
					portSvc.SyncByVMID(vmID, old, newIPStr)
				}(existing.ID, oldIP, newIP)
			}
		}
	}

	if synced > 0 {
		log.Printf("Local sync from %s: synced=%d updated=%d", nodeName, synced, updated)
	}
}
