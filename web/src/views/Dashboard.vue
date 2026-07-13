<template>
  <div class="dashboard">
    <!-- 页面标题 -->
    <div class="page-header">
      <h1 class="page-title">概览</h1>
      <a-space>
        <a-select v-model:value="timeRange" style="width: 120px">
          <a-select-option value="7">近7天</a-select-option>
          <a-select-option value="14">近14天</a-select-option>
          <a-select-option value="30">近30天</a-select-option>
        </a-select>
        <a-button type="primary" @click="refreshData">
          <template #icon><ReloadOutlined /></template>
          刷新
        </a-button>
      </a-space>
    </div>

    <!-- 统计卡片 -->
    <a-row :gutter="[16, 16]" class="stat-cards">
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon blue">
            <ScheduleOutlined />
          </div>
          <div class="stat-content">
            <div class="stat-label">今日任务</div>
            <div class="stat-value">12,345</div>
            <div class="stat-change up">↑ 12.5% 较昨日</div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon green">
            <PlayCircleOutlined />
          </div>
          <div class="stat-content">
            <div class="stat-label">运行中任务</div>
            <div class="stat-value">156</div>
            <div class="stat-change down">↓ 3.2% 较昨日</div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon orange">
            <CheckCircleOutlined />
          </div>
          <div class="stat-content">
            <div class="stat-label">执行成功率</div>
            <div class="stat-value">99.2%</div>
            <div class="stat-change up">↑ 0.3% 较昨日</div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :sm="12" :lg="6">
        <div class="stat-card">
          <div class="stat-icon purple">
            <CloudServerOutlined />
          </div>
          <div class="stat-content">
            <div class="stat-label">执行器在线</div>
            <div class="stat-value">18/20</div>
            <div class="stat-change">正常</div>
          </div>
        </div>
      </a-col>
    </a-row>

    <!-- 图表区域 -->
    <a-row :gutter="[16, 16]" class="chart-row">
      <a-col :xs="24" :lg="12">
        <div class="page-card chart-card">
          <div class="card-header">
            <span class="card-title">任务执行趋势 (近7天)</span>
          </div>
          <div class="chart-content">
            <div class="bar-chart">
              <div class="bar-item" v-for="(item, index) in trendData" :key="index">
                <div class="bar-value">{{ item.value }}</div>
                <div class="bar" :style="{ height: (item.value / maxTrendValue * 160) + 'px' }"></div>
                <div class="bar-label">{{ item.day }}</div>
              </div>
            </div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :lg="12">
        <div class="page-card chart-card">
          <div class="card-header">
            <span class="card-title">执行器负载分布</span>
          </div>
          <div class="chart-content">
            <div class="bar-chart">
              <div class="bar-item" v-for="(item, index) in loadData" :key="index">
                <div class="bar-value">{{ item.load }}%</div>
                <div class="bar" :style="{ height: (item.load / 100 * 160) + 'px', background: getLoadColor(item.load) }"></div>
                <div class="bar-label">{{ item.name }}</div>
              </div>
            </div>
          </div>
        </div>
      </a-col>
    </a-row>

    <a-row :gutter="[16, 16]" class="chart-row">
      <a-col :xs="24" :lg="12">
        <div class="page-card chart-card">
          <div class="card-header">
            <span class="card-title">任务类型分布</span>
          </div>
          <div class="chart-content pie-content">
            <div class="pie-chart-wrapper">
              <div class="pie-chart">
                <svg viewBox="0 0 100 100" class="pie-svg">
                  <circle v-for="(segment, index) in pieSegments" :key="index"
                    cx="50" cy="50" r="40"
                    fill="transparent"
                    :stroke="segment.color"
                    stroke-width="20"
                    :stroke-dasharray="segment.dashArray"
                    :stroke-dashoffset="segment.offset"
                    :style="{ transform: 'rotate(-90deg)', transformOrigin: '50% 50%' }"
                  />
                </svg>
                <div class="pie-center">
                  <div class="pie-total">6</div>
                  <div class="pie-total-label">类型</div>
                </div>
              </div>
            </div>
            <div class="pie-legend">
              <div class="legend-item" v-for="item in taskTypeData" :key="item.type">
                <span class="legend-dot" :style="{ background: item.color }"></span>
                <span class="legend-name">{{ item.type }}</span>
                <span class="legend-value">{{ item.percent }}%</span>
              </div>
            </div>
          </div>
        </div>
      </a-col>
      <a-col :xs="24" :lg="12">
        <div class="page-card chart-card">
          <div class="card-header">
            <span class="card-title">任务执行耗时 Top5</span>
          </div>
          <div class="chart-content">
            <div class="top-list">
              <div class="top-item" v-for="(item, index) in topTasks" :key="index">
                <div class="top-rank">{{ index + 1 }}</div>
                <div class="top-info">
                  <div class="top-name">{{ item.name }}</div>
                  <div class="top-meta">
                    <a-tag :color="getTypeColor(item.type)" size="small">{{ item.type }}</a-tag>
                    <span class="top-executor">{{ item.executor }}</span>
                  </div>
                </div>
                <div class="top-duration">{{ item.duration }}s</div>
              </div>
            </div>
          </div>
        </div>
      </a-col>
    </a-row>

    <!-- 最近执行记录 -->
    <div class="page-card">
      <div class="card-header">
        <span class="card-title">最近执行记录</span>
        <a-button type="link" @click="$router.push('/executions')">查看更多</a-button>
      </div>
      <a-table
        :columns="executionColumns"
        :data-source="recentExecutions"
        :pagination="false"
        size="small"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <TaskStatusBadge :status="record.status" />
          </template>
          <template v-if="column.key === 'taskName'">
            <a @click="$router.push(`/executions/${record.id}`)" class="task-link">{{ record.taskName }}</a>
          </template>
          <template v-if="column.key === 'duration'">
            {{ record.status === 'RUNNING' ? record.elapsed + 's' : record.duration + 's' }}
          </template>
        </template>
      </a-table>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import {
  ScheduleOutlined,
  PlayCircleOutlined,
  CheckCircleOutlined,
  CloudServerOutlined,
  ReloadOutlined
} from '@ant-design/icons-vue'
import TaskStatusBadge from '../components/TaskStatusBadge.vue'
import { statsAPI } from '../api'

