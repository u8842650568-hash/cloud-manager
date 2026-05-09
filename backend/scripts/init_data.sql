-- ==========================================
-- CloudManager 初始化数据 SQL
-- ==========================================
-- 数据库: cloud_manager
-- 字符集: utf8mb4
-- 说明: 包含角色、权限、管理员用户等初始数据
-- ==========================================

-- 禁用外键检查
SET FOREIGN_KEY_CHECKS = 0;

-- ==========================================
-- 1. 角色数据 (cloud_roles)
-- ==========================================
INSERT INTO `cloud_roles` (`id`, `name`, `display_name`, `description`, `status`) VALUES
(1, 'admin', '超级管理员', '拥有所有权限', 'active'),
(2, 'operator', '运维人员', '运维操作权限', 'active'),
(3, 'viewer', '查看人员', '只读权限', 'active');

-- ==========================================
-- 2. 权限数据 (cloud_permissions)
-- ==========================================
INSERT INTO `cloud_permissions` (`code`, `module`, `resource`, `operation`, `description`) VALUES
-- 用户管理
('user:list:read', 'user', 'list', 'read', '查看用户列表'),
('user:create:write', 'user', 'create', 'write', '创建用户'),
('user:update:write', 'user', 'update', 'write', '更新用户'),
('user:delete:write', 'user', 'delete', 'write', '删除用户'),
('user:resetpwd:write', 'user', 'resetpwd', 'write', '重置用户密码'),
-- 角色管理
('role:list:read', 'role', 'list', 'read', '查看角色列表'),
('role:create:write', 'role', 'create', 'write', '创建角色'),
('role:update:write', 'role', 'update', 'write', '更新角色'),
('role:delete:write', 'role', 'delete', 'write', '删除角色'),
('role:assign:write', 'role', 'assign', 'write', '分配角色权限'),
-- 项目管理
('project:list:read', 'project', 'list', 'read', '查看项目列表'),
('project:create:write', 'project', 'create', 'write', '创建项目'),
('project:update:write', 'project', 'update', 'write', '更新项目'),
('project:delete:write', 'project', 'delete', 'write', '删除项目'),
-- 虚拟机管理
('vm:list:read', 'vm', 'list', 'read', '查看VM列表'),
('vm:create:write', 'vm', 'create', 'write', '创建VM'),
('vm:update:write', 'vm', 'update', 'write', '更新VM'),
('vm:delete:write', 'vm', 'delete', 'write', '删除VM'),
('vm:start:write', 'vm', 'start', 'write', '启动VM'),
('vm:stop:write', 'vm', 'stop', 'write', '停止VM'),
('vm:restart:write', 'vm', 'restart', 'write', '重启VM'),
('vm:console:read', 'vm', 'console', 'read', 'VM控制台'),
('vm:snapshot:write', 'vm', 'snapshot', 'write', 'VM快照管理'),
-- 作业管理
('job:list:read', 'job', 'list', 'read', '查看Job列表'),
('job:create:write', 'job', 'create', 'write', '创建Job'),
('job:update:write', 'job', 'update', 'write', '更新Job'),
('job:delete:write', 'job', 'delete', 'write', '删除Job'),
('job:start:write', 'job', 'start', 'write', '启动Job'),
('job:stop:write', 'job', 'stop', 'write', '停止Job'),
('job:logs:read', 'job', 'logs', 'read', '查看Job日志'),
('job:exec:read', 'job', 'exec', 'read', 'Job容器终端'),
-- 告警管理
('alert:list:read', 'alert', 'list', 'read', '查看告警规则'),
('alert:create:write', 'alert', 'create', 'write', '创建告警规则'),
('alert:update:write', 'alert', 'update', 'write', '更新告警规则'),
('alert:delete:write', 'alert', 'delete', 'write', '删除告警规则'),
('alert:resolve:write', 'alert', 'resolve', 'write', '解决告警'),
-- 模板管理
('template:list:read', 'template', 'list', 'read', '查看模板列表'),
('template:create:write', 'template', 'create', 'write', '创建模板'),
('template:update:write', 'template', 'update', 'write', '更新模板'),
('template:delete:write', 'template', 'delete', 'write', '删除模板'),
-- 审计日志
('audit:list:read', 'audit', 'list', 'read', '查看审计日志'),
-- 集群管理
('cluster:list:read', 'cluster', 'list', 'read', '查看集群信息'),
('cluster:node:read', 'cluster', 'node', 'read', '查看节点信息'),
-- 端口转发
('port:list:read', 'port', 'list', 'read', '查看端口转发'),
('port:create:write', 'port', 'create', 'write', '创建端口转发'),
('port:delete:write', 'port', 'delete', 'write', '删除端口转发'),
-- 服务发现
('service:list:read', 'service', 'list', 'read', '查看服务列表'),
('service:update:write', 'service', 'update', 'write', '更新服务');

-- ==========================================
-- 3. 角色权限关联 (role_permissions)
-- ==========================================
-- 超级管理员 (role_id=1) 拥有所有权限
INSERT INTO `role_permissions` (`role_id`, `permission_id`)
SELECT 1, `id` FROM `cloud_permissions`;

-- 运维人员 (role_id=2) 拥有操作权限 (排除用户、角色、审计相关)
INSERT INTO `role_permissions` (`role_id`, `permission_id`)
SELECT 2, `id` FROM `cloud_permissions`
WHERE `module` IN ('project', 'vm', 'job', 'alert', 'template', 'cluster', 'port', 'service');

-- 查看人员 (role_id=3) 只有只读权限
INSERT INTO `role_permissions` (`role_id`, `permission_id`)
SELECT 3, `id` FROM `cloud_permissions`
WHERE `operation` = 'read';

-- ==========================================
-- 4. 管理员用户 (cloud_users)
-- ==========================================
-- 用户名: admin
-- 密码: admin123 (生产环境请立即修改)
INSERT INTO `cloud_users` (`username`, `email`, `password`, `nickname`, `status`) VALUES
('admin', 'admin@cloud-manager.local', '$2a$10$tc1q7tg5ZC3SdFEZOarnFOkJaKU6eYEE8LTTVPKS6p1ONHLwP5u.u', '系统管理员', 'active');

-- ==========================================
-- 5. 用户角色关联 (user_roles)
-- ==========================================
-- 将 admin 用户关联到超级管理员角色
INSERT INTO `user_roles` (`user_id`, `role_id`)
SELECT `id`, 1 FROM `cloud_users` WHERE `username` = 'admin';

-- 恢复外键检查
SET FOREIGN_KEY_CHECKS = 1;

-- ==========================================
-- 初始化完成
-- ==========================================
-- 默认账号:
--   用户名: admin
--   密码:   admin123
--
-- 安全提醒: 请在生产环境首次登录后立即修改默认密码！
-- ==========================================
