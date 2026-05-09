package models

import (
	"gorm.io/gorm"
)

// AllModels returns all model instances for auto-migration
var AllModels = []interface{}{
	// User & RBAC
	&User{},
	&Role{},
	&Permission{},
	&Project{},

	// Flavor (VM specs)
	&Flavor{},

	// Resources
	&VM{},
	&VMSnapshot{},
	&VMDisk{},
	&VMTemplate{},
	&Image{},
	// Job and JobAllocation are migrated manually to avoid column type issues
	// &Job{},
	// &JobAllocation{},
	&PortForward{},
		// Network
		&Network{},

	// Monitoring & Notification
	&AlertRule{},
	&AlertHistory{},
	&NotificationChannel{},

	// Audit
	&AuditLog{},

	// Nomad job descriptions
	&NomadJobDescription{},
}

// AutoMigrate runs auto migration for all models
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(AllModels...)
}

// InitJobTables creates job tables with correct schema
func InitJobTables(db *gorm.DB) error {
	// Use CREATE TABLE IF NOT EXISTS to preserve existing data
	db.Exec(`
		CREATE TABLE IF NOT EXISTS cloud_jobs (
			id bigint unsigned NOT NULL AUTO_INCREMENT,
			created_at datetime(3) DEFAULT NULL,
			updated_at datetime(3) DEFAULT NULL,
			deleted_at datetime(3) DEFAULT NULL,
			name varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
			nomad_job_id varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
			project_id bigint unsigned NOT NULL,
			creator_id bigint unsigned NOT NULL,
			type varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
			priority bigint DEFAULT '50',
			datacenters json DEFAULT NULL,
			task_groups json DEFAULT NULL,
			job_config json DEFAULT NULL,
			status varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
			nomad_status varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
			deployed_nodes json DEFAULT NULL,
			description varchar(512) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
			tags json DEFAULT NULL,
			PRIMARY KEY (id),
			UNIQUE KEY idx_cloud_jobs_job_id (nomad_job_id),
			KEY idx_cloud_jobs_project_id (project_id),
			KEY idx_cloud_jobs_creator_id (creator_id),
			KEY idx_cloud_jobs_status (status),
			KEY idx_cloud_jobs_nomad_status (nomad_status),
			KEY idx_cloud_jobs_deleted_at (deleted_at),
			KEY idx_cloud_jobs_name (name),
			CONSTRAINT fk_cloud_projects_jobs FOREIGN KEY (project_id) REFERENCES cloud_projects (id),
			CONSTRAINT fk_cloud_users_created_jobs FOREIGN KEY (creator_id) REFERENCES cloud_users (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`)

	// Create cloud_job_allocations table if not exists
	db.Exec(`
		CREATE TABLE IF NOT EXISTS cloud_job_allocations (
			id bigint unsigned NOT NULL AUTO_INCREMENT,
			created_at datetime(3) DEFAULT NULL,
			updated_at datetime(3) DEFAULT NULL,
			deleted_at datetime(3) DEFAULT NULL,
			job_id bigint unsigned NOT NULL,
			alloc_id varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
			task_name varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
			node_id varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
			node_name varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
			status varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
			healthy tinyint(1) DEFAULT '0',
			ip_addresses json DEFAULT NULL,
			ports json DEFAULT NULL,
			PRIMARY KEY (id),
			UNIQUE KEY idx_cloud_job_allocations_alloc_id (alloc_id),
			KEY idx_cloud_job_allocations_job_id (job_id),
			KEY idx_cloud_job_allocations_deleted_at (deleted_at),
			CONSTRAINT fk_cloud_jobs_allocations FOREIGN KEY (job_id) REFERENCES cloud_jobs (id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
	`)

	return nil
}
