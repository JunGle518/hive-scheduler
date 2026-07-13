# 🐝 蜂巢分布式任务调度平台

A high-performance, distributed task scheduling platform built with Go.

## 特性

- **高性能**: 支持 5000+ 任务/秒
- **高可用**: 99.99% 可用性，Leader 选举
- **分布式**: 多节点协同，Etcd 服务发现
- **可视化**: Web 管理界面
- **监控告警**: Prometheus + Grafana
- **DAG 工作流**: 任务依赖管理

## 架构

```
┌─────────────────────────────────────────────────────────────────┐
│                          接入层                                  │
│  Admin API (gRPC/HTTP)  ·  Gateway  ·  Web UI  ·  OpenAPI       │
├─────────────────────────────────────────────────────────────────┤
│                          调度层                                  │
│  Scheduler (Leader)  ·  Cron  ·  Etcd  ·  Redis Stream          │
├─────────────────────────────────────────────────────────────────┤
│                          执行层                                  │
│  Executor  ·  Worker Pool  ·  Docker  ·  Jaeger                 │
├─────────────────────────────────────────────────────────────────┤
│                          存储层                                  │
│  MySQL  ·  Etcd  ·  Redis  ·  Loki/ELK                          │
└─────────────────────────────────────────────────────────────────┘
```

## 快速开始

### 1. 环境要求

- Go 1.21+
- MySQL 8.0+
- Redis 7.0+
- Etcd 3.5+

### 2. 初始化数据库

```bash
mysql -h <host> -u root -p < scripts/init.sql
```

### 3. 配置

编辑 `configs/` 目录下的配置文件：

```yaml
# configs/scheduler.yaml
app:
  name: hive-scheduler
  port: 8080

etcd:
  endpoints:
    - 127.0.0.1:2379

database:
  host: 127.0.0.1
  port: 3306
  username: root
  password: password
  database: hive

redis:
  host: 127.0.0.1
  port: 6379
  password: ""
  db: 0
```

### 4. 启动服务

```bash
# 启动调度器
go run cmd/scheduler/main.go -config configs/scheduler.yaml

# 启动执行器
go run cmd/executor/main.go -config configs/executor.yaml

# 启动网关
go run cmd/gateway/main.go -config configs/api.yaml
```

### 5. 访问 Web UI

打开 `web/index.html` 或启动 Vite 开发服务器：

```bash
cd web
npm install
npm run dev
```

## 项目结构

```
hive-scheduler/
├── cmd/                    # 服务入口
│   ├── scheduler/          # 调度服务
│   ├── executor/           # 执行服务
│   ├── admin/              # 管理服务
│   └── gateway/            # 网关服务
├── internal/               # 内部包
│   ├── scheduler/          # 调度核心
│   │   ├── cron.go         # Cron 解析
│   │   ├── dispatcher.go   # 任务分发
│   │   ├── election.go     # Leader 选举
│   │   ├── queue.go        # 任务队列
│   │   ├── scanner.go      # 任务扫描
│   │   ├── sharding.go     # 分片
│   │   └── dag/            # DAG 工作流
│   ├── executor/           # 执行器
│   ├── admin/              # 管理 API
│   ├── gateway/            # 网关
│   └── monitor/            # 监控
├── pkg/                    # 公共包
│   ├── config/             # 配置
│   ├── etcd/               # Etcd 客户端
│   ├── logger/             # 日志
│   ├── metrics/            # 指标
│   ├── mysql/              # MySQL 客户端
│   └── redis/              # Redis 客户端
├── proto/                  # gRPC 定义
├── configs/                # 配置文件
├── scripts/                # 脚本
│   └── init.sql            # 数据库初始化
└── web/                    # Web UI
    └── index.html          # 单页应用
```

## 核心模块

### 任务调度

| 模块 | 说明 |
|------|------|
| `cron.go` | Cron 表达式解析 (秒级精度) |
| `scanner.go` | 扫描待执行任务 |
| `queue.go` | Redis 优先级队列 |
| `dispatcher.go` | 任务分发 + 负载均衡 |
| `election.go` | Etcd Leader 选举 |

### 任务执行

| 模块 | 说明 |
|------|------|
| `pool.go` | Worker 池管理 |
| `worker.go` | 任务执行器 |
| `executors/` | Shell/HTTP/Java 执行器 |

### DAG 工作流

| 模块 | 说明 |
|------|------|
| `graph.go` | 依赖图构建 + 拓扑排序 |
| `scheduler.go` | DAG 调度器 |

