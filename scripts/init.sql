-- CloudManager Database Initialization Script
-- This script runs automatically when MySQL container starts first time

-- Create database if not exists
CREATE DATABASE IF NOT EXISTS cloudmanager CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- Create user and grant privileges
CREATE USER IF NOT EXISTS 'cloudmanager'@'%' IDENTIFIED BY 'cloudmanager123';
GRANT ALL PRIVILEGES ON cloudmanager.* TO 'cloudmanager'@'%';
FLUSH PRIVILEGES;

USE cloudmanager;

-- Note: Tables will be created by GORM AutoMigrate
-- This script just ensures database and user exist
