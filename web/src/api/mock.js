/**
 * Mock API - 模拟后端API响应
 * 在无后端时提供前端开发所需的数据
 */

import axios from 'axios'
import MockAdapter from 'axios-mock-adapter'

const mock = new MockAdapter(axios, { delayResponse: 300 })

// ============================================
// 认证相关
// ============================================
mock.onPost('/api/v1/auth/login').reply((config) => {
  const { username, password } = JSON.parse(config.data)
  if (username === 'admin' && password === 'hive123456') {
    return [200, {
      code: 0,
      data: {
        token: 'mock-jwt-token-' + Date.now(),
        user: { id: 1, username: 'admin', role: 'admin', name: '管理员' }
      }
    }]
  }
  return [401, { code: 401, message: '用户名或密码错误' }]
})

mock.onPost('/api/v1/auth/logout').reply(200, { code: 0, message: '退出成功' })
mock.onGet('/api/v1/auth/me').reply(200, {
  code: 0,
  data: { id: 1, username: 'admin', role: 'admin', name: '管理员' }
})

// ============================================
// 统计相关
// ============================================
mock.onGet('/api/v1/stats/dashboard').reply(200, {
  code: 0,
  data: {
    todayTasks: 12345,
    todayTasksChange: 12.5,
    runningTasks: 156,
    runningTasksChange: -3.2,
    successRate: 99.2,
    successRateChange: 0.3,
    onlineExecutors: 18,
    totalExecutors: 20,
    // 任务趋势（7天）
    taskTrend: [
      { date: '07-03', count: 8500 },
      { date: '07-04', count: 9200 },
      { date: '07-05', count: 7500 },
      { date: '07-06', count: 10800 },
      { date: '07-07', count: 9500 },
      { date: '07-08', count: 6200 },
      { date: '07-09', count: 12345 }
    ],
    // 任务类型分布
    taskTypeDist: [
      { type: 'Shell', count: 4200, percent: 35 },
      { type: 'HTTP', count: 3360, percent: 28 },
      { type: 'Java', count: 2400, percent: 20 },
      { type: 'Python', count: 1440, percent: 12 },
      { type: 'SQL', count: 600, percent: 5 }
    ]
  }
})

mock.onGet('/api/v1/stats/task-trend').reply(200, {
  code: 0,
  data: [
    { date: '07-03', count: 8500 },
    { date: '07-04', count: 9200 },
    { date: '07-05', count: 7500 },
    { date: '07-06', count: 10800 },
    { date: '07-07', count: 9500 },
    { date: '07-08', count: 6200 },
    { date: '07-09', count: 12345 }
  ]
})

mock.onGet('/api/v1/stats/executor-load').reply(200, {
  code: 0,
  data: [
    { executorId: 'exec-01', name: '执行器-01', load: 45, cpu: 78, memory: 62, todayCount: 1234, avgDuration: 320 },
    { executorId: 'exec-02', name: '执行器-02', load: 60, cpu: 45, memory: 85, todayCount: 980, avgDuration: 580 },
    { executorId: 'exec-03', name: '执行器-03', load: 85, cpu: 92, memory: 70, todayCount: 456, avgDuration: 120 },
    { executorId: 'exec-04', name: '执行器-04', load: 20, cpu: 15, memory: 40, todayCount: 2100, avgDuration: 89 },
    { executorId: 'exec-05', name: '执行器-05', load: 0, cpu: 0, memory: 0, todayCount: 0, avgDuration: 0 }
  ]
})

