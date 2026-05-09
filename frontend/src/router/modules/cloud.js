// CloudManager module routes
export default [
  // Project Space
  {
    path: 'cloud/projects',
    name: 'ProjectList',
    component: () => import('@/views/cloud/Project/List.vue'),
    meta: { title: '项目空间', requiresAuth: true, permission: 'project:list:read' }
  },
  {
    path: 'cloud/projects/create',
    name: 'ProjectCreate',
    component: () => import('@/views/cloud/Project/Create.vue'),
    meta: { title: '创建项目', requiresAuth: true, permission: 'project:create:write' }
  },
  {
    path: 'cloud/projects/:id',
    name: 'ProjectDetail',
    component: () => import('@/views/cloud/Project/Detail.vue'),
    meta: { title: '项目详情', requiresAuth: true, permission: 'project:list:read' }
  },

  // Cluster Management
  {
    path: 'cloud/cluster',
    name: 'ClusterOverview',
    component: () => import('@/views/cloud/Cluster/Overview.vue'),
    meta: { title: '集群概览', requiresAuth: true, permission: 'cluster:list:read' }
  },
  {
    path: 'cloud/cluster/nodes',
    name: 'NodeList',
    component: () => import('@/views/cloud/Cluster/NodeList.vue'),
    meta: { title: '节点列表', requiresAuth: true, permission: 'node:read:read' }
  },

  // Virtual Machine Management
  {
    path: 'cloud/vms',
    name: 'VMList',
    component: () => import('@/views/cloud/VM/List.vue'),
    meta: { title: '虚拟机', requiresAuth: true, permission: 'vm:list:read' }
  },
  {
    path: 'cloud/vms/recycle-bin',
    name: 'VMRecycleBin',
    component: () => import('@/views/cloud/VM/RecycleBin.vue'),
    meta: { title: '回收站', requiresAuth: true, permission: 'vm:list:read' }
  },
  {
    path: 'cloud/vms/create',
    name: 'VMCreate',
    component: () => import('@/views/cloud/VM/Create.vue'),
    meta: { title: '创建虚拟机', requiresAuth: true, permission: 'vm:create:write' }
  },
  {
    path: 'cloud/vms/batch-create',
    name: 'VMBatchCreate',
    component: () => import('@/views/cloud/VM/BatchCreate.vue'),
    meta: { title: '批量创建虚拟机', requiresAuth: true, permission: 'vm:create:write' }
  },
  {
    path: 'cloud/vms/:id',
    name: 'VMDetail',
    component: () => import('@/views/cloud/VM/Detail.vue'),
    meta: { title: '虚拟机详情', requiresAuth: true, permission: 'vm:list:read' }
  },
  {
    path: 'cloud/vms/:id/console',
    name: 'VMConsole',
    component: () => import('@/views/cloud/VM/Console.vue'),
    meta: { title: '虚拟机控制台', requiresAuth: true, permission: 'vm:console:read' }
  },

  // Image Management
  {
    path: 'cloud/images',
    name: 'ImageList',
    component: () => import('@/views/cloud/Image/List.vue'),
    meta: { title: '镜像管理', requiresAuth: true, permission: 'image:list:read' }
  },
  {
    path: 'cloud/images/register',
    name: 'ImageRegister',
    component: () => import('@/views/cloud/Image/Register.vue'),
    meta: { title: '注册镜像', requiresAuth: true, permission: 'image:create:write' }
  },

  // Flavor Management
  {
    path: 'cloud/flavors',
    name: 'FlavorList',
    component: () => import('@/views/cloud/Flavor/List.vue'),
    meta: { title: '规格管理', requiresAuth: true, permission: 'flavor:list:read' }
  },

  // Network Management
  {
    path: 'cloud/networks',
    name: 'NetworkList',
    component: () => import('@/views/cloud/Network/List.vue'),
    meta: { title: '网络列表', requiresAuth: true, permission: 'network:list:read' }
  },
  {
    path: 'cloud/networks/create',
    name: 'NetworkCreate',
    component: () => import('@/views/cloud/Network/Create.vue'),
    meta: { title: '创建网络', requiresAuth: true, permission: 'network:create:write' }
  },

  // Disk Management (vm-disk category)
  {
    path: 'cloud/disks',
    name: 'DiskList',
    component: () => import('@/views/cloud/Disk/List.vue'),
    meta: { title: '磁盘列表', requiresAuth: true, permission: 'disk:list:read' }
  },

  // Job Management
  {
    path: 'cloud/jobs',
    name: 'JobList',
    component: () => import('@/views/cloud/Job/List.vue'),
    meta: { title: '作业管理', requiresAuth: true, permission: 'job:list:read' }
  },
  {
    path: 'cloud/nomad-jobs',
    name: 'NomadJobList',
    component: () => import('@/views/cloud/Job/NomadJobList.vue'),
    meta: { title: 'Nomad作业', requiresAuth: true, permission: 'job:list:read' }
  },
  {
    path: 'cloud/jobs/create',
    name: 'JobCreate',
    component: () => import('@/views/cloud/Job/Create.vue'),
    meta: { title: '创建作业', requiresAuth: true, permission: 'job:create:write' }
  },
  {
    path: 'cloud/jobs/:id',
    name: 'JobDetail',
    component: () => import('@/views/cloud/Job/Detail.vue'),
    meta: { title: '作业详情', requiresAuth: true, permission: 'job:list:read' }
  },
  {
    path: 'cloud/jobs/:id/logs',
    name: 'JobLogs',
    component: () => import('@/views/cloud/Job/Logs.vue'),
    meta: { title: '作业日志', requiresAuth: true, permission: 'job:logs:read' }
  },
  {
    path: 'cloud/jobs/:id/exec',
    name: 'JobExec',
    component: () => import('@/views/cloud/Job/Exec.vue'),
    meta: { title: '容器终端', requiresAuth: true, permission: 'job:exec:write' }
  },

  // Port Forwarding
  {
    path: 'cloud/ports',
    name: 'PortForwardList',
    component: () => import('@/views/cloud/Port/List.vue'),
    meta: { title: '端口映射', requiresAuth: true, permission: 'port:list:read' }
  },

  // Monitoring & Alerts
  {
    path: 'cloud/alerts',
    name: 'AlertRuleList',
    component: () => import('@/views/cloud/Alert/List.vue'),
    meta: { title: '告警规则', requiresAuth: true, permission: 'alert:list:read' }
  },
  {
    path: 'cloud/alerts/history',
    name: 'AlertHistory',
    component: () => import('@/views/cloud/Alert/History.vue'),
    meta: { title: '告警历史', requiresAuth: true, permission: 'alert:list:read' }
  },
  {
    path: 'cloud/notifications',
    name: 'NotificationChannelList',
    component: () => import('@/views/cloud/Notification/List.vue'),
    meta: { title: '通知渠道', requiresAuth: true, permission: 'notification:list:read' }
  },

  // Service Discovery
  {
    path: 'cloud/services',
    name: 'ServiceList',
    component: () => import('@/views/cloud/Service/List.vue'),
    meta: { title: '服务发现', requiresAuth: true, permission: 'service:list:read' }
  },

  // User & RBAC
  {
    path: 'cloud/users',
    name: 'UserList',
    component: () => import('@/views/cloud/User/List.vue'),
    meta: { title: '用户管理', requiresAuth: true, permission: 'user:list:read' }
  },
  {
    path: 'cloud/roles',
    name: 'RoleList',
    component: () => import('@/views/cloud/Role/List.vue'),
    meta: { title: '角色管理', requiresAuth: true, permission: 'role:list:read' }
  },

  // Audit Logs
  {
    path: 'cloud/audit',
    name: 'AuditLogList',
    component: () => import('@/views/cloud/Audit/List.vue'),
    meta: { title: '审计日志', requiresAuth: true, permission: 'audit:list:read' }
  }
]