const timeRange = ref('7')

const trendData = ref([
  { day: '周一', value: 10200 },
  { day: '周二', value: 11500 },
  { day: '周三', value: 10800 },
  { day: '周四', value: 12300 },
  { day: '周五', value: 13100 },
  { day: '周六', value: 9800 },
  { day: '周日', value: 8600 }
])

const maxTrendValue = computed(() => Math.max(...trendData.value.map(d => d.value)))

const loadData = ref([
  { name: 'exec-01', load: 45 },
  { name: 'exec-02', load: 78 },
  { name: 'exec-03', load: 23 },
  { name: 'exec-04', load: 91 },
  { name: 'exec-05', load: 56 },
  { name: 'exec-06', load: 34 }
])

const getLoadColor = (load) => {
  if (load >= 80) return 'linear-gradient(180deg, #ff4d4f 0%, #ff7875 100%)'
  if (load >= 60) return 'linear-gradient(180deg, #fa8c16 0%, #ffc53d 100%)'
  return 'linear-gradient(180deg, #1890ff 0%, #69c0ff 100%)'
}

const taskTypeData = ref([
  { type: 'Shell', percent: 35, color: '#1890ff' },
  { type: 'HTTP', percent: 28, color: '#52c41a' },
  { type: 'Java', percent: 20, color: '#722ed1' },
  { type: 'Python', percent: 12, color: '#fa8c16' },
  { type: 'SQL', percent: 5, color: '#eb2f96' }
])

const pieSegments = computed(() => {
  let offset = 0
  return taskTypeData.value.map(item => {
    const dashArray = `${item.percent * 2.51} 251.2`
    const segment = { ...item, dashArray, offset: -offset }
    offset += item.percent * 2.51
    return segment
  })
})

const topTasks = ref([
  { name: '数据同步-订单表', type: 'Shell', executor: 'exec-03', duration: 45.2 },
  { name: '报表生成-日报', type: 'Python', executor: 'exec-05', duration: 32.1 },
  { name: '日志清洗任务', type: 'Java', executor: 'exec-02', duration: 28.5 },
  { name: '库存同步-商品', type: 'HTTP', executor: 'exec-04', duration: 21.3 },
  { name: '数据库备份', type: 'SQL', executor: 'exec-01', duration: 18.7 }
])

const getTypeColor = (type) => {
  const colors = { Shell: 'blue', HTTP: 'green', Java: 'purple', Python: 'orange', SQL: 'magenta' }
  return colors[type] || 'default'
}

const executionColumns = [
  { title: '任务名称', key: 'taskName', dataIndex: 'taskName' },
  { title: '类型', key: 'type', dataIndex: 'type', width: 80 },
  { title: '状态', key: 'status', width: 100 },
  { title: '执行器', key: 'executor', dataIndex: 'executor', width: 100 },
  { title: '开始时间', key: 'startTime', dataIndex: 'startTime', width: 160 },
  { title: '耗时', key: 'duration', width: 80 }
]