// ============================================
// 任务相关
// ============================================
const mockTasks = [
  { id: 1, name: '数据同步-订单表', description: '同步订单数据到数据仓库', type: 'shell', priority: 1, scheduleType: 'cron', cron: '0 30 2 * * *', timeout: 3600, maxInstances: 1, enabled: true, nextRun: '2026-07-10 02:30:00', retryEnabled: true, maxRetries: 3, createdAt: '2026-06-01 10:00:00' },
  { id: 2, name: '报表生成-日报', description: '生成每日销售报表', type: 'python', priority: 2, scheduleType: 'cron', cron: '0 0 9 * * *', timeout: 7200, maxInstances: 1, enabled: true, nextRun: '2026-07-10 09:00:00', retryEnabled: true, maxRetries: 2, createdAt: '2026-06-02 10:00:00' },
  { id: 3, name: '库存同步', description: '同步库存数据', type: 'http', priority: 0, scheduleType: 'interval', interval: 300, timeout: 60, maxInstances: 3, enabled: true, nextRun: '每5分钟', retryEnabled: false, maxRetries: 0, createdAt: '2026-06-03 10:00:00' },
  { id: 4, name: '数据库备份', description: '每日数据库全量备份', type: 'sql', priority: 0, scheduleType: 'cron', cron: '0 0 3 * * *', timeout: 10800, maxInstances: 1, enabled: false, nextRun: '2026-07-10 03:00:00', retryEnabled: true, maxRetries: 1, createdAt: '2026-06-04 10:00:00' },
  { id: 5, name: '日志采集', description: '采集应用日志到ES', type: 'java', priority: 2, scheduleType: 'interval', interval: 600, timeout: 300, maxInstances: 2, enabled: true, nextRun: '每10分钟', retryEnabled: true, maxRetries: 3, createdAt: '2026-06-05 10:00:00' },
  { id: 6, name: '用户行为分析', description: '用户行为数据分析任务', type: 'python', priority: 1, scheduleType: 'cron', cron: '0 0 */4 * * *', timeout: 3600, maxInstances: 1, enabled: true, nextRun: '2026-07-10 12:00:00', retryEnabled: true, maxRetries: 2, createdAt: '2026-06-06 10:00:00' },
  { id: 7, name: '支付对账', description: '每日支付对账任务', type: 'shell', priority: 0, scheduleType: 'cron', cron: '0 0 1 * * *', timeout: 1800, maxInstances: 1, enabled: true, nextRun: '2026-07-10 01:00:00', retryEnabled: true, maxRetries: 3, createdAt: '2026-06-07 10:00:00' }
]

mock.onGet('/api/v1/tasks').reply((config) => {
  const { page = 1, pageSize = 10, type, status, search } = config.params || {}
  let filtered = [...mockTasks]
  if (search) filtered = filtered.filter(t => t.name.includes(search))
  if (type) filtered = filtered.filter(t => t.type === type)
  if (status === 'enabled') filtered = filtered.filter(t => t.enabled)
  if (status === 'paused') filtered = filtered.filter(t => !t.enabled)
  const start = (page - 1) * pageSize
  const end = start + pageSize
  return [200, {
    code: 0,
    data: {
      list: filtered.slice(start, end),
      total: filtered.length,
      page,
      pageSize
    }
  }]
})

mock.onGet(/\/api\/v1\/tasks\/\d+/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const task = mockTasks.find(t => t.id === id)
  if (task) return [200, { code: 0, data: task }]
  return [404, { code: 404, message: '任务不存在' }]
})

mock.onPost('/api/v1/tasks').reply((config) => {
  const data = JSON.parse(config.data)
  const newTask = { id: mockTasks.length + 1, ...data, createdAt: new Date().toISOString() }
  mockTasks.push(newTask)
  return [200, { code: 0, data: newTask, message: '创建成功' }]
})

mock.onPut(/\/api\/v1\/tasks\/\d+/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const idx = mockTasks.findIndex(t => t.id === id)
  if (idx !== -1) {
    mockTasks[idx] = { ...mockTasks[idx], ...JSON.parse(config.data) }
    return [200, { code: 0, data: mockTasks[idx], message: '更新成功' }]
  }
  return [404, { code: 404, message: '任务不存在' }]
})

mock.onDelete(/\/api\/v1\/tasks\/\d+/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const idx = mockTasks.findIndex(t => t.id === id)
  if (idx !== -1) { mockTasks.splice(idx, 1); return [200, { code: 0, message: '删除成功' }] }
  return [404, { code: 404, message: '任务不存在' }]
})

mock.onPost(/\/api\/v1\/tasks\/\d+\/execute/).reply(200, {
  code: 0,
  data: { executionId: 'ins_' + Date.now() },
  message: '任务已触发'
})

mock.onPost(/\/api\/v1\/tasks\/\d+\/pause/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const task = mockTasks.find(t => t.id === id)
  if (task) { task.enabled = false; return [200, { code: 0, message: '任务已暂停' }] }
  return [404, { code: 404, message: '任务不存在' }]
})

mock.onPost(/\/api\/v1\/tasks\/\d+\/resume/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const task = mockTasks.find(t => t.id === id)
  if (task) { task.enabled = true; return [200, { code: 0, message: '任务已恢复' }] }
  return [404, { code: 404, message: '任务不存在' }]
})

