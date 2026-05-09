# 使用多阶段构建
# 构建阶段
FROM golang:1.25-alpine AS builder

WORKDIR /build

# 设置 Go 代理和工具链自动下载
ENV GOPROXY=https://goproxy.cn,direct
ENV GO111MODULE=on
ENV GOTOOLCHAIN=auto

# 安装必要的工具
RUN apk add --no-cache git ca-certificates tzdata

# 复制 go mod 文件
COPY go.mod go.sum ./
RUN go mod download

# 复制源代码
COPY . .

# 构建应用
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o cloud-manager main.go

# 运行阶段
FROM alpine:latest

WORKDIR /app

# 安装必要的运行时工具
RUN apk add --no-cache ca-certificates tzdata libvirt-client qemu-img cdrkit whois ceph-common sshpass openssh-client

# 设置时区
ENV TZ=Asia/Shanghai

# 从构建阶段复制二进制文件
COPY --from=builder /build/cloud-manager .
COPY --from=builder /build/config ./config

# 暴露端口
EXPOSE 8080

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# 以 root 用户运行（需要访问 libvirt）
CMD ["./cloud-manager"]