// 统计数据
const stats = ref({
  todayTasks: 0, todayTasksChange: 0,
  runningTasks: 0, runningTasksChange: 0,
  successRate: 0, successRateChange: 0,
  onlineExecutors: 0, totalExecutors: 0
})

const loadStats = async () => {
  try {
    const res = await statsAPI.dashboard()
    const d = res.data
    stats.value = {
      todayTasks: d.todayTasks, todayTasksChange: d.todayTasksChange,
      runningTasks: d.runningTasks, runningTasksChange: d.runningTasksChange,
      successRate: d.successRate, successRateChange: d.successRateChange,
      onlineExecutors: d.onlineExecutors, totalExecutors: d.totalExecutors
    }
    // 趋势数据
    trendData.value = d.taskTrend.map(t => ({ day: t.date, value: t.count }))
    // 类型分布
    taskTypeData.value = d.taskTypeDist.map((t, i) => {
      const colors = ['#1890ff', '#52c41a', '#fa8c16', '#722ed1', '#eb2f96']
      return { type: t.type, percent: t.percent, color: colors[i % colors.length] }
    })
  } catch (e) {
    console.warn('加载统计数据失败，使用Mock数据')
  }
}

onMounted(() => { loadStats() })

const recentExecutions = ref([
  { id: 'ins_001', taskName: '数据同步-订单表', type: 'Shell', status: 'SUCCESS', executor: 'exec-05', startTime: '2026-07-09 10:30:00', duration: 12.3 },
  { id: 'ins_002', taskName: '报表生成-日报', type: 'Python', status: 'RUNNING', executor: 'exec-08', startTime: '2026-07-09 10:28:15', duration: 45, elapsed: 45 },
  { id: 'ins_003', taskName: '库存同步-商品', type: 'HTTP', status: 'FAILED', executor: 'exec-03', startTime: '2026-07-09 10:25:00', duration: 3.2 },
  { id: 'ins_004', taskName: '日志采集-错误日志', type: 'Java', status: 'SUCCESS', executor: 'exec-02', startTime: '2026-07-09 10:20:00', duration: 8.1 },
  { id: 'ins_005', taskName: '数据库备份', type: 'SQL', status: 'PENDING', executor: 'exec-01', startTime: '2026-07-09 10:15:00', duration: 0 }
])

const refreshData = () => {
  // 刷新数据
  console.log('Refreshing data...')
}
</script>

<style scoped>
.dashboard {
  max-width: 1400px;
}

.stat-cards {
  margin-bottom: 16px;
}

.chart-row {
  margin-bottom: 16px;
}

.chart-card {
  height: 100%;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.card-title {
  font-size: 16px;
  font-weight: 600;
  color: #1a1a1a;
}

.chart-content {
  min-height: 220px;
}

.pie-content {
  display: flex;
  align-items: center;
  gap: 32px;
}

.pie-chart-wrapper {
  flex-shrink: 0;
}

.pie-chart {
  width: 160px;
  height: 160px;
  position: relative;
}

.pie-svg {
  width: 100%;
  height: 100%;
}

.pie-center {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  text-align: center;
}

.pie-total {
  font-size: 28px;
  font-weight: 600;
  color: #1a1a1a;
}

.pie-total-label {
  font-size: 12px;
  color: #8c8c8c;
}

.pie-legend {
  flex: 1;
}

.legend-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 0;
}

.legend-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
}

.legend-name {
  flex: 1;
  font-size: 14px;
  color: #1a1a1a;
}

.legend-value {
  font-size: 14px;
  font-weight: 500;
  color: #8c8c8c;
}

.top-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.top-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 0;
  border-bottom: 1px solid #f0f0f0;
}

.top-item:last-child {
  border-bottom: none;
}

.top-rank {
  width: 24px;
  height: 24px;
  background: #f5f5f5;
  border-radius: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  color: #8c8c8c;
}

.top-info {
  flex: 1;
}

.top-name {
  font-size: 14px;
  color: #1a1a1a;
  margin-bottom: 4px;
}

.top-meta {
  display: flex;
  align-items: center;
  gap: 8px;
}

.top-executor {
  font-size: 12px;
  color: #8c8c8c;
}

.top-duration {
  font-size: 14px;
  font-weight: 500;
  color: #1a1a1a;
}

.task-link {
  color: #1890ff;
  cursor: pointer;
}

.task-link:hover {
  text-decoration: underline;
}
</style>
