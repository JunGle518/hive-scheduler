<template>
  <div class="task-create">
    <div class="page-header">
      <h1 class="page-title">{{ isEdit ? '编辑任务' : '创建任务' }}</h1>
    </div>

    <a-spin :spinning="loading">
      <a-form ref="formRef" :model="form" :rules="rules" layout="vertical" class="task-form">

        <!-- 基础信息 -->
        <a-card title="基础信息" class="form-section">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="任务名称" name="name">
                <a-input v-model:value="form.name" placeholder="请输入任务名称" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="任务类型" name="taskType">
                <a-select v-model:value="form.taskType" placeholder="选择任务类型" :disabled="isEdit">
                  <a-select-option value="shell">🐚 Shell</a-select-option>
                  <a-select-option value="java">☕ Java</a-select-option>
                  <a-select-option value="python">🐍 Python</a-select-option>
                  <a-select-option value="http">🌐 HTTP</a-select-option>
                  <a-select-option value="sql">🗃️ SQL</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="描述" name="description">
                <a-textarea v-model:value="form.description" :rows="2" placeholder="任务描述" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- 调度配置 -->
        <a-card title="调度配置" class="form-section">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="调度方式" name="scheduleType">
                <a-radio-group v-model:value="form.scheduleType">
                  <a-radio value="cron">Cron</a-radio>
                  <a-radio value="interval">固定间隔</a-radio>
                  <a-radio value="once">一次性</a-radio>
                  <a-radio value="manual">手动</a-radio>
                </a-radio-group>
              </a-form-item>
            </a-col>
            <a-col :span="12" v-if="form.scheduleType === 'cron'">
              <a-form-item label="Cron表达式" name="cronExpression">
                <a-input v-model:value="form.cronExpression" placeholder="0 30 2 * * *">
                  <template #suffix>
                    <a-tooltip title="秒 分 时 日 月 周 例如: 0 30 2 * * * 表示每天2:30执行">
                      <QuestionCircleOutlined />
                    </a-tooltip>
                  </template>
                </a-input>
                <div class="cron-hint" v-if="nextRunTime">下次执行: {{ nextRunTime }}</div>
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16" v-if="form.scheduleType === 'interval'">
            <a-col :span="12">
              <a-form-item label="执行间隔(秒)" name="intervalSeconds">
                <a-input-number v-model:value="form.intervalSeconds" :min="1" style="width: 100%" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="时区" name="timezone">
                <a-select v-model:value="form.timezone">
                  <a-select-option value="Asia/Shanghai">Asia/Shanghai (GMT+8)</a-select-option>
                  <a-select-option value="UTC">UTC (GMT+0)</a-select-option>
                  <a-select-option value="America/New_York">America/New_York</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- ========== Shell 任务 ========== -->
        <a-card title="Shell 脚本" class="form-section" v-if="form.taskType === 'shell'">
          <a-form-item label="执行命令" name="command">
            <a-textarea
              v-model:value="form.command"
              :rows="8"
              placeholder="输入 Shell 命令，例如: bash /data/scripts/sync.sh"
              class="script-editor"
            />
          </a-form-item>
          <div class="script-vars">
            <span class="vars-label">支持变量:</span>
            <a-tag color="blue">${ETL_DATE}</a-tag>
            <a-tag color="blue">${ETL_LAST_RUN}</a-tag>
            <a-tag color="blue">${HIVE_TASK_ID}</a-tag>
          </div>
        </a-card>

        <!-- ========== Java 任务 ========== -->
        <a-card title="Java 执行配置" class="form-section" v-if="form.taskType === 'java'">
          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="JAR 包" name="jarFile">
                <a-upload
                  drag
                  :before-upload="handleJarUpload"
                  :file-list="jarFileList"
                  :max-count="1"
                  accept=".jar"
                  @remove="jarFileList = []"
                >
                  <p class="ant-upload-drag-icon">
                    <FileOutlined />
                  </p>
                  <p class="ant-upload-text">点击或拖拽上传 JAR 包</p>
                  <p class="ant-upload-hint">支持 .jar 文件，建议不超过 100MB</p>
                </a-upload>
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="Main Class" name="mainClass">
                <a-input v-model:value="form.mainClass" placeholder="com.example.JobMain" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="JDK 版本" name="jdkVersion">
                <a-select v-model:value="form.jdkVersion">
                  <a-select-option value="8">JDK 8 (1.8.0)</a-select-option>
                  <a-select-option value="11">JDK 11 (11.0.x)</a-select-option>
                  <a-select-option value="17">JDK 17 (17.0.x)</a-select-option>
                  <a-select-option value="21">JDK 21 (21.0.x) ⭐</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="程序参数">
                <a-input v-model:value="form.programArgs" placeholder="--date=2026-07-10 --mode=full" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="JVM 堆内存">
                <a-input-group compact>
                  <a-input-number v-model:value="form.jvmXms" :min="128" :max="32768" style="width: 50%" placeholder="最小" />
                  <a-input-number v-model:value="form.jvmXmx" :min="128" :max="32768" style="width: 50%" placeholder="最大" />
                </a-input-group>
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="JVM Options">
                <a-input v-model:value="form.jvmOptions" placeholder="-XX:+UseG1GC -Dfile.encoding=UTF-8" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="依赖 Classpath">
                <a-textarea v-model:value="form.classpath" :rows="2" placeholder="/data/lib/*:/data/config/" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- ========== Python 任务 ========== -->
        <a-card title="Python 脚本" class="form-section" v-if="form.taskType === 'python'">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="Python 版本" name="pythonVersion">
                <a-select v-model:value="form.pythonVersion">
                  <a-select-option value="3.8">Python 3.8</a-select-option>
                  <a-select-option value="3.9">Python 3.9</a-select-option>
                  <a-select-option value="3.10">Python 3.10</a-select-option>
                  <a-select-option value="3.11">Python 3.11</a-select-option>
                  <a-select-option value="3.12">Python 3.12</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="执行方式">
                <a-select v-model:value="form.pythonRunType">
                  <a-select-option value="script">脚本文件</a-select-option>
                  <a-select-option value="module">模块运行</a-select-option>
                  <a-select-option value="command">直接命令</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
          </a-row>

          <!-- 脚本文件上传 -->
          <a-form-item label="Python 脚本" v-if="form.pythonRunType === 'script'">
            <a-upload
              drag
              :before-upload="handlePyUpload"
              :file-list="pyFileList"
              :max-count="1"
              accept=".py"
              @remove="pyFileList = []"
            >
              <p class="ant-upload-drag-icon"><FileOutlined /></p>
              <p class="ant-upload-text">点击或拖拽上传 .py 文件</p>
              <p class="ant-upload-hint">支持 Python 脚本文件</p>
            </a-upload>
          </a-form-item>

          <!-- 模块运行 -->
          <a-form-item label="模块名称" v-if="form.pythonRunType === 'module'">
            <a-input v-model:value="form.pythonModule" placeholder="my_package.jobs.daily_task" />
          </a-form-item>

          <!-- 直接命令 -->
          <a-form-item label="执行命令" v-if="form.pythonRunType === 'command'">
            <a-input v-model:value="form.command" placeholder="python3 /data/scripts/etl.py --date=${ETL_DATE}" />
          </a-form-item>

          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="依赖包">
                <a-textarea v-model:value="form.pythonDeps" :rows="3" placeholder="pandas>=1.5.0&#10;requests>=2.28.0&#10;psycopg2-binary>=2.9.0" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- ========== HTTP 任务 ========== -->
        <a-card title="HTTP 请求配置" class="form-section" v-if="form.taskType === 'http'">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="请求方法" name="httpMethod">
                <a-select v-model:value="form.httpMethod">
                  <a-select-option value="GET">GET</a-select-option>
                  <a-select-option value="POST">POST</a-select-option>
                  <a-select-option value="PUT">PUT</a-select-option>
                  <a-select-option value="DELETE">DELETE</a-select-option>
                  <a-select-option value="PATCH">PATCH</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="请求 URL" name="httpUrl">
                <a-input v-model:value="form.httpUrl" placeholder="https://api.example.com/v1/data" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="超时(秒)">
                <a-input-number v-model:value="form.httpTimeout" :min="1" style="width: 100%" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="超时重试">
                <a-input-number v-model:value="form.httpRetry" :min="0" :max="5" style="width: 100%" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="请求头 (JSON)">
                <a-textarea
                  v-model:value="form.httpHeaders"
                  :rows="3"
                  placeholder='{"Authorization": "Bearer ${TOKEN}", "Content-Type": "application/json"}'
                />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="请求体">
                <a-textarea
                  v-model:value="form.httpBody"
                  :rows="5"
                  placeholder='{"date": "${ETL_DATE}", "type": "full_sync"}'
                />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="24">
              <a-form-item label="响应校验 (JSONPath)">
                <a-input v-model:value="form.httpCheck" placeholder="$.code == 0" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- ========== SQL 任务 ========== -->
        <a-card title="SQL 脚本" class="form-section" v-if="form.taskType === 'sql'">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="数据库连接" name="sqlConnection">
                <a-select v-model:value="form.sqlConnection" placeholder="选择数据库连接">
                  <a-select-option value="dw">数据仓库 (MySQL)</a-select-option>
                  <a-select-option value="oltp">OLTP 数据库</a-select-option>
                  <a-select-option value="es">ElasticSearch</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="数据库名称">
                <a-input v-model:value="form.sqlDatabase" placeholder="hive_analytics" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-form-item label="SQL 语句" name="sqlScript">
            <a-textarea
              v-model:value="form.sqlScript"
              :rows="10"
              placeholder="SELECT * FROM orders WHERE created_at >= '${ETL_DATE}'"
              class="script-editor"
            />
          </a-form-item>
          <div class="script-vars">
            <span class="vars-label">支持变量:</span>
            <a-tag color="blue">${ETL_DATE}</a-tag>
            <a-tag color="blue">${ETL_LAST_RUN}</a-tag>
            <a-tag color="blue">${SQL_SCHEMA}</a-tag>
          </div>
          <a-row :gutter="16" style="margin-top: 16px;">
            <a-col :span="12">
              <a-form-item label="查询超时(秒)">
                <a-input-number v-model:value="form.sqlTimeout" :min="1" style="width: 100%" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="最大返回行数">
                <a-input-number v-model:value="form.sqlLimit" :min="1" :max="10000000" style="width: 100%" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- 执行配置 -->
        <a-card title="执行配置" class="form-section">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="超时时间(秒)" name="timeout">
                <a-input-number v-model:value="form.timeout" :min="1" style="width: 100%" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="优先级" name="priority">
                <a-select v-model:value="form.priority">
                  <a-select-option :value="0">P0 - 最高</a-select-option>
                  <a-select-option :value="1">P1 - 高</a-select-option>
                  <a-select-option :value="2">P2 - 中</a-select-option>
                  <a-select-option :value="3">P3 - 低</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="最大并发实例数" name="maxInstances">
                <a-input-number v-model:value="form.maxInstances" :min="1" :max="10" style="width: 100%" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="执行器标签">
                <a-select mode="tags" v-model:value="form.targetLabels" placeholder="添加标签筛选执行器">
                  <a-select-option value="env:prod">env:prod</a-select-option>
                  <a-select-option value="env:staging">env:staging</a-select-option>
                  <a-select-option value="region:cn-east">region:cn-east</a-select-option>
                </a-select>
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- 重试策略 -->
        <a-card title="重试策略" class="form-section">
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="失败重试">
                <a-switch v-model:checked="form.retryEnabled" />
              </a-form-item>
            </a-col>
            <a-col :span="12" v-if="form.retryEnabled">
              <a-form-item label="最大重试次数">
                <a-input-number v-model:value="form.maxRetries" :min="0" :max="10" style="width: 100%" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-row :gutter="16" v-if="form.retryEnabled">
            <a-col :span="12">
              <a-form-item label="重试间隔策略">
                <a-radio-group v-model:value="form.retryStrategy">
                  <a-radio value="exponential">指数退避</a-radio>
                  <a-radio value="fixed">固定间隔</a-radio>
                </a-radio-group>
              </a-form-item>
            </a-col>
            <a-col :span="12" v-if="form.retryStrategy === 'exponential'">
              <a-form-item label="初始间隔(秒) / 最大间隔(秒)">
                <a-input-group compact>
                  <a-input-number v-model:value="form.retryInitialInterval" :min="1" style="width: 50%" />
                  <a-input-number v-model:value="form.retryMaxInterval" :min="10" style="width: 50%" />
                </a-input-group>
              </a-form-item>
            </a-col>
          </a-row>
        </a-card>

        <!-- 提交按钮 -->
        <div class="form-actions">
          <a-space>
            <a-button @click="handleCancel">取消</a-button>
            <a-button type="primary" @click="handleSubmit" :loading="submitting">
              {{ isEdit ? '保存修改' : '保存并创建' }}
            </a-button>
          </a-space>
        </div>
      </a-form>
    </a-spin>
  </div>
