#!/bin/bash
# CloudManager 启动脚本

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
BINARY_DIR="$PROJECT_DIR/backend"
CONFIG_DIR="$PROJECT_DIR/config"

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# 检查依赖
check_dependencies() {
    log_info "检查依赖..."

    # 检查 Go
    if ! command -v go &> /dev/null; then
        log_error "Go 未安装，请先安装 Go 1.21+"
        exit 1
    fi

    # 检查 MySQL 连接
    if ! mysql -h <your-public-ip> -P 13306 -u root -p"<your-mysql-password>" -e "SELECT 1" &> /dev/null; then
        log_warn "无法连接到 MySQL，请检查网络和配置"
    else
        log_info "MySQL 连接正常"
    fi

    # 检查 Redis 连接
    if command -v redis-cli &> /dev/null; then
        if redis-cli -h <your-public-ip> -p 16379 -a "<your-redis-password>" ping &> /dev/null; then
            log_info "Redis 连接正常"
        else
            log_warn "无法连接到 Redis，请检查网络和配置"
        fi
    fi

    # 检查 virsh
    if command -v virsh &> /dev/null; then
        log_info "virsh 已安装: $(virsh --version)"
    else
        log_warn "virsh 未安装，VM 管理功能将不可用"
    fi

    # 检查 Nomad
    if command -v nomad &> /dev/null; then
        log_info "Nomad 已安装: $(nomad version)"
    else
        log_warn "Nomad 未安装，Job 管理功能将不可用"
    fi

    # 检查 Consul
    if command -v consul &> /dev/null; then
        log_info "Consul 已安装: $(consul version)"
    else
        log_warn "Consul 未安装，服务发现功能将不可用"
    fi
}

# 构建项目
build_project() {
    log_info "构建项目..."
    cd "$BINARY_DIR"

    # 下载依赖
    log_info "下载依赖..."
    go mod download

    # 构建
    log_info "编译..."
    go build -o cloud-manager main.go

    if [ $? -eq 0 ]; then
        log_info "构建成功: $BINARY_DIR/cloud-manager"
    else
        log_error "构建失败"
        exit 1
    fi
}

# 运行服务
run_service() {
    log_info "启动 CloudManager 服务..."
    cd "$BINARY_DIR"

    # 检查配置文件
    if [ ! -f "config/settings.yml" ]; then
        log_error "配置文件不存在: config/settings.yml"
        exit 1
    fi

    # 运行
    ./cloud-manager
}

# 显示帮助
show_help() {
    cat << EOF
CloudManager 启动脚本

用法: $0 [选项]

选项:
    check       检查依赖
    build       构建项目
    run         运行服务 (默认)
    dev         开发模式 (自动构建并运行)
    clean       清理构建文件
    help        显示此帮助信息

示例:
    $0 check    # 检查依赖
    $0 dev      # 开发模式
    $0 run      # 运行服务

EOF
}

# 清理构建文件
clean_build() {
    log_info "清理构建文件..."
    cd "$BINARY_DIR"
    rm -f cloud-manager
    log_info "清理完成"
}

# 开发模式
dev_mode() {
    build_project
    run_service
}

# 主函数
main() {
    case "${1:-run}" in
        check)
            check_dependencies
            ;;
        build)
            build_project
            ;;
        run)
            run_service
            ;;
        dev)
            dev_mode
            ;;
        clean)
            clean_build
            ;;
        help|--help|-h)
            show_help
            ;;
        *)
            log_error "未知选项: $1"
            show_help
            exit 1
            ;;
    esac
}

main "$@"
