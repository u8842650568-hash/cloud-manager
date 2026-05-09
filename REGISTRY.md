# 本地容器镜像服务

## Registry 服务信息

| 项目 | 值 |
|------|-----|
| 地址 | `https://10.0.0.1:5000` |
| 用户名 | `admin` |
| 密码 | `<your-harbor-password>` |
| 证书 | 自签名，| 数据目录 | `/opt/registry/data` |
| 证书目录 | `/opt/registry/certs` |
| 认证目录 | `/opt/registry/auth` |

## 节点配置

### Node 1 (Registry 主机)
- Registry 容器名称: `registry`
- 端口: `5000`
- TLS 启用，- Basic Auth 认证 (htpasswd)
- 证书已加入系统信任链

### 204 (客户端节点)
- Docker 29.3.1 + Compose v5.1.1 已安装
- 已配置 `registry-mirrors: https://10.0.0.1:5000`
- 证书已部署到 `/etc/docker/certs.d/10.0.0.1:5000/ca.crt`
- 已登录 Registry

### 205 (待配置)
- Docker 已安装 (Nomad 环境)
- 需要部署 Registry 证书并配置信任

## 使用方法

```bash
# 登录
docker login 10.0.0.1:5000 -u admin -p <your-harbor-password>

# 标记并推送镜像
docker tag some-image:latest 10.0.0.1:5000/library/some-image:latest
docker push 10.0.0.1:5000/library/some-image:latest

# 在其他节点拉取
docker pull 10.0.0.1:5000/library/some-image:latest

# 查看仓库中的镜像
curl -ks -u admin:<your-harbor-password> https://10.0.0.1:5000/v2/_catalog
```
