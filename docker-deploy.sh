#!/bin/bash
# CloudManager Docker 部署脚本

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$SCRIPT_DIR"

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# 检查 Docker
check_docker() {
    log_info "检查 Docker..."

    if ! command -v docker &> /dev/null; then
        log_error "Docker 未安装，请先安装 Docker"
        exit 1
    fi

    if ! command -v docker-compose &> /dev/null; then
        log_error "Docker Compose 未安装，请先安装 Docker Compose"
        exit 1
    fi

    log_info "Docker 版本: $(docker --version)"
    log_info "Docker Compose 版本: $(docker-compose --version)"
}

# 构建镜像
build_images() {
    log_info "构建 Docker 镜像..."
    cd "$PROJECT_DIR"

    docker-compose build --no-cache
    log_info "镜像构建完成"
}

# 启动服务
start_services() {
    log_info "启动 CloudManager 服务..."
    cd "$PROJECT_DIR"

    docker-compose up -d

    log_info "服务启动成功！"
    log_info ""
    log_info "访问地址："
    log_info "  前端: http://localhost:3000"
    log_info "  后端: http://localhost:8080"
    log_info ""
    log_info "默认账号: admin / admin123"
}

# 停止服务
stop_services() {
    log_info "停止 CloudManager 服务..."
    cd "$PROJECT_DIR"

    docker-compose down
    log_info "服务已停止"
}

# 查看日志
view_logs() {
    cd "$PROJECT_DIR"
    docker-compose logs -f "${@:-backend}"
}

# 重启服务
restart_services() {
    log_info "重启 CloudManager 服务..."
    cd "$PROJECT_DIR"

    docker-compose restart
    log_info "服务已重启"
}

# 清理
cleanup() {
    log_warn "这将删除所有容器、镜像和数据卷，是否继续？"
    read -p "确认删除？(yes/no): " confirm

    if [ "$confirm" != "yes" ]; then
        echo "已取消"
        return
    fi

    cd "$PROJECT_DIR"
    docker-compose down -v --rmi all
    log_info "清理完成"
}

# 显示帮助
show_help() {
    cat << EOF
CloudManager Docker 部署脚本

用法: $0 [命令]

命令:
    build       构建 Docker 镜像
    start       启动服务 (默认)
    stop        停止服务
    restart     重启服务
    logs        查看日志 (可指定服务名)
    status      查看服务状态
    cleanup     清理所有容器和数据
    help        显示此帮助信息

示例:
    $0              # 启动服务
    $0 build        # 构建镜像
    $0 logs         # 查看所有日志
    $0 logs backend # 查看后端日志
    $0 status       # 查看服务状态

EOF
}

# 查看状态
show_status() {
    cd "$PROJECT_DIR"
    docker-compose ps
}

# 主函数
main() {
    case "${1:-start}" in
        build)
            check_docker
            build_images
            ;;
        start)
            check_docker
            start_services
            ;;
        stop)
            stop_services
            ;;
        restart)
            restart_services
            ;;
        logs)
            view_logs "$@"
            ;;
        status)
            show_status
            ;;
        cleanup)
            cleanup
            ;;
        help|--help|-h)
            show_help
            ;;
        *)
            log_error "未知命令: $1"
            show_help
            exit 1
            ;;
    esac
}

main "$@"
