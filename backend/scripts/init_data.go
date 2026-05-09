package main

import (
	"fmt"
	"log"

	"bdc/cloud-manager/app/cloud/models"
	"bdc/cloud-manager/config"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	// Load configuration
	config.MustLoad("../../config/settings.yml")

	// Connect to database
	db, err := gorm.Open(mysql.Open(config.C.Database.DSN()), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Failed to get database instance: %v", err)
	}
	defer sqlDB.Close()

	// Auto migrate
	if err := models.AutoMigrate(db); err != nil {
		log.Fatalf("Failed to migrate: %v", err)
	}

	// Initialize default data
	if err := initPermissions(db); err != nil {
		log.Fatalf("Failed to init permissions: %v", err)
	}

	if err := initDefaultRoles(db); err != nil {
		log.Fatalf("Failed to init roles: %v", err)
	}

	if err := initDefaultAdmin(db); err != nil {
		log.Fatalf("Failed to init admin: %v", err)
	}

	fmt.Println("Database initialization completed successfully!")
}

func initPermissions(db *gorm.DB) error {
	log.Println("Initializing permissions...")

	for _, code := range models.AllPermissions {
		var perm models.Permission
		if err := db.Where("code = ?", code).First(&perm).Error; err == gorm.ErrRecordNotFound {
			// Parse permission code: module:resource:operation
			var module, resource, operation string
			fmt.Sscanf(code, "%[^:]:%[^:]:%s", &module, &resource, &operation)

			perm = models.Permission{
				Code:      code,
				Module:    module,
				Resource:  resource,
				Operation: operation,
			}
			if err := db.Create(&perm).Error; err != nil {
				return fmt.Errorf("failed to create permission %s: %w", code, err)
			}
			log.Printf("Created permission: %s", code)
		}
	}

	return nil
}

func initDefaultRoles(db *gorm.DB) error {
	log.Println("Initializing default roles...")

	// Admin role - all permissions
	var adminRole models.Role
	if err := db.Where("name = ?", "admin").First(&adminRole).Error; err == gorm.ErrRecordNotFound {
		var allPerms []models.Permission
		if err := db.Find(&allPerms).Error; err != nil {
			return err
		}

		adminRole = models.Role{
			Name:        "admin",
			DisplayName: "超级管理员",
			Description: "拥有所有权限",
			Status:      models.RoleStatusActive,
		}
		if err := db.Create(&adminRole).Error; err != nil {
			return err
		}

		if err := db.Model(&adminRole).Association("Permissions").Append(allPerms); err != nil {
			return err
		}
		log.Printf("Created role: admin")
	}

	// Operator role - basic operational permissions
	var operator models.Role
	if err := db.Where("name = ?", "operator").First(&operator).Error; err == gorm.ErrRecordNotFound {
		operator = models.Role{
			Name:        "operator",
			DisplayName: "运维人员",
			Description: "常规运维操作权限",
			Status:      models.RoleStatusActive,
		}

		// Get operation permissions (read/write for VM, Job, etc.)
		permCodes := []string{
			models.PermProjectList,
			models.PermVMList, models.PermVMCreate, models.PermVMUpdate, models.PermVMStart, models.PermVMStop, models.PermVMRestart, models.PermVMConsole,
			models.PermJobList, models.PermJobCreate, models.PermJobUpdate, models.PermJobStart, models.PermJobStop, models.PermJobLogs, models.PermJobExec,
			models.PermTemplateList,
			models.PermClusterList, models.PermClusterNode,
			models.PermPortList, models.PermPortCreate, models.PermPortDelete,
			models.PermAlertList,
			models.PermNotificationList,
			models.PermAuditLogList,
		}

		var perms []models.Permission
		if err := db.Where("code IN ?", permCodes).Find(&perms).Error; err != nil {
			return err
		}

		if err := db.Create(&operator).Error; err != nil {
			return err
		}

		if err := db.Model(&operator).Association("Permissions").Append(perms); err != nil {
			return err
		}
		log.Printf("Created role: operator")
	}

	// Viewer role - read-only
	var viewer models.Role
	if err := db.Where("name = ?", "viewer").First(&viewer).Error; err == gorm.ErrRecordNotFound {
		viewer = models.Role{
			Name:        "viewer",
			DisplayName: "查看者",
			Description: "只读权限",
			Status:      models.RoleStatusActive,
		}

		// Get all read permissions
		var perms []models.Permission
		if err := db.Where("operation = ?", "read").Find(&perms).Error; err != nil {
			return err
		}

		if err := db.Create(&viewer).Error; err != nil {
			return err
		}

		if err := db.Model(&viewer).Association("Permissions").Append(perms); err != nil {
			return err
		}
		log.Printf("Created role: viewer")
	}

	return nil
}

func initDefaultAdmin(db *gorm.DB) error {
	log.Println("Initializing default admin user...")

	// Check if admin exists
	var admin models.User
	if err := db.Where("username = ?", "admin").First(&admin).Error; err == gorm.ErrRecordNotFound {
		// Create default admin (password: admin123 - should be changed on first login)
		admin = models.User{
			Username: "admin",
			Email:    "admin@cloud-manager.local",
			Password: "$2a$10$tc1q7tg5ZC3SdFEZOarnFOkJaKU6eYEE8LTTVPKS6p1ONHLwP5u.u", // admin123
			Nickname: "系统管理员",
			Status:   models.UserStatusActive,
		}

		if err := db.Create(&admin).Error; err != nil {
			return fmt.Errorf("failed to create admin user: %w", err)
		}

		// Assign admin role
		var adminRole models.Role
		if err := db.Where("name = ?", "admin").First(&adminRole).Error; err != nil {
			return err
		}

		if err := db.Model(&admin).Association("Roles").Append(&adminRole); err != nil {
			return err
		}

		log.Printf("Created admin user (username: admin, password: admin123)")
	}

	return nil
}
