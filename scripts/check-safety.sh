#!/bin/bash
# CloudManager 开发环境安全检查脚本
# 在启动服务前运行此脚本检查潜在的安全问题

set -e

echo "======================================"
echo "CloudManager 安全检查"
echo "======================================"
echo ""

# 颜色定义
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 检查结果
ERRORS=0
WARNINGS=0

# 检查函数
check_error() {
    echo -e "${RED}[ERROR]${NC} $1"
    ERRORS=$((ERRORS + 1))
}

check_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
    WARNINGS=$((WARNINGS + 1))
}

check_ok() {
    echo -e "${GREEN}[OK]${NC} $1"
}

# 1. 检查端口冲突
echo "1. 检查端口占用..."
PORTS=(8080 3000 13306 16379 18080 18081)
for port in "${PORTS[@]}"; do
    if netstat -tuln 2>/dev/null | grep -q ":$port " || ss -tuln 2>/dev/null | grep -q ":$port "; then
        check_error "端口 $port 已被占用"
    else
        check_ok "端口 $port 可用"
    fi
done
echo ""

# 2. 检查现有虚拟机
echo "2. 检查 libvirt 虚拟机..."
if command -v virsh &> /dev/null; then
    VM_COUNT=$(virsh list --all 2>/dev/null | grep -c "^\s*[0-9]" || echo 0)
    if [ "$VM_COUNT" -gt 0 ]; then
        check_warning "发现 $VM_COUNT 个虚拟机，操作时请注意不要影响现有 VM"
        virsh list --all 2>/dev/null | grep "^\s*[0-9]" || true
    else
        check_ok "未发现现有虚拟机"
    fi
else
    check_warning "未找到 virsh 命令，无法管理虚拟机"
fi
echo ""

# 3. 检查 Nomad 集群状态
echo "3. 检查 Nomad 集群..."
if command -v nomad &> /dev/null; then
    if nomad status &> /dev/null; then
        JOBS=$(nomad job status 2>/dev/null | grep -c "^ID" || echo 0)
        check_warning "Nomad 集群正在运行，约 $JOBS 个作业"
    else
        check_warning "无法连接到 Nomad 集群"
    fi
else
    check_warning "未找到 nomad 命令"
fi
echo ""

# 4. 检查磁盘空间
echo "4. 检查磁盘空间..."
DISK_USAGE=$(df -h / | awk 'NR==2 {print $5}' | sed 's/%//')
if [ "$DISK_USAGE" -gt 80 ]; then
    check_error "磁盘使用率 ${DISK_USAGE}%，空间不足"
elif [ "$DISK_USAGE" -gt 60 ]; then
    check_warning "磁盘使用率 ${DISK_USAGE}%"
else
    check_ok "磁盘使用率 ${DISK_USAGE}%"
fi
echo ""

# 5. 检查 Docker
echo "5. 检查 Docker 环境..."
if command -v docker &> /dev/null; then
    if docker info &> /dev/null; then
        check_ok "Docker 运行正常"

        # 检查是否有运行中的 CloudManager 容器
        RUNNING=$(docker ps --filter "name=cloudmanager" --format "{{.Names}}" 2>/dev/null | wc -l)
        if [ "$RUNNING" -gt 0 ]; then
            check_warning "发现运行中的 CloudManager 容器"
            docker ps --filter "name=cloudmanager" --format "table {{.Names}}\t{{.Status}}" 2>/dev/null || true
        fi
    else
        check_error "Docker 未运行或无权限访问"
    fi
else
    check_error "未找到 Docker"
fi
echo ""

# 6. 检查配置文件
echo "6. 检查配置文件安全..."
if [ -f "backend/config/settings.yml" ]; then
    if grep -q "change-me-in-production" backend/config/settings.yml; then
        check_warning "JWT secret 使用默认值，生产环境请修改"
    fi

    # 检查密码复杂度
    DB_PASS=$(grep "password:" backend/config/settings.yml | head -1 | awk '{print $2}')
    if [ ${#DB_PASS} -lt 12 ]; then
        check_warning "数据库密码长度不足12位"
    fi
else
    check_error "配置文件不存在"
fi
echo ""

# 7. 检查防火墙
echo "7. 检查防火墙规则..."
if command -v iptables &> /dev/null; then
    EXISTING_RULES=$(iptables -L -n | grep -c "^Chain" || echo 0)
    check_ok "发现 $EXISTING_RULES 条 iptables 规则链，添加端口转发时请注意"
fi
echo ""

# 总结
echo "======================================"
echo "检查完成"
echo "======================================"
if [ $ERRORS -eq 0 ] && [ $WARNINGS -eq 0 ]; then
    echo -e "${GREEN}所有检查通过！${NC}"
    exit 0
elif [ $ERRORS -eq 0 ]; then
    echo -e "${YELLOW}发现 $WARNINGS 个警告，请确认后继续${NC}"
    exit 0
else
    echo -e "${RED}发现 $ERRORS 个错误，请修复后再继续${NC}"
    exit 1
fi
