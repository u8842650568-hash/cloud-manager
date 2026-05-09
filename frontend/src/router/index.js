import Vue from 'vue'
import VueRouter from 'vue-router'
import Layout from '@/layout/Index.vue'
import cloudRoutes from './modules/cloud'
import { getCurrentUser } from '@/api/cloud/auth'
import store from '@/store'

Vue.use(VueRouter)

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/Login.vue'),
    meta: { title: '登录' }
  },
  {
    path: '/',
    component: Layout,
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: () => import('@/views/Dashboard.vue'),
        meta: { title: '控制台', requiresAuth: true }
      },
      ...cloudRoutes
    ]
  },
  {
    path: '/404',
    name: 'NotFound',
    component: () => import('@/views/404.vue'),
    meta: { title: '页面未找到' }
  },
  {
    path: '*',
    redirect: '/404'
  }
]

const router = new VueRouter({
  mode: 'history',
  base: '/',
  routes
})

// Navigation guard
router.beforeEach(async (to, from, next) => {
  document.title = to.meta.title ? `${to.meta.title} - CloudManager` : 'CloudManager'

  const token = localStorage.getItem('token')

  if (to.meta.requiresAuth && !token) {
    next('/login')
  } else if (to.path === '/login' && token) {
    next('/dashboard')
  } else if (token && !store.getters.user) {
    // Token exists but user data not loaded (e.g., after page refresh)
    try {
      const { user, permissions } = await getCurrentUser()
      store.dispatch('setAuth', { user, token, permissions })
      next()
    } catch (error) {
      console.error('Failed to fetch user info:', error)
      store.dispatch('logout')
      next('/login')
    }
  } else {
    next()
  }
})

export default router
