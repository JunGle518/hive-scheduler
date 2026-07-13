<template>
  <a-config-provider :theme="themeConfig">
    <!-- 未登录：只渲染路由页面（登录页） -->
    <router-view v-if="!isLoggedIn" />

    <!-- 已登录：完整布局 + 路由页面 -->
    <div v-else class="app-layout">
      <!-- Header -->
      <header class="app-header">
        <div class="header-left">
          <div class="logo">
            <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
              <rect width="28" height="28" rx="6" fill="#1890ff"/>
              <path d="M7 14h14M14 7v14M10 10l8 8M18 10l-8 8" stroke="white" stroke-width="2" stroke-linecap="round"/>
            </svg>
          </div>
          <span class="logo-text">蜂巢任务调度平台</span>
        </div>
        <div class="header-right">
          <a-badge :count="alertCount" class="notification-badge" :offset="[-2, 2]">
            <BellOutlined class="header-icon" />
          </a-badge>
          <a-dropdown>
            <div class="user-info">
              <a-avatar :size="32" style="background-color: #1890ff">
                {{ userInitials }}
              </a-avatar>
              <div class="user-meta">
                <span class="username">{{ currentUser?.username || 'Admin' }}</span>
                <span class="user-role">{{ currentUser?.role === 'admin' ? '管理员' : '用户' }}</span>
              </div>
              <DownOutlined class="dropdown-arrow" />
            </div>
            <template #overlay>
              <a-menu>
                <a-menu-item key="profile" disabled>
                  <UserOutlined /> 个人设置
                </a-menu-item>
                <a-menu-divider />
                <a-menu-item key="logout" danger @click="handleLogout">
                  <LogoutOutlined /> 退出登录
                </a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
        </div>
      </header>

      <div class="app-body">
        <!-- Sidebar -->
        <aside class="app-sidebar">
          <a-menu
            v-model:selectedKeys="selectedKeys"
            mode="inline"
            theme="light"
            :inline-collapsed="collapsed"
            @click="handleMenuClick"
          >
            <a-menu-item key="/dashboard">
              <template #icon><DashboardOutlined /></template>
              <span>首页</span>
            </a-menu-item>

            <a-sub-menu key="task">
              <template #icon><ScheduleOutlined /></template>
              <template #title>任务管理</template>
              <a-menu-item key="/tasks">任务列表</a-menu-item>
              <a-menu-item key="/tasks/create">创建任务</a-menu-item>
            </a-sub-menu>

            <a-sub-menu key="execution">
              <template #icon><PlayCircleOutlined /></template>
              <template #title>执行管理</template>
              <a-menu-item key="/executions">执行记录</a-menu-item>
            </a-sub-menu>

            <a-menu-item key="/executors">
              <template #icon><CloudServerOutlined /></template>
              <span>执行器</span>
            </a-menu-item>

            <a-menu-item key="/monitor">
              <template #icon><MonitorOutlined /></template>
              <span>监控中心</span>
            </a-menu-item>

            <a-menu-item key="/alerts">
              <template #icon><AlertOutlined /></template>
              <span>告警管理</span>
            </a-menu-item>

            <a-sub-menu key="workflow">
              <template #icon><NodeIndexOutlined /></template>
              <template #title>工作流编排</template>
              <a-menu-item key="/workflows">工作流列表</a-menu-item>
              <a-menu-item key="/dag">新建工作流</a-menu-item>
            </a-sub-menu>

            <a-sub-menu key="system">
              <template #icon><SettingOutlined /></template>
              <template #title>系统管理</template>
              <a-menu-item key="/namespaces">命名空间</a-menu-item>
              <a-menu-item key="/users">用户管理</a-menu-item>
              <a-menu-item key="/audit">审计日志</a-menu-item>
            </a-sub-menu>
          </a-menu>

          <!-- 折叠按钮 -->
          <div class="sidebar-footer">
            <a-button type="text" block @click="collapsed = !collapsed" class="collapse-btn">
              <template #icon>
                <MenuFoldOutlined v-if="!collapsed" />
                <MenuUnfoldOutlined v-else />
              </template>
            </a-button>
          </div>
        </aside>

        <!-- Main Content -->
        <main class="app-content" :class="{ 'sidebar-collapsed': collapsed }">
          <router-view />
        </main>
      </div>
    </div>
  </a-config-provider>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { message } from 'ant-design-vue'
