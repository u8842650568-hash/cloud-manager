# CloudManager 开发指南

## 开发环境启动

### 快速启动

```bash
# 运行开发环境准备脚本
bash scripts/dev.sh
```

脚本会自动：
1. 运行安全检查
2. 启动 Docker 服务（MySQL、Redis）
3. 检查依赖
4. 给出启动命令

### 手动启动

#### 1. 启动 Docker 服务

```bash
# 启动 MySQL 和 Redis
docker-compose up -d mysql redis

# 启动包含管理工具
docker-compose --profile tools up -d

# 查看日志
docker-compose logs -f mysql
```

#### 2. 启动后端

```bash
cd backend
go run main.go
```

#### 3. 启动前端

```bash
cd frontend
npm run dev
```

## 安全注意事项

### 在生产集群上开发

这是一个运行生产业务的服务器集群，操作时请注意：

1. **端口检查** - 使用非标准端口避免冲突：
   - API: 8080
   - MySQL: 13306 (Docker 映射)
   - Redis: 16379 (Docker 映射)
   - phpMyAdmin: 18080

2. **虚拟机操作** - libvirt 操作会影响现有 VM，务必：
   - 在测试虚拟机上验证
   - 使用项目空间隔离资源
   - 操作前确认 VM 名称/UUID

3. **资源限制** - Docker 容器已限制资源：
   - MySQL: 最大 1 CPU, 1GB RAM
   - Redis: 最大 0.5 CPU, 512MB RAM

4. **防火墙规则** - 添加端口转发时注意不要影响现有规则

### 配置安全

**重要**: 生产环境部署前必须修改：

```yaml
# config/settings.yml
jwt:
  secret: "修改为随机强密码"  # 当前是示例值
```

数据库密码已在 docker-compose.yml 中设置，使用独立的 cloudmanager 用户。

## 开发工具

### 数据库管理

```bash
# phpMyAdmin (需要 --profile tools 启动)
# http://localhost:18080
# 用户: cloudmanager / cloudmanager123

# 命令行连接
docker exec -it cloudmanager-mysql mysql -ucloudmanager -pcloudmanager123 cloudmanager
```

### Redis 管理

```bash
# Redis Commander (需要 --profile tools 启动)
# http://localhost:18081

# 命令行连接
docker exec -it cloudmanager-redis redis-cli -a cloudmanager_redis_123
```

## API 开发

### 请求格式

所有 API 请求返回统一格式：

```json
{
  "code": 200,
  "message": "success",
  "data": { ... }
}
```

### 认证

使用 JWT Bearer Token：

```bash
curl -H "Authorization: Bearer <token>" http://localhost:8080/api/v1/projects
```

### 权限

权限格式: `module:resource:operation`

- `vm:list:read` - 查看虚拟机列表
- `vm:create:write` - 创建虚拟机
- `*:*:*` - 超级管理员

## 前端开发

### 目录结构

```
src/
├── api/cloud/      # API 请求方法
├── views/cloud/    # 页面组件
├── router/         # 路由配置
├── store/          # Vuex 状态管理
└── utils/          # 工具函数
```

### 添加新页面

1. 在 `src/views/cloud/` 创建组件
2. 在 `src/router/modules/cloud.js` 添加路由
3. 在 `src/api/cloud/` 添加 API 方法

## 后端开发

### 目录结构

```
app/cloud/
├── apis/      # HTTP 处理器
├── models/    # 数据模型
├── router/    # 路由定义
├── service/   # 业务逻辑
└── dto/       # 请求/响应结构
```

### 添加新 API

1. 在 `models/` 定义模型
2. 在 `service/` 实现业务逻辑
3. 在 `apis/` 创建处理器
4. 在 `router/` 注册路由

## 数据库迁移

```bash
# 运行初始化脚本
cd backend
go run scripts/init_data.go
```

## 常见问题

### 端口冲突

如果端口被占用，修改 `docker-compose.yml` 和 `config/settings.yml` 中的端口配置。

### 数据库连接失败

1. 检查 Docker 容器是否运行： `docker-compose ps`
2. 检查端口是否正确： `docker-compose logs mysql`
3. 验证密码： `docker exec -it cloudmanager-mysql mysql -ucloudmanager -p`

### virsh 权限问题

确保当前用户在 libvirt 组中：

```bash
sudo usermod -a -G libvirt $(whoami)
# 需要重新登录生效
```

## 测试

### 后端测试

```bash
cd backend
go test ./...
```

### 前端测试

```bash
cd frontend
npm run test
```