</template>

<script setup>
import { ref, reactive, computed, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { message } from 'ant-design-vue'
import { FileOutlined, QuestionCircleOutlined } from '@ant-design/icons-vue'

const router = useRouter()
const route = useRoute()

const loading = ref(false)
const submitting = ref(false)
const isEdit = computed(() => !!route.params.id)

// 文件列表
const jarFileList = ref([])
const pyFileList = ref([])

const formRef = ref(null)
const form = reactive({
  name: '',
  taskType: 'shell',
  description: '',
  scheduleType: 'cron',
  cronExpression: '0 0 * * * *',
  intervalSeconds: 60,
  timezone: 'Asia/Shanghai',
  timeout: 3600,
  priority: 2,
  maxInstances: 1,
  targetLabels: [],

  // Shell
  command: '',

  // Java
  jarFile: null,
  mainClass: '',
  jdkVersion: '17',
  programArgs: '',
  jvmXms: 512,
  jvmXmx: 1024,
  jvmOptions: '',
  classpath: '',

  // Python
  pythonVersion: '3.10',
  pythonRunType: 'script',
  pythonModule: '',
  pythonDeps: '',
  pyFile: null,

  // HTTP
  httpMethod: 'POST',
  httpUrl: '',
  httpTimeout: 30,
  httpRetry: 3,
  httpHeaders: '{"Content-Type": "application/json"}',
  httpBody: '',
  httpCheck: '$.code == 0',

  // SQL
  sqlConnection: 'dw',
  sqlDatabase: '',
  sqlScript: '',
  sqlTimeout: 300,
  sqlLimit: 100000,

  // 重试
  retryEnabled: true,
  maxRetries: 3,
  retryStrategy: 'exponential',
  retryInitialInterval: 10,
  retryMaxInterval: 300,
})

// 动态规则
const rules = computed(() => {
  const r = {
    name: [{ required: true, message: '请输入任务名称' }],
    taskType: [{ required: true, message: '请选择任务类型' }],
    scheduleType: [{ required: true }],
    timeout: [{ required: true, type: 'number', min: 1 }],
  }
  if (form.taskType === 'shell') {
    r.command = [{ required: true, message: '请输入执行命令' }]
  }
  if (form.taskType === 'java') {
    r.mainClass = [{ required: true, message: '请输入 Main Class' }]
  }
  if (form.taskType === 'sql') {
    r.sqlConnection = [{ required: true, message: '请选择数据库连接' }]
    r.sqlScript = [{ required: true, message: '请输入 SQL 语句' }]
  }
  if (form.taskType === 'http') {
    r.httpUrl = [{ required: true, message: '请输入请求 URL' }]
    r.httpMethod = [{ required: true }]
  }
  return r
})

// 文件上传处理
const handleJarUpload = (file) => {
  jarFileList.value = [file]
  form.jarFile = file.name
  return false // 阻止自动上传
}

const handlePyUpload = (file) => {
  pyFileList.value = [file]
  form.pyFile = file.name
  return false
}

// 切换任务类型时重置相关字段
watch(() => form.taskType, (newType, oldType) => {
  if (newType === oldType) return
  if (newType === 'shell') {
    form.command = ''
  } else if (newType === 'java') {
    jarFileList.value = []
    form.jarFile = null
    form.mainClass = ''
    form.jdkVersion = '17'
    form.programArgs = ''
    form.jvmXms = 512
    form.jvmXmx = 1024
    form.jvmOptions = ''
    form.classpath = ''
  } else if (newType === 'python') {
    pyFileList.value = []
    form.pythonModule = ''
    form.pythonDeps = ''
    form.command = ''
  } else if (newType === 'http') {
    form.httpMethod = 'POST'
    form.httpUrl = ''
    form.httpHeaders = '{"Content-Type": "application/json"}'
    form.httpBody = ''
    form.httpCheck = '$.code == 0'
  } else if (newType === 'sql') {
    form.sqlConnection = 'dw'
    form.sqlDatabase = ''
    form.sqlScript = ''
  }
})

const nextRunTime = computed(() => {
  if (form.cronExpression && form.scheduleType === 'cron') {
    return '2026-07-10 00:00:00 (预览)'
  }
  return null
})

const handleSubmit = async () => {
  try {
    await formRef.value.validate()
    submitting.value = true

    // 构建不同类型的 config
    const config = buildConfig()
    console.log('提交任务配置:', { ...form, config })

    await new Promise(resolve => setTimeout(resolve, 1000))
    message.success(isEdit.value ? '任务已更新' : '任务已创建')
    router.push('/tasks')
  } catch (error) {
    console.error('表单验证失败:', error)
  } finally {
    submitting.value = false
  }
}

const buildConfig = () => {
  switch (form.taskType) {
    case 'shell':
      return { command: form.command }
    case 'java':
      return {
        jarFile: form.jarFile,
        mainClass: form.mainClass,
        jdkVersion: form.jdkVersion,
        programArgs: form.programArgs,
        jvmXms: form.jvmXms,
        jvmXmx: form.jvmXmx,
        jvmOptions: form.jvmOptions,
        classpath: form.classpath,
      }
    case 'python':
      return {
        version: form.pythonVersion,
        runType: form.pythonRunType,
        module: form.pythonModule,
        deps: form.pythonDeps,
        pyFile: form.pyFile,
        command: form.command,
      }
    case 'http':
      return {
        method: form.httpMethod,
        url: form.httpUrl,
        timeout: form.httpTimeout,
        retry: form.httpRetry,
        headers: form.httpHeaders,
        body: form.httpBody,
        check: form.httpCheck,
      }
    case 'sql':
      return {
        connection: form.sqlConnection,
        database: form.sqlDatabase,
        script: form.sqlScript,
        timeout: form.sqlTimeout,
        limit: form.sqlLimit,
      }
    default:
      return {}
  }
}

const handleCancel = () => {
  router.back()
}
</script>

<style scoped>
.task-create { max-width: 900px; }
.page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.page-title { font-size: 24px; font-weight: 600; margin: 0; }
.form-section { margin-bottom: 16px; }
.cron-hint { margin-top: 8px; color: #52c41a; font-size: 12px; }
.script-editor { font-family: 'Monaco', 'Menlo', monospace; font-size: 13px; }
.script-vars { margin-top: 8px; display: flex; align-items: center; gap: 8px; }
.vars-label { color: #666; font-size: 12px; }
.form-actions { display: flex; justify-content: center; padding: 24px 0; }
</style>