import {
  BellOutlined,
  DashboardOutlined,
  ScheduleOutlined,
  PlayCircleOutlined,
  CloudServerOutlined,
  MonitorOutlined,
  AlertOutlined,
  SettingOutlined,
  NodeIndexOutlined,
  UserOutlined,
  LogoutOutlined,
  DownOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined
} from '@ant-design/icons-vue'

// 同步加载用户信息，避免首次渲染时 currentUser 为 undefined
function loadUserFromStorage() {
  try {
    const userStr = localStorage.getItem('user')
    if (userStr) return JSON.parse(userStr)
  } catch (e) { /* ignore */ }
  return null
}

const router = useRouter()
const route = useRoute()
const collapsed = ref(false)
const selectedKeys = ref([route.path])
const currentUser = ref(loadUserFromStorage())
const alertCount = ref(0)

const themeConfig = {
  token: {
    colorPrimary: '#1890ff',
    borderRadius: 6
  }
}

const isLoggedIn = computed(() => !!localStorage.getItem('token'))

const userInitials = computed(() => {
  if (!currentUser.value?.username) return 'A'
  return currentUser.value.username.charAt(0).toUpperCase()
})

const handleMenuClick = ({ key }) => {
  router.push(key)
}

const handleLogout = () => {
  localStorage.removeItem('token')
  localStorage.removeItem('user')
  message.success('已退出登录')
  router.replace('/login')
}

onMounted(() => {
  // 从 localStorage 恢复用户信息
  try {
    const userStr = localStorage.getItem('user')
    if (userStr) {
      currentUser.value = JSON.parse(userStr)
    }
  } catch (e) {
    // ignore
  }
})
</script>

<style scoped>
.app-layout {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

.app-header {
  height: 56px;
  background: #fff;
  border-bottom: 1px solid #f0f0f0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 24px;
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  z-index: 100;
  box-shadow: 0 1px 4px rgba(0, 21, 41, 0.08);
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.logo-text {
  font-size: 16px;
  font-weight: 600;
  color: #1a1a1a;
}

.header-right {
  display: flex;
  align-items: center;
  gap: 16px;
}

.header-icon {
  font-size: 18px;
  color: #595959;
  cursor: pointer;
  transition: color 0.2s;
}

.header-icon:hover {
  color: #1890ff;
}

.notification-badge {
  cursor: pointer;
}

.user-info {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  padding: 4px 12px;
  border-radius: 8px;
  transition: background 0.2s;
}

.user-info:hover {
  background: #f5f5f5;
}

.user-meta {
  display: flex;
  flex-direction: column;
  line-height: 1.3;
}

.username {
  font-size: 13px;
  font-weight: 500;
  color: #1a1a1a;
}

.user-role {
  font-size: 11px;
  color: #8c8c8c;
}

.dropdown-arrow {
  font-size: 10px;
  color: #bfbfbf;
  margin-left: 2px;
}

.app-body {
  display: flex;
  margin-top: 56px;
  min-height: calc(100vh - 56px);
}

.app-sidebar {
  width: 220px;
  background: #fff;
  border-right: 1px solid #f0f0f0;
  position: fixed;
  top: 56px;
  left: 0;
  bottom: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  transition: width 0.2s;
  z-index: 50;
}

.app-sidebar :deep(.ant-menu) {
  border-right: none;
  flex: 1;
}

.sidebar-footer {
  border-top: 1px solid #f0f0f0;
  padding: 8px;
}

.collapse-btn {
  color: #595959;
}

.app-content {
  flex: 1;
  margin-left: 220px;
  padding: 24px;
  min-height: calc(100vh - 56px);
  background: #f0f2f5;
  transition: margin-left 0.2s;
}

/* 响应式 */
@media (max-width: 768px) {
  .app-sidebar {
    display: none;
  }

  .app-content {
    margin-left: 0;
  }
}
</style>
