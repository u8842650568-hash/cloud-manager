#!/bin/bash
# CloudManager 开发环境启动脚本

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

cd "$PROJECT_ROOT"

echo "======================================"
echo "CloudManager 开发环境启动"
echo "======================================"
echo ""

# 1. 运行安全检查
echo "1. 运行安全检查..."
if bash scripts/check-safety.sh; then
    echo "安全检查通过"
else
    echo "安全检查未通过，请修复问题后重试"
    exit 1
fi
echo ""

# 2. 检查外部服务连接
echo "2. 检查外部服务连接..."
echo "MySQL: <your-public-ip>:13306"
echo "Redis: <your-public-ip>:16379"
echo ""

# 3. 安装后端依赖
echo "3. 安装后端依赖..."
cd backend
if ! go list -m all &>/dev/null; then
    go mod download
    echo "后端依赖安装完成"
else
    echo "后端依赖已存在"
fi
echo ""

# 4. 初始化数据库（如果需要）
echo "4. 检查数据库初始化..."
# TODO: 添加数据库初始化检查
echo ""

# 5. 安装前端依赖
echo "5. 安装前端依赖..."
cd ../frontend
if [ ! -d "node_modules" ]; then
    npm install
    echo "前端依赖安装完成"
else
    echo "前端依赖已存在"
fi
echo ""

# 总结
echo "======================================"
echo "开发环境准备完成！"
echo "======================================"
echo ""
echo "外部服务:"
echo "  MySQL: <your-public-ip>:13306"
echo "  Redis: <your-public-ip>:16379"
echo ""
echo "请在两个终端中分别运行："
echo ""
echo "终端1 (后端):"
echo "  cd backend && go run main.go"
echo ""
echo "终端2 (前端):"
echo "  cd frontend && npm run dev"
echo ""
echo "访问地址:"
echo "  前端: http://localhost:3000"
echo "  后端: http://localhost:8080"
echo ""
echo "默认账号: admin / admin123"
echo ""
