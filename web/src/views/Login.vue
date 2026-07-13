<template>
  <div class="login-page">
    <div class="login-container">
      <!-- 左侧品牌区 -->
      <div class="login-brand">
        <div class="brand-content">
          <div class="brand-logo">
            <svg width="56" height="56" viewBox="0 0 28 28" fill="none">
              <rect width="28" height="28" rx="6" fill="#1890ff"/>
              <path d="M7 14h14M14 7v14M10 10l8 8M18 10l-8 8" stroke="white" stroke-width="2" stroke-linecap="round"/>
            </svg>
          </div>
          <h1 class="brand-title">蜂巢任务调度平台</h1>
          <p class="brand-subtitle">Hive Scheduler — 分布式任务调度解决方案</p>
          <div class="brand-features">
            <div class="feature-item">
              <CheckCircleFilled class="feature-icon" />
              <span>高可用分布式架构</span>
            </div>
            <div class="feature-item">
              <CheckCircleFilled class="feature-icon" />
              <span>支持 Cron / 周期 / 一次性任务</span>
            </div>
            <div class="feature-item">
              <CheckCircleFilled class="feature-icon" />
              <span>多语言执行器支持</span>
            </div>
            <div class="feature-item">
              <CheckCircleFilled class="feature-icon" />
              <span>实时监控与告警</span>
            </div>
          </div>
        </div>
        <div class="brand-footer">
          <span class="version-tag">v2.0.0</span>
        </div>
      </div>

      <!-- 右侧登录表单 -->
      <div class="login-form-wrapper">
        <div class="login-form">
          <div class="form-header">
            <h2>用户登录</h2>
            <p>欢迎回来，请输入您的账号信息</p>
          </div>

          <a-form
            ref="formRef"
            :model="formState"
            :rules="rules"
            layout="vertical"
            @finish="handleLogin"
          >
            <a-form-item name="username">
              <a-input v-model:value="formState.username" size="large" placeholder="请输入用户名" autocomplete="username">
                <template #prefix>
                  <UserOutlined class="input-icon" />
                </template>
              </a-input>
            </a-form-item>

            <a-form-item name="password">
              <a-input-password
                v-model:value="formState.password"
                size="large"
                placeholder="请输入密码"
                autocomplete="current-password"
              >
                <template #prefix>
                  <LockOutlined class="input-icon" />
                </template>
              </a-input-password>
            </a-form-item>

            <a-form-item>
              <a-checkbox v-model:checked="formState.remember">
                记住登录状态
              </a-checkbox>
            </a-form-item>

            <a-form-item>
              <a-button
                type="primary"
                html-type="submit"
                size="large"
                block
                :loading="loading"
              >
                登 录
              </a-button>
            </a-form-item>
          </a-form>

          <a-divider>
            <span class="divider-text">默认演示账号</span>
          </a-divider>

          <div class="demo-hint">
            <code>admin</code> / <code>hive123456</code>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { UserOutlined, LockOutlined, CheckCircleFilled } from '@ant-design/icons-vue'
import { authAPI } from '../api'

const router = useRouter()
const formRef = ref()
const loading = ref(false)

const formState = reactive({
  username: '',
  password: '',
  remember: true
})

const rules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' }
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 6, message: '密码至少6位', trigger: 'blur' }
  ]
}

const handleLogin = async () => {
  loading.value = true
  try {
    const res = await authAPI.login({
      username: formState.username,
      password: formState.password
    })

    // 保存 token 和用户信息
    const user = res.user || { username: formState.username }
    localStorage.setItem('token', res.token)
    localStorage.setItem('user', JSON.stringify(user))

    message.success(`欢迎回来，${user.username || '用户'}！`)
    router.replace('/dashboard')
  } catch (err) {
    message.error(err.message || '登录失败，请检查账号密码')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.login-page {
  min-height: 100vh;
  background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
  display: flex;
  align-items: center;
  justify-content: center;
}

.login-container {
  display: flex;
  width: 960px;
  max-width: 95vw;
  background: #fff;
  border-radius: 16px;
  overflow: hidden;
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.3);
}

/* 左侧品牌区 */
.login-brand {
  width: 400px;
  background: linear-gradient(160deg, #1890ff 0%, #096dd9 100%);
  padding: 48px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  flex-shrink: 0;
}

.brand-content {
  color: #fff;
}

.brand-logo {
  margin-bottom: 24px;
}

.brand-logo svg {
  width: 56px;
  height: 56px;
}

.brand-title {
  font-size: 28px;
  font-weight: 700;
  color: #fff;
  margin: 0 0 8px;
  line-height: 1.3;
}

.brand-subtitle {
  font-size: 14px;
  color: rgba(255, 255, 255, 0.75);
  margin: 0 0 40px;
}

.brand-features {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.feature-item {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
  color: rgba(255, 255, 255, 0.9);
}

.feature-icon {
  color: #52c41a;
  font-size: 16px;
}

.brand-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.version-tag {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.6);
  background: rgba(255, 255, 255, 0.15);
  padding: 4px 12px;
  border-radius: 12px;
}

/* 右侧表单区 */
.login-form-wrapper {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 48px;
}

.login-form {
  width: 320px;
}

.form-header {
  margin-bottom: 32px;
  text-align: center;
}

.form-header h2 {
  font-size: 24px;
  font-weight: 600;
  color: #1a1a1a;
  margin: 0 0 8px;
}

.form-header p {
  font-size: 14px;
  color: #8c8c8c;
  margin: 0;
}

.input-icon {
  color: #bfbfbf;
}

.demo-hint {
  text-align: center;
  font-size: 13px;
  color: #8c8c8c;
  background: #fafafa;
  padding: 12px;
  border-radius: 8px;
}

.demo-hint code {
  background: #f0f0f0;
  padding: 2px 8px;
  border-radius: 4px;
  font-family: 'Monaco', 'Menlo', monospace;
  color: #1890ff;
}

.divider-text {
  font-size: 12px;
  color: #bfbfbf;
}

/* 响应式 */
@media (max-width: 768px) {
  .login-brand {
    display: none;
  }

  .login-container {
    width: 420px;
  }

  .login-form-wrapper {
    padding: 32px;
  }
}
</style>
