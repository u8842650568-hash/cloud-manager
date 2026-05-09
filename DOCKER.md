# Docker 部署指南

## 快速开始

### 方式一：使用外部 MySQL/Redis（开发环境）

适用于已有外部数据库的场景：

```bash
# 启动服务
docker-compose up -d

# 查看日志
docker-compose logs -f

# 停止服务
docker-compose down
```

### 方式二：完整部署（生产环境）⭐

```bash
# 启动所有服务
docker-compose -f docker-compose.prod.yml up -d --build

# 查看日志
docker-compose -f docker-compose.prod.yml logs -f

# 查看服务状态
docker-compose -f docker-compose.prod.yml ps

# 停止服务
docker-compose -f docker-compose.prod.yml down
```

## 访问地址（生产环境）

| 服务 | 地址 | 说明 |
|------|------|------|
| 前端 | http://localhost:17003 | Vue 应用 |
| 后端 API | http://localhost:17002 | Go API |
| MySQL | localhost:17000 | 数据库 |
| Redis | localhost:17001 | 缓存 |
| phpMyAdmin | http://localhost:17004 | 数据库管理工具 |

## 端口映射说明

为避免端口冲突，生产环境使用以下端口映射：

| 服务 | 容器端口 | 主机端口 | 说明 |
|------|---------|---------|------|
| MySQL | 3306 | 17000 | 数据库 |
| Redis | 6379 | 17001 | 缓存 |
| Backend | 8080 | 17002 | 后端 API |
| Frontend | 80 | 17003 | 前端页面 |
| phpMyAdmin | 80 | 17004 | 数据库管理 |

## 默认账号

### CloudManager
- 用户名：admin
- 密码：admin123

### MySQL
- 用户名：root
- 密码：<your-mysql-password>
- 数据库：cloud_manager

### Redis
- 密码：<your-redis-password>

## 服务架构

```
┌─────────────────────────────────────────────┐
│            CloudManager Platform              │
├─────────────────────────────────────────────┤
│                                              │
│  ┌────────────┐      ┌──────────────────┐  │
│  │  Frontend   │      │    Backend       │  │
│  │  Nginx+Vue  │──────│    Go+Gin        │  │
│  │  :17003/80  │      │    :17002/8080   │  │
│  └────────────┘      └────────┬─────────┘  │
│                               │              │
│                ┌──────────────┴──────────┐ │
│                ↓                         ↓ │
│         ┌─────────────┐         ┌──────────┐ │
│         │   MySQL     │         │  Redis   │ │
│         │ :17000/3306 │         │:17001/6379│ │
│         └─────────────┘         └──────────┘ │
│                                              │
└─────────────────────────────────────────────┘
```

## 常用命令

### 构建和启动

```bash
# 构建镜像
docker-compose -f docker-compose.prod.yml build

# 启动服务
docker-compose -f docker-compose.prod.yml up -d

# 重新构建并启动
docker-compose -f docker-compose.prod.yml up -d --build
```

### 日志查看

```bash
# 查看所有日志
docker-compose -f docker-compose.prod.yml logs -f

# 查看特定服务日志
docker-compose -f docker-compose.prod.yml logs -f backend
docker-compose -f docker-compose.prod.yml logs -f frontend
docker-compose -f docker-compose.prod.yml logs -f mysql
```

### 容器管理

```bash
# 进入后端容器
docker-compose -f docker-compose.prod.yml exec backend sh

# 进入 MySQL
docker-compose -f docker-compose.prod.yml exec mysql mysql -uroot -p

# 查看 MySQL 日志
docker-compose -f docker-compose.prod.yml exec mysql tailf /var/log/mysql/error.log
```

### 数据管理

```bash
# 备份 MySQL 数据
docker-compose -f docker-compose.prod.yml exec mysql mysqldump -uroot -p'<your-mysql-password>' cloud_manager > backup.sql

# 恢复 MySQL 数据
docker-compose -f docker-compose.prod.yml exec -T mysql mysql -uroot -p'<your-mysql-password>' cloud_manager < backup.sql

# 查看 Docker 卷
docker volume ls

# 清理数据（⚠️ 危险操作）
docker-compose -f docker-compose.prod.yml down -v
```

## 健康检查

所有服务都配置了健康检查：

```bash
# 查看健康状态
docker-compose -f docker-compose.prod.yml ps

# 手动检查后端健康
curl http://localhost:17002/health

# 手动检查前端
curl http://localhost:17003/
```

## 故障排查

### 后端无法启动

1. 检查日志：
```bash
docker-compose -f docker-compose.prod.yml logs backend
```

2. 检查配置：
```bash
docker-compose -f docker-compose.prod.yml exec backend cat config/settings.yml
```

3. 检查数据库连接：
```bash
docker-compose -f docker-compose.prod.yml exec backend wget -O- http://mysql:3306
```

### 前端 404 错误

1. 检查 nginx 配置：
```bash
docker-compose -f docker-compose.prod.yml exec frontend cat /etc/nginx/nginx.conf
```

2. 检查后端连接：
```bash
docker-compose -f docker-compose.prod.yml logs frontend
```

### MySQL 连接失败

1. 检查 MySQL 状态：
```bash
docker-compose -f docker-compose.prod.yml logs mysql
docker-compose -f docker-compose.prod.yml ps mysql
```

2. 进入 MySQL 容器测试：
```bash
docker-compose -f docker-compose.prod.yml exec mysql mysql -uroot -p
```

## 更新部署

```bash
# 1. 拉取最新代码
git pull

# 2. 重新构建并启动
docker-compose -f docker-compose.prod.yml up -d --build

# 3. 查看启动状态
docker-compose -f docker-compose.prod.yml ps
```

## 首次登录

1. 访问 http://localhost:17003
2. 使用默认账号登录：
   - 用户名：admin
   - 密码：admin123
3. 登录后请立即修改密码！
