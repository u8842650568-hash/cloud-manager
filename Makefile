.PHONY: all build run dev clean test check install deploy help

# 项目目录
BACKEND_DIR := backend
FRONTEND_DIR := frontend
SCRIPTS_DIR := scripts

# 二进制文件
BINARY := cloud-manager
BINARY_PATH := $(BACKEND_DIR)/$(BINARY)

# 默认目标
all: build

# 构建后端
build:
	@echo "Building backend..."
	@cd $(BACKEND_DIR) && go build -o $(BINARY) main.go
	@echo "Build complete: $(BINARY_PATH)"

# 运行服务
run: build
	@echo "Starting CloudManager..."
	@cd $(BACKEND_DIR) && ./$(BINARY)

# 开发模式 (自动重启)
dev:
	@echo "Starting development mode..."
	@cd $(BACKEND_DIR) && go run main.go

# 检查依赖
check:
	@echo "Checking dependencies..."
	@$(SCRIPTS_DIR)/start.sh check

# 运行测试
test:
	@echo "Running tests..."
	@cd $(BACKEND_DIR) && go test -v ./...

# 清理构建文件
clean:
	@echo "Cleaning build files..."
	@rm -f $(BINARY_PATH)
	@cd $(BACKEND_DIR) && go clean
	@echo "Clean complete"

# 安装依赖
install:
	@echo "Installing dependencies..."
	@cd $(BACKEND_DIR) && go mod download
	@cd $(BACKEND_DIR) && go mod tidy

# 格式化代码
fmt:
	@echo "Formatting code..."
	@cd $(BACKEND_DIR) && go fmt ./...

# 代码检查
lint:
	@echo "Running linters..."
	@cd $(BACKEND_DIR) && golangci-lint run || echo "golangci-lint not installed, skipping..."

# 生成 Swagger 文档
swagger:
	@echo "Generating swagger documentation..."
	@cd $(BACKEND_DIR) && swag init -g main.go || echo "swag not installed, skipping..."

# 数据库迁移
migrate:
	@echo "Running database migrations..."
	@echo "This feature is not yet implemented"

# 部署到 Nomad
deploy:
	@echo "Deploying to Nomad..."
	@nomad job run deploy/cloud-manager.nomad

# 查看 Nomad 日志
logs:
	@nomad job logs -f cloud-manager

# 查看 Nomad 状态
status:
	@nomad job status cloud-manager

# 帮助信息
help:
	@echo "CloudManager Makefile"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  all        Build the project (default)"
	@echo "  build      Build backend binary"
	@echo "  run        Build and run the service"
	@echo "  dev        Run in development mode (auto-reload)"
	@echo "  check      Check dependencies"
	@echo "  test       Run tests"
	@echo "  clean      Clean build files"
	@echo "  install    Install dependencies"
	@echo "  fmt        Format code"
	@echo "  lint       Run linters"
	@echo "  swagger    Generate swagger documentation"
	@echo "  migrate    Run database migrations"
	@echo "  deploy     Deploy to Nomad"
	@echo "  logs       View Nomad logs"
	@echo "  status     View Nomad job status"
	@echo "  help       Show this help message"
	@echo ""