// ============================================
// 执行器相关
// ============================================
const mockExecutors = [
  { id: 'exec-01', name: '执行器-01', type: 'shell', ip: '10.0.1.101', status: 'online', load: 45, cpu: 78, memory: 62, labels: { env: 'prod', team: 'ops' }, lastHeartbeat: '2026-07-09 14:40:00', registeredAt: '2026-06-24 10:00:00', todayCount: 1234, avgDuration: '320ms' },
  { id: 'exec-02', name: '执行器-02', type: 'java', ip: '10.0.1.102', status: 'online', load: 60, cpu: 45, memory: 85, labels: { env: 'prod', gpu: 'true' }, lastHeartbeat: '2026-07-09 14:40:00', registeredAt: '2026-06-24 10:00:00', todayCount: 980, avgDuration: '580ms' },
  { id: 'exec-03', name: '执行器-03', type: 'http', ip: '10.0.1.103', status: 'busy', load: 85, cpu: 92, memory: 70, labels: { env: 'prod' }, lastHeartbeat: '2026-07-09 14:40:00', registeredAt: '2026-06-24 10:00:00', todayCount: 456, avgDuration: '120ms' },
  { id: 'exec-04', name: '执行器-04', type: 'python', ip: '10.0.1.104', status: 'online', load: 20, cpu: 15, memory: 40, labels: { env: 'staging' }, lastHeartbeat: '2026-07-09 14:40:00', registeredAt: '2026-06-24 10:00:00', todayCount: 2100, avgDuration: '89ms' },
  { id: 'exec-05', name: '执行器-05', type: 'shell', ip: '10.0.1.105', status: 'offline', load: 0, cpu: 0, memory: 0, labels: { env: 'dev' }, lastHeartbeat: '2026-07-09 12:00:00', registeredAt: '2026-06-24 10:00:00', todayCount: 0, avgDuration: '-' }
]

mock.onGet('/api/v1/executors').reply((config) => {
  const { status, search } = config.params || {}
  let filtered = [...mockExecutors]
  if (status && status !== 'all') filtered = filtered.filter(e => e.status === status)
  if (search) filtered = filtered.filter(e => e.name.includes(search) || e.id.includes(search))
  return [200, { code: 0, data: filtered }]
})

mock.onGet(/\/api\/v1\/executors\/\w+/).reply((config) => {
  const id = config.url.split('/').pop()
  const executor = mockExecutors.find(e => e.id === id)
  if (executor) return [200, { code: 0, data: executor }]
  return [404, { code: 404, message: '执行器不存在' }]
})

// ============================================
// 执行记录相关
// ============================================
const mockExecutions = [
  { id: 'ins_001', taskId: 1, taskName: '数据同步-订单表', status: 'success', triggerType: 'cron', executorId: 'exec-05', startTime: '2026-07-09 14:30:00', endTime: '2026-07-09 14:30:12', duration: '12.3s' },
  { id: 'ins_002', taskId: 2, taskName: '报表生成-日报', status: 'running', triggerType: 'cron', executorId: 'exec-08', startTime: '2026-07-09 14:28:15', endTime: null, duration: '45s' },
  { id: 'ins_003', taskId: 3, taskName: '库存同步', status: 'failed', triggerType: 'interval', executorId: 'exec-03', startTime: '2026-07-09 14:25:00', endTime: '2026-07-09 14:25:03', duration: '3.2s', errorMsg: 'Connection timeout' },
  { id: 'ins_004', taskId: 5, taskName: '日志采集', status: 'success', triggerType: 'interval', executorId: 'exec-02', startTime: '2026-07-09 14:20:00', endTime: '2026-07-09 14:20:08', duration: '8.1s' },
  { id: 'ins_005', taskId: 4, taskName: '数据库备份', status: 'pending', triggerType: 'manual', executorId: null, startTime: '2026-07-09 14:15:00', endTime: null, duration: null },
  { id: 'ins_006', taskId: 1, taskName: '数据同步-订单表', status: 'success', triggerType: 'manual', executorId: 'exec-05', startTime: '2026-07-09 13:00:00', endTime: '2026-07-09 13:00:15', duration: '15.1s' },
  { id: 'ins_007', taskId: 6, taskName: '用户行为分析', status: 'failed', triggerType: 'cron', executorId: 'exec-04', startTime: '2026-07-09 12:00:00', endTime: '2026-07-09 12:30:00', duration: '30m', errorMsg: 'Memory limit exceeded' },
  { id: 'ins_008', taskId: 7, taskName: '支付对账', status: 'success', triggerType: 'cron', executorId: 'exec-01', startTime: '2026-07-09 01:00:00', endTime: '2026-07-09 01:15:30', duration: '15m30s' }
]

