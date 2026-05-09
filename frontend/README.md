# CloudManager Frontend

## 技术栈
- Vue 2.7
- Vue Router 3.x
- Vuex 3.x
- Element UI 2.x
- Axios
- ECharts
- Vite 5.x

## 开发

```bash
# 安装依赖
npm install

# 启动开发服务器
npm run dev

# 构建生产版本
npm run build
```

## 目录结构

```
src/
├── api/           # API 请求封装
│   └── cloud/     # Cloud 模块 API
├── components/    # 公共组件
├── layout/        # 布局组件
├── router/        # 路由配置
│   └── modules/   # 路由模块
├── store/         # Vuex 状态管理
├── styles/        # 全局样式
├── utils/         # 工具函数
├── views/         # 页面组件
│   └── cloud/     # Cloud 模块页面
├── App.vue        # 根组件
└── main.js        # 入口文件
```

## API 配置

开发环境下，API 请求会被代理到 `http://localhost:8080`

生产环境下，需要配置 nginx 反向代理到后端服务。

## 功能模块

### 已完成
- 用户登录/登出
- 集群概览
- 节点列表
- 项目管理
- 虚拟机管理
- 作业管理
- 端口转发管理
- 告警规则管理
- 用户管理
- 角色管理
- 服务发现

### 待完善
- 虚拟机创建/详情/控制台
- 作业创建/详情/日志
- 告警历史
- 通知渠道管理
- 审计日志
