# CloudManager 部署指南

## 环境要求

### 系统要求
- x86_64 openEuler 24.03
- Nomad 1.5+
- Consul 1.15+
- libvirt with KVM support

### 外部依赖
- MySQL 8.0+
- Redis 6.0+

## 快速部署

### 1. 准备配置

创建 Consul KV 存储的敏感信息:

```bash
# MySQL 密码
consul kv put cloud-manager/db/password "<your-mysql-password>"

# Redis 密码
consul kv put cloud-manager/redis/password "<your-redis-password>"

# JWT 密钥 (随机生成)
consul kv put cloud-manager/jwt/secret $(openssl rand -base64 32)
```

### 2. 部署到 Nomad

```bash
# 部署服务
nomad job run deploy/cloud-manager.nomad

# 查看状态
nomad job status cloud-manager

# 查看日志
nomad job logs -f cloud-manager
```

### 3. 验证部署

```bash
# 健康检查
curl http://<nomad-node>:8080/health

# API 测试
curl http://<nomad-node>:8080/api/v1/health
```

## 本地开发

### 使用 Makefile

```bash
# 安装依赖
make install

# 运行开发模式
make dev

# 构建生产版本
make build

# 运行测试
make test
```

### 使用启动脚本

```bash
# 检查依赖
./scripts/start.sh check

# 开发模式 (构建 + 运行)
./scripts/start.sh dev

# 仅运行服务
./scripts/start.sh run
```

## 配置说明

### 数据库配置

```yaml
database:
  driver: mysql
  host: <your-mysql-host>
  port: <your-mysql-port>
  username: root
  password: <your-mysql-password>
  database: cloud_manager
  charset: utf8mb4
  max_idle_conns: 10
  max_open_conns: 100
```

### Redis 配置

```yaml
redis:
  host: <your-redis-host>
  port: <your-redis-port>
  password: <your-redis-password>
  db: 0
```

### Nomad 配置

```yaml
nomad:
  addr: http://127.0.0.1:4646
  region: global
  namespace: default
```

### Consul 配置

```yaml
consul:
  addr: 127.0.0.1:8500
  scheme: http
```

## 监控和告警

### Prometheus 指标

服务暴露以下指标端点:
- `/metrics` - Prometheus 指标

### 健康检查

- `/health` - 基础健康检查
- `/api/v1/health` - API 健康检查

### 告警规则

内置告警规则可通过 API 管理:
```bash
# 创建告警规则
curl -X POST http://localhost:8080/api/v1/alerts/rules \
  -H "Authorization: Bearer <token>" \
  -d '{
    "name": "high_cpu_usage",
    "metric": "avg(rate(node_cpu_seconds_total[5m]))",
    "threshold": 80,
    "operator": ">",
    "duration": "5m"
  }'
```

## 故障排查

### 服务无法启动

1. 检查配置文件: `config/settings.yml`
2. 检查数据库连接: `mysql -h <host> -P <port> -u root -p`
3. 检查 Redis 连接: `redis-cli -h <host> -p <port> -a "<password>" ping`
4. 查看日志: `nomad job logs -f cloud-manager`

### VM 操作失败

1. 检查 libvirt 服务: `systemctl status libvirtd`
2. 检查 virsh 命令: `virsh list --all`
3. 检查网络: `virsh net-list --all`

### Job 操作失败

1. 检查 Nomad 服务: `nomad server members`
2. 检查 Job 状态: `nomad job status`
3. 查看 Allocation: `nomad alloc status <alloc-id>`

## 备份和恢复

### 数据库备份

```bash
# 备份
mysqldump -h <host> -P <port> -u root -p cloud_manager > backup.sql

# 恢复
mysql -h <host> -P <port> -u root -p cloud_manager < backup.sql
```

### 配置备份

```bash
# 备份配置
tar -czf config-backup.tar.gz config/

# 恢复配置
tar -xzf config-backup.tar.gz
```

## 升级

### 滚动升级

```bash
# 1. 构建新版本
make build

# 2. 更新 Nomad job
nomad job run deploy/cloud-manager.nomad

# 3. 验证新版本
nomad job status cloud-manager
nomad job logs -f cloud-manager
```

### 数据库迁移

数据库迁移通过 GORM 自动迁移:
```bash
# 启动时自动执行迁移
# 详见 main.go 中的 models.AutoMigrate()
```

## 安全建议

1. **修改默认密码**
   - JWT 密钥
   - 数据库密码
   - Redis 密码

2. **启用 HTTPS**
   - 配置反向代理 (Nginx/Traefik)
   - 使用 Let's Encrypt 证书

3. **网络隔离**
   - 使用 Nomad 网络隔离
   - 配置 Consul ACL

4. **审计日志**
   - 启用审计日志中间件
   - 定期检查日志: `/api/v1/audit-logs`

## 性能优化

1. **数据库连接池**
   - 调整 `max_idle_conns` 和 `max_open_conns`

2. **缓存**
   - 启用 Redis 缓存
   - 配置缓存过期时间

3. **并发**
   - 调整 Nomad job 的 CPU/内存限制
   - 增加 worker 数量

## 联系方式

- 项目文档: `docs/`
- 问题反馈: GitHub Issues
- 技术支持: support@example.com
