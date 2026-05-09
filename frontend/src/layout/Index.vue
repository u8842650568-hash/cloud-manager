<template>
  <div class="layout-container">
    <el-container>
      <!-- Sidebar -->
      <el-aside :width="isCollapse ? '64px' : '200px'" class="sidebar">
        <div class="logo">
          <span v-if="!isCollapse">CloudManager</span>
          <span v-else>CM</span>
        </div>

        <el-menu
          :default-active="activeMenu"
          :collapse="isCollapse"
          :unique-opened="true"
          router
          class="sidebar-menu"
        >
          <template v-for="menu in menus" :key="menu.path">
            <!-- Single Item -->
            <el-menu-item v-if="!menu.children" :index="menu.path" :key="menu.path">
              <i :class="menu.icon"></i>
              <span slot="title">{{ menu.title }}</span>
            </el-menu-item>

            <!-- Submenu -->
            <el-submenu v-else :index="menu.path" :key="menu.path">
              <template slot="title">
                <i :class="menu.icon"></i>
                <span>{{ menu.title }}</span>
              </template>
              <el-menu-item
                v-for="sub in menu.children"
                :key="sub.path"
                :index="sub.path"
              >
                {{ sub.title }}
              </el-menu-item>
            </el-submenu>
          </template>
        </el-menu>
      </el-aside>

      <!-- Main Content -->
      <el-container>
        <el-header class="header">
          <div class="header-left">
            <i
              :class="isCollapse ? 'el-icon-s-unfold' : 'el-icon-s-fold'"
              @click="isCollapse = !isCollapse"
              class="collapse-btn"
            ></i>
            <el-breadcrumb separator="/">
              <el-breadcrumb-item
                v-for="item in breadcrumbs"
                :key="item.path"
                :to="item.path"
              >
                {{ item.title }}
              </el-breadcrumb-item>
            </el-breadcrumb>
          </div>

          <div class="header-right">
            <el-dropdown v-if="user" @command="handleCommand">
              <span class="user-info">
                <el-avatar size="small" icon="el-icon-user-solid"></el-avatar>
                <span class="username">{{ user.username }}</span>
                <i class="el-icon-arrow-down"></i>
              </span>
              <el-dropdown-menu slot="dropdown">
                <el-dropdown-item command="profile">个人中心</el-dropdown-item>
                <el-dropdown-item command="password">修改密码</el-dropdown-item>
                <el-dropdown-item divided command="logout">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </el-dropdown>
          </div>
        </el-header>

        <el-main class="main-content">
          <router-view />
        </el-main>
      </el-container>
    </el-container>
  </div>
</template>

<script>
import { mapGetters } from 'vuex'

export default {
  name: 'Layout',
  data() {
    return {
      isCollapse: false,
      menus: [
        {
          path: '/dashboard',
          title: '概览',
          icon: 'el-icon-s-home'
        },
        {
          path: '/cloud/cluster',
          title: '集群管理',
          icon: 'el-icon-s-cooperation',
          children: [
            { path: '/cloud/cluster', title: '集群概览' },
            { path: '/cloud/cluster/nodes', title: '节点列表' }
          ]
        },
        {
          path: '/cloud/projects',
          title: '项目空间',
          icon: 'el-icon-folder-opened'
        },
        {
          path: '/cloud/vms',
          title: '虚拟机',
          icon: 'el-icon-monitor',
          children: [
            { path: '/cloud/vms', title: '虚拟机列表' },
            { path: '/cloud/vms/create', title: '创建虚拟机' },
            { path: '/cloud/vms/batch-create', title: '批量创建' },
            { path: '/cloud/vms/recycle-bin', title: '回收站' }
          ]
        },
        {
          path: '/cloud/images',
          title: '镜像',
          icon: 'el-icon-files',
          children: [
            { path: '/cloud/images', title: '镜像列表' },
            { path: '/cloud/images/register', title: '注册镜像' }
          ]
        },
        {
          path: '/cloud/networks',
          title: '网络',
          icon: 'el-icon-share',
          children: [
            { path: '/cloud/networks', title: '网络列表' },
            { path: '/cloud/networks/create', title: '创建网络' }
          ]
        },
        {
          path: '/cloud/disks',
          title: '磁盘',
          icon: 'el-icon-coin',
          children: [
            { path: '/cloud/disks', title: '磁盘列表' }
          ]
        },
        {
          path: '/cloud/jobs',
          title: '作业管理',
          icon: 'el-icon-s-data',
          children: [
            { path: '/cloud/jobs', title: '作业列表' },
            { path: '/cloud/nomad-jobs', title: 'Nomad作业' },
            { path: '/cloud/jobs/create', title: '创建作业' }
          ]
        },
        {
          path: '/cloud/ports',
          title: '端口映射',
          icon: 'el-icon-connection'
        },
        {
          path: '/cloud/services',
          title: '服务发现',
          icon: 'el-icon-s-grid'
        },
        {
          path: '/cloud/alerts',
          title: '监控告警',
          icon: 'el-icon-bell',
          children: [
            { path: '/cloud/alerts', title: '告警规则' },
            { path: '/cloud/alerts/history', title: '告警历史' },
            { path: '/cloud/notifications', title: '通知渠道' }
          ]
        },
        {
          path: '/cloud/users',
          title: '系统管理',
          icon: 'el-icon-setting',
          children: [
            { path: '/cloud/users', title: '用户管理' },
            { path: '/cloud/roles', title: '角色管理' },
            { path: '/cloud/flavors', title: '规格管理' },
            { path: '/cloud/audit', title: '审计日志' }
          ]
        }
      ]
    }
  },
  computed: {
    ...mapGetters(['user']),
    activeMenu() {
      return this.$route.path
    },
    breadcrumbs() {
      const matched = this.$route.matched.filter(item => item.meta && item.meta.title)
      return matched.map(item => ({
        path: item.path,
        title: item.meta.title
      }))
    }
  },
  methods: {
    handleCommand(command) {
      switch (command) {
        case 'profile':
          this.$message.info('个人中心功能开发中')
          break
        case 'password':
          this.$message.info('修改密码功能开发中')
          break
        case 'logout':
          this.$store.dispatch('logout')
          this.$router.push('/login')
          break
      }
    }
  }
}
</script>

<style scoped>
.layout-container {
  width: 100%;
  height: 100%;
}

.el-container {
  height: 100%;
}

/* Sidebar */
.sidebar {
  background-color: #304156;
  transition: width 0.3s;
  overflow-x: hidden;
}

.logo {
  height: 60px;
  line-height: 60px;
  text-align: center;
  font-size: 20px;
  font-weight: bold;
  color: #fff;
  background-color: #2b3a4b;
}

.sidebar-menu {
  border-right: none;
}

.sidebar-menu:not(.el-menu--collapse) {
  width: 200px;
}

/* Header */
.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background-color: #fff;
  border-bottom: 1px solid #e6e6e6;
  padding: 0 20px;
}

.header-left {
  display: flex;
  align-items: center;
}

.collapse-btn {
  font-size: 20px;
  cursor: pointer;
  margin-right: 20px;
}

.el-breadcrumb {
  font-size: 14px;
}

.header-right {
  display: flex;
  align-items: center;
}

.user-info {
  display: flex;
  align-items: center;
  cursor: pointer;
}

.username {
  margin: 0 8px;
}

/* Main Content */
.main-content {
  background-color: #f0f2f5;
  overflow-y: auto;
}
</style>
