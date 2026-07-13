import axios from 'axios'

const API_BASE = '/api/v1'

const axiosInstance = axios.create({
  baseURL: API_BASE,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// 请求拦截器
axiosInstance.interceptors.request.use(
  config => {
    // 可以添加token等认证信息
    const token = localStorage.getItem('token')
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  error => Promise.reject(error)
)

// 响应拦截器
axiosInstance.interceptors.response.use(
  response => response.data,
  error => {
    const status = error.response?.status
    const data = error.response?.data

    // 401 未授权，跳转登录
    if (status === 401) {
      localStorage.removeItem('token')
      localStorage.removeItem('user')
      if (window.location.pathname !== '/login') {
        window.location.href = '/login'
      }
    }

    const message = data?.message || error.message || '请求失败'
    const err = new Error(message)
    err.status = status
    err.data = data
    return Promise.reject(err)
  }
)

// 认证 API
export const authAPI = {
  login: (data) => axiosInstance.post('/auth/login', data),
  logout: () => axiosInstance.post('/auth/logout'),
  me: () => axiosInstance.get('/auth/me')
}

// 任务API
export const taskAPI = {
  list: (params) => axiosInstance.get('/tasks', { params }),
  get: (id) => axiosInstance.get(`/tasks/${id}`),
  create: (data) => axiosInstance.post('/tasks', data),
  update: (id, data) => axiosInstance.put(`/tasks/${id}`, data),
  delete: (id) => axiosInstance.delete(`/tasks/${id}`),
  execute: (id) => axiosInstance.post(`/tasks/${id}/execute`),
  pause: (id) => axiosInstance.post(`/tasks/${id}/pause`),
  resume: (id) => axiosInstance.post(`/tasks/${id}/resume`)
}

// 执行器API
export const executorAPI = {
  list: (params) => axiosInstance.get('/executors', { params }),
  get: (id) => axiosInstance.get(`/executors/${id}`),
  getStats: (id) => axiosInstance.get(`/executors/${id}/stats`),
  updateLabels: (id, labels) => axiosInstance.put(`/executors/${id}/labels`, labels),
  disable: (id) => axiosInstance.post(`/executors/${id}/disable`),
  enable: (id) => axiosInstance.post(`/executors/${id}/enable`)
}

// 执行记录API
export const executionAPI = {
  list: (params) => axiosInstance.get('/executions', { params }),
  get: (id) => axiosInstance.get(`/executions/${id}`),
  logs: (id) => axiosInstance.get(`/executions/${id}/logs`),
  cancel: (id) => axiosInstance.post(`/executions/${id}/cancel`),
  retry: (id) => axiosInstance.post(`/executions/${id}/retry`)
}

// 告警API
export const alertAPI = {
  list: (params) => axiosInstance.get('/alerts', { params }),
  get: (id) => axiosInstance.get(`/alerts/${id}`),
  create: (data) => axiosInstance.post('/alerts', data),
  update: (id, data) => axiosInstance.put(`/alerts/${id}`, data),
  delete: (id) => axiosInstance.delete(`/alerts/${id}`),
  enable: (id) => axiosInstance.post(`/alerts/${id}/enable`),
  disable: (id) => axiosInstance.post(`/alerts/${id}/disable`)
}

// 统计API
export const statsAPI = {
  dashboard: () => axiosInstance.get('/stats/dashboard'),
  taskTrend: (days) => axiosInstance.get('/stats/task-trend', { params: { days } }),
  executorLoad: () => axiosInstance.get('/stats/executor-load')
}

export { axiosInstance }
