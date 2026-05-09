#!/bin/bash
# Agent 一键部署脚本
# 用法: ./deploy.sh [节点IP列表，逗号分隔]
# 示例: ./deploy.sh 10.0.0.1,10.0.0.2,10.0.0.3
#       ./deploy.sh              # 默认部署到全部3个节点

set -e

# ========== 配置 ==========
AGENT_DIR="/opt/cloud-agent"
AGENT_BIN="cloud-agent"
DOCKER_IMAGE="cloud-agent:latest"
SSH_USER="root"
SSH_PASS='<your-ssh-password>'
HEALTH_PORT=9190

DEFAULT_NODES="10.0.0.1,10.0.0.2,10.0.0.3"
NODES_STR="${1:-$DEFAULT_NODES}"
IFS=',' read -ra NODES <<< "$NODES_STR"

# ========== 颜色 ==========
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
log_fail() { echo -e "${RED}[FAIL]${NC} $*"; }
log_info() { echo -e "${YELLOW}[>>]${NC} $*"; }

# ========== Step 1: 构建 ==========
log_info "构建 Agent Docker 镜像..."
cd "$(dirname "$0")"
docker build -t "$DOCKER_IMAGE" . 2>&1 | tail -3
log_ok "Docker 镜像构建完成"

# ========== Step 2: 提取二进制 ==========
log_info "从镜像中提取二进制..."
EXTRACT_CONTAINER="agent-extract-$$"
docker create --name "$EXTRACT_CONTAINER" "$DOCKER_IMAGE" >/dev/null
docker cp "$EXTRACT_CONTAINER:/app/$AGENT_BIN" "/tmp/$AGENT_BIN.new"
docker rm "$EXTRACT_CONTAINER" >/dev/null
log_ok "二进制已提取到 /tmp/$AGENT_BIN.new ($(du -h /tmp/$AGENT_BIN.new | cut -f1))"

# ========== Step 3: 部署到各节点 ==========
for NODE in "${NODES[@]}"; do
    echo ""
    log_info "========== 部署到 $NODE =========="

    # 3.1 上传二进制
    log_info "上传二进制到 $NODE..."
    export SSHPASS="$SSH_PASS"
    sshpass -e scp -T -o StrictHostKeyChecking=no -o ConnectTimeout=10 \
        "/tmp/$AGENT_BIN.new" "$SSH_USER@$NODE:$AGENT_DIR/$AGENT_BIN.new" 2>&1 | grep -v "Authorized users" || true

    # 3.2 替换 + 重启
    log_info "替换并重启 agent..."
    sshpass -e ssh -o StrictHostKeyChecking=no "$SSH_USER@$NODE" bash -s <<REMOTE_SCRIPT
set -e

# 替换二进制
\cp "$AGENT_DIR/$AGENT_BIN" "$AGENT_DIR/$AGENT_BIN.bak"
\mv "$AGENT_DIR/$AGENT_BIN.new" "$AGENT_DIR/$AGENT_BIN"
chmod +x "$AGENT_DIR/$AGENT_BIN"

# 确保 config.yml 存在
if [ ! -f "$AGENT_DIR/config.yml" ]; then
    # 从 Nomad alloc 目录找配置
    NOMAD_CFG=\$(find /opt/nomad/data/alloc -name "config.yml" -path "*/agent/*" 2>/dev/null | head -1)
    if [ -n "\$NOMAD_CFG" ]; then
        \cp "\$NOMAD_CFG" "$AGENT_DIR/config.yml"
        echo "已从 \$NOMAD_CFG 复制配置"
    else
        echo "警告: 未找到 config.yml，agent 可能无法启动"
    fi
fi

# 停止旧进程
pkill -f "$AGENT_DIR/$AGENT_BIN" 2>/dev/null || true
sleep 1

# 启动新进程
cd "$AGENT_DIR"
nohup ./$AGENT_BIN > /tmp/cloud-agent.log 2>&1 &
sleep 2

# 健康检查
HEALTH=\$(curl -sk https://localhost:$HEALTH_PORT/health 2>/dev/null || echo "")
if echo "\$HEALTH" | grep -q '"status":"ok"'; then
    echo "DEPLOY_OK"
else
    echo "DEPLOY_FAIL: \$HEALTH"
    cat /tmp/cloud-agent.log 2>/dev/null | tail -5
fi
REMOTE_SCRIPT

    # 3.3 验证
    RESULT=$(sshpass -e ssh -o StrictHostKeyChecking=no "$SSH_USER@$NODE" \
        "curl -sk https://localhost:$HEALTH_PORT/health 2>/dev/null || echo 'UNREACHABLE'" 2>/dev/null)

    if echo "$RESULT" | grep -q '"status":"ok"'; then
        NODE_NAME=$(echo "$RESULT" | grep -o '"node_name":"[^"]*"' | cut -d'"' -f4)
        log_ok "$NODE ($NODE_NAME) 部署成功: $RESULT"
    else
        log_fail "$NODE 部署失败: $RESULT"
    fi
done

# ========== 清理 ==========
rm -f "/tmp/$AGENT_BIN.new"
echo ""
log_ok "部署完成！"