## API

### 创建任务

```bash
curl -X POST http://localhost:8085/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{
    "name": "数据同步",
    "task_type": "shell",
    "cron_expression": "0 30 2 * * *",
    "config": {"command": "echo hello"},
    "timeout": 3600,
    "priority": 1
  }'
```

### 查询执行记录

```bash
curl http://localhost:8085/api/v1/executions?task_id=1&status=SUCCESS
```

### 手动触发任务

```bash
curl -X POST http://localhost:8085/api/v1/tasks/1/execute
```

## 监控指标

| 指标 | 说明 |
|------|------|
| `hive_tasks_scheduled_total` | 已调度任务总数 |
| `hive_tasks_running` | 运行中任务数 |
| `hive_tasks_success_rate` | 任务成功率 |
| `hive_dispatch_delay_seconds` | 调度延迟 |
| `hive_executor_load` | 执行器负载 |

## License

MIT

## 🐳 生产部署（Docker）

### 快速启动（开发/测试）

```bash
# 启动所有服务（MySQL + Redis + Etcd + 4 个应用）
docker compose up -d

# 查看状态
docker compose ps

# 查看日志
docker compose logs -f scheduler

# 停止并清理
docker compose down -v
```

服务端口：

| 服务 | 端口 | 说明 |
|------|------|------|
| Gateway (API) | 8085 | HTTP API 入口 |
| Gateway (Metrics) | 9090 | Prometheus 指标 |
| Scheduler | 8080 | 调度器 API |
| Monitor | 8086 | 监控服务 |
| Executor | 8087 | 执行器 API |
| MySQL | 3306 | 数据库 |
| Redis | 6379 | 缓存 |
| Etcd | 2379 | 服务发现 |

### 单独构建某个服务

```bash
docker build --build-arg SERVICE=gateway -t hive-gateway:v1.0 .
docker build --build-arg SERVICE=scheduler -t hive-scheduler:v1.0 .
docker build --build-arg SERVICE=monitor -t hive-monitor:v1.0 .
docker build --build-arg SERVICE=executor -t hive-executor:v1.0 .
```

### 启动 Prometheus + Grafana

```bash
docker compose --profile monitoring up -d
# Grafana: http://localhost:3000 (admin/admin)
# Prometheus: http://localhost:9093
```

## 🧪 测试

```bash
# 运行所有测试
go test ./...

# 带 race detector 和覆盖率
go test -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html

# 仅运行某个包
go test ./internal/scheduler/dag/... -v
```

## 🚀 CI/CD

GitHub Actions 流水线（`.github/workflows/ci.yml`）：

- ✅ **Lint** — golangci-lint
- ✅ **Test** — race detector + 覆盖率上传 Codecov
- ✅ **Build** — 4 个服务的二进制
- ✅ **Docker** — 多架构镜像构建推送 ghcr.io
- ✅ **Compose** — docker-compose 语法校验
- ✅ **Security** — govulncheck + Trivy 漏洞扫描

触发条件：`push` 到 main / `tag v*.*.*` / `pull_request`。

## 📦 项目结构

```
hive-scheduler/
├── cmd/                      # 4 个服务的 main 入口
│   ├── gateway/             #   API 网关
│   ├── scheduler/           #   调度器
│   ├── monitor/             #   监控
│   └── executor/            #   执行器
├── internal/                # 内部实现
│   ├── admin/              #   管理后台
│   ├── executor/           #   执行器池 + 各类 executor
│   ├── gateway/            #   路由 + 中间件
│   ├── monitor/            #   监控服务
│   └── scheduler/          #   调度逻辑 + DAG 引擎
├── pkg/                     # 可复用包
│   ├── config/             #   配置加载
│   ├── etcd/               #   Etcd 客户端
│   ├── logger/             #   日志
│   ├── metrics/            #   Prometheus 指标
│   ├── mysql/              #   MySQL 客户端
│   └── redis/              #   Redis 客户端
├── proto/                   # gRPC proto + 生成代码
├── web/                     # Vue 3 前端
├── configs/                 # 配置（本地 + docker 专用）
├── scripts/                 # SQL 脚本
├── deploy/                  # Prometheus / Grafana 配置
├── test/                    # 集成测试
├── Dockerfile               # 多阶段构建（4 服务共用）
├── docker-compose.yml       # 全栈编排
├── .github/workflows/       # CI/CD
└── go.mod
```

