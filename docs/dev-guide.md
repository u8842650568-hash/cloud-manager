# CloudManager 开发指南

## 环境准备

### 后端开发环境
- Go 1.24+
- MySQL 8.0+ 或 PostgreSQL 14+
- Redis (可选)

### 前端开发环境
- Node.js 18+
- npm 或 pnpm

## 开发流程

### 1. 后端开发
```bash
cd backend
go mod download
go run main.go
```

### 2. 前端开发
```bash
cd frontend
npm install
npm run dev
```

## 代码规范

### Go 代码规范
- 使用 gofmt 格式化代码
- 使用 golint 检查代码质量
- 遵循 Effective Go 建议

### Vue 代码规范
- 使用 ESLint + Prettier
- 遵循 Vue 3 Composition API 风格
- 组件命名采用 PascalCase

## 分支策略

- main: 主分支，稳定版本
- develop: 开发分支
- feature/*: 功能分支
- hotfix/*: 紧急修复分支

## 提交规范

```
<type>(<scope>): <subject>

type:
- feat: 新功能
- fix: 修复 bug
- docs: 文档
- style: 格式
- refactor: 重构
- test: 测试
- chore: 构建/工具
```