mock.onGet('/api/v1/executions').reply((config) => {
  const { page = 1, pageSize = 10, status, type, search } = config.params || {}
  let filtered = [...mockExecutions]
  if (status) filtered = filtered.filter(e => e.status === status)
  if (type) filtered = filtered.filter(e => e.triggerType === type)
  if (search) filtered = filtered.filter(e => e.taskName.includes(search))
  const start = (page - 1) * pageSize
  return [200, {
    code: 0,
    data: { list: filtered.slice(start, start + pageSize), total: filtered.length, page, pageSize }
  }]
})

mock.onGet(/\/api\/v1\/executions\/\w+/).reply((config) => {
  const id = config.url.split('/').pop()
  const execution = mockExecutions.find(e => e.id === id)
  if (execution) {
    return [200, {
      code: 0,
      data: {
        ...execution,
        logs: [
          { time: '14:45:00', level: 'INFO', msg: '任务开始执行' },
          { time: '14:45:01', level: 'INFO', msg: '加载配置: /etc/task/config.yaml' },
          { time: '14:45:02', level: 'INFO', msg: '连接数据库: mysql://db.internal:3306' },
          { time: '14:45:05', level: 'INFO', msg: '查询数据: SELECT * FROM orders' },
          { time: '14:45:10', level: 'SUCCESS', msg: '数据处理完成: 1234 条记录' },
          { time: '14:45:15', level: 'INFO', msg: '生成文件: /data/output.csv' },
          { time: '14:45:20', level: 'SUCCESS', msg: '任务执行成功' }
        ]
      }
    }]
  }
  return [404, { code: 404, message: '执行记录不存在' }]
})

mock.onPost(/\/api\/v1\/executions\/\w+\/retry/).reply(200, {
  code: 0,
  data: { executionId: 'ins_' + Date.now() },
  message: '重新执行已触发'
})

mock.onPost(/\/api\/v1\/executions\/\w+\/cancel/).reply(200, {
  code: 0,
  message: '执行已取消'
})

// ============================================
// 告警相关
// ============================================
const mockAlertRules = [
  { id: 1, name: '任务失败率告警', description: '当任务失败率超过阈值时触发', severity: 'critical', metric: 'task_failure_rate', operator: '>', threshold: 10, duration: 5, channels: ['dingtalk', 'email'], enabled: true, createdAt: '2026-06-01 10:00:00' },
  { id: 2, name: '执行器负载过高', description: '执行器负载超过80%持续5分钟', severity: 'warning', metric: 'executor_load', operator: '>', threshold: 80, duration: 5, channels: ['dingtalk'], enabled: true, createdAt: '2026-06-02 10:00:00' },
  { id: 3, name: '调度延迟告警', description: '调度延迟超过1秒', severity: 'warning', metric: 'schedule_delay', operator: '>', threshold: 1000, duration: 3, channels: ['wechat'], enabled: true, createdAt: '2026-06-03 10:00:00' },
  { id: 4, name: '任务超时告警', description: '任务超时次数过多', severity: 'warning', metric: 'task_timeout', operator: '>', threshold: 5, duration: 10, channels: ['email'], enabled: false, createdAt: '2026-06-04 10:00:00' }
]

mock.onGet('/api/v1/alerts').reply((config) => {
  const { status } = config.params || {}
  let filtered = [...mockAlertRules]
  if (status === 'enabled') filtered = filtered.filter(r => r.enabled)
  if (status === 'disabled') filtered = filtered.filter(r => !r.enabled)
  return [200, { code: 0, data: filtered }]
})

mock.onPost('/api/v1/alerts').reply((config) => {
  const data = JSON.parse(config.data)
  const newRule = { id: mockAlertRules.length + 1, ...data, createdAt: new Date().toISOString() }
  mockAlertRules.push(newRule)
  return [200, { code: 0, data: newRule, message: '创建成功' }]
})

mock.onPut(/\/api\/v1\/alerts\/\d+/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const idx = mockAlertRules.findIndex(r => r.id === id)
  if (idx !== -1) {
    mockAlertRules[idx] = { ...mockAlertRules[idx], ...JSON.parse(config.data) }
    return [200, { code: 0, data: mockAlertRules[idx], message: '更新成功' }]
  }
  return [404, { code: 404, message: '规则不存在' }]
})

mock.onDelete(/\/api\/v1\/alerts\/\d+/).reply((config) => {
  const id = parseInt(config.url.split('/').pop())
  const idx = mockAlertRules.findIndex(r => r.id === id)
  if (idx !== -1) { mockAlertRules.splice(idx, 1); return [200, { code: 0, message: '删除成功' }] }
  return [404, { code: 404, message: '规则不存在' }]
})

console.log('[Mock API] 模拟API已启用，前端运行在Mock模式')
