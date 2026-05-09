# CloudManager 部署指南

## 项目结构

```
/bdc/cloud-manager/
├── backend/              # Go 后端
│   ├── app/cloud/        # 应用代码
│   ├── config/           # 配置文件
│   └── main.go           # 入口文件
├── frontend/             # Vue 前端
│   ├── src/
│   └── package.json
├── deploy/               # 部署文件
│   └── cloud-manager.nomad
└── scripts/              # 脚本
    └── start.sh
```

## 部署步骤

### 1. 后端部署

```bash
cd /bdc/cloud-manager/backend

# 构建后端
go build -o cloud-manager main.go

# 测试运行（开发环境）
./cloud-manager
```

### 2. 前端部署

```bash
cd /bdc/cloud-manager/frontend

# 安装依赖
npm install

# 开发模式
npm run dev

# 构建生产版本
npm run build
```

构建完成后，静态文件在 `dist/` 目录，可以部署到 nginx:

```nginx
server {
    listen 80;
    server_name cloud-manager.example.com;
    root /bdc/cloud-manager/frontend/dist;

    location / {
        try_files $uri $uri/ /index.html;
    }

    location /api {
        proxy_pass http://localhost:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

### 3. Nomad 部署

```bash
# 部署到 Nomad
nomad job run deploy/cloud-manager.nomad

# 查看状态
nomad job status cloud-manager

# 查看日志
nomad job logs -f cloud-manager
```

### 4. 初始化数据库

首次运行前需要创建数据库表，后端会自动迁移。

初始化管理员账号：
- 用户名：admin
- 密码：admin123

## 服务访问

| 服务 | 地址 | 说明 |
|------|------|------|
| 前端 | http://localhost:3000 | 开发环境 |
| 后端 API | http://localhost:8080 | API 服务 |
| Nomad | http://localhost:4646 | Nomad UI |
| Consul | http://localhost:8500 | Consul UI |

## 故障排查

### 后端无法启动

1. 检查配置文件：`config/settings.yml`
2. 检查 MySQL 连接：`mysql -h <your-public-ip> -P 13306 -u root -p`
3. 检查 Redis 连接：`redis-cli -h <your-public-ip> -p 16379 -a "<your-redis-password>" ping`

### 前端无法访问

1. 检查后端是否运行
2. 检查代理配置：`vite.config.js`
3. 查看浏览器控制台错误

### VM 操作失败

1. 检查 libvirt 服务：`systemctl status libvirtd`
2. 检查 virsh 命令：`virsh list --all`

## 开发模式

### 启动后端
```bash
cd backend
./cloud-manager
```

### 启动前端
```bash
cd frontend
npm run dev
```

访问 http://localhost:3000

## 默认账号

- 用户名：admin
- 密码：admin123

登录后请立即修改密码！
