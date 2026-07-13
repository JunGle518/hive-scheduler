import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  {
    path: '/',
    redirect: '/dashboard'
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('../views/Login.vue'),
    meta: { requiresAuth: false }
  },
  {
    path: '/dashboard',
    name: 'Dashboard',
    component: () => import('../views/Dashboard.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/tasks',
    name: 'TaskList',
    component: () => import('../views/TaskList.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/tasks/create',
    name: 'TaskCreate',
    component: () => import('../views/TaskCreate.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/executors',
    name: 'ExecutorList',
    component: () => import('../views/ExecutorList.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/executions',
    name: 'ExecutionList',
    component: () => import('../views/ExecutionDetail.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/executions/:id',
    name: 'ExecutionDetail',
    component: () => import('../views/ExecutionDetail.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/alerts',
    name: 'AlertConfig',
    component: () => import('../views/AlertConfig.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/dag',
    name: 'DAGEditor',
    component: () => import('../views/DAGEditor.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/workflows',
    name: 'WorkflowList',
    component: () => import('../views/WorkflowList.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/monitor',
    name: 'MonitorCenter',
    component: () => import('../views/MonitorCenter.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/namespaces',
    name: 'NamespaceList',
    component: () => import('../views/NamespaceList.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/users',
    name: 'UserList',
    component: () => import('../views/UserList.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/audit',
    name: 'AuditLog',
    component: () => import('../views/AuditLog.vue'),
    meta: { requiresAuth: true }
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

// 导航守卫
router.beforeEach((to, from, next) => {
  const token = localStorage.getItem('token')
  const requiresAuth = to.meta.requiresAuth !== false

  if (requiresAuth && !token) {
    // 需要登录但没有 token，跳转登录页
    next('/login')
  } else if (to.path === '/login' && token) {
    // 已登录访问登录页，跳转首页
    next('/dashboard')
  } else {
    next()
  }
})

export default router
