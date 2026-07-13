# 「蜂巢」分布式任务调度平台 详细设计说明书

**文档版本：** v1.0  
**编制日期：** 2026-07-09  
**状态：** 初稿

---

## 目录

1. [架构设计](#一架构设计)
2. [功能设计](#二功能设计)
3. [界面设计](#三界面设计)
4. [性能设计](#四性能设计)

---

## 一、架构设计

### 1.1 整体架构

#### 1.1.1 架构分层

```
┌─────────────────────────────────────────────────────────────────────────────────┐
│                                接入层 (Access Layer)                            │
├─────────────────────────────────────────────────────────────────────────────────┤
│                                                                                 │
│   ┌─────────────┐   ┌─────────────┐   ┌─────────────┐   ┌─────────────┐      │
│   │   Web UI   │   │  REST API   │   │  gRPC API   │   │ WebSocket   │      │
│   │  Vue3+AntD │   │    Gin      │   │  gRPC-Gateway│  │  实时推送   │      │
│   │   :3000    │   │   :8085     │   │   :8085     │   │   :8083     │      │
│   └─────────────┘   └─────────────┘   └─────────────┘   └─────────────┘      │
│                                                                                 │
└─────────────────────────────────────────────────────────────────────────────────┘
                                        │
                                        ▼
┌─────────────────────────────────────────────────────────────────────────────────┐
│                                网关层 (Gateway Layer)                           │
├─────────────────────────────────────────────────────────────────────────────────┤
│                                                                                 │
│   ┌───────────────────────────────────────────────────────────────────────┐    │
│   │                         API Gateway (:8085)                            │    │
│   │  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐   │    │
│   │  │限流器   │  │鉴权器   │  │路由分发  │  │协议转换  │  │健康检查  │   │    │
│   │  │Token    │  │JWT      │  │Path/Header│ │REST→gRPC │  │Liveness │   │    │
│   │  │Bucket   │  │RS256    │  │          │  │         │  │Readiness│   │    │
│   │  └─────────┘  └─────────┘  └─────────┘  └─────────┘  └─────────┘   │    │
│   └───────────────────────────────────────────────────────────────────────┘    │
│                                                                                 │
└─────────────────────────────────────────────────────────────────────────────────┘
                                        │
        ┌───────────────────────────────┼───────────────────────────────┐
        ▼                               ▼                               ▼
┌───────────────┐           ┌───────────────┐           ┌───────────────┐
│   调度集群    │           │   执行集群    │           │   管理集群    │
│ Scheduler     │           │   Executor    │           │   Admin       │
│               │           │               │           │               │
│ ┌───────────┐ │           │ ┌───────────┐ │           │ ┌───────────┐ │
│ │Leader选举 │ │           │ │Worker池  │ │           │ │任务CRUD  │ │
│ │Etcd Lease │ │           │ │Java执行器│ │           │ │权限RBAC  │ │
│ ├───────────┤ │           │ ├───────────┤ │           │ ├───────────┤ │
│ │任务扫描器 │ │           │ │Shell执行器│ │           │ │审计日志  │ │
│ │CronParser │ │           │ ├───────────┤ │           │ ├───────────┤ │
│ ├───────────┤ │           │ │HTTP执行器 │ │           │ │命名空间  │ │
│ │任务分发器 │ │           │ ├───────────┤ │           │ └───────────┘ │
│ │Dispatch   │ │           │ │Python执行器│ │           │               │
│ ├───────────┤ │           │ ├───────────┤ │           │               │
│ │故障转移   │ │           │ │SQL执行器  │ │           │               │
│ │Failover   │ │           │ ├───────────┤ │           │               │
│ └───────────┘ │           │ │插件执行器 │ │           │               │
│               │           │ └───────────┘ │           │               │
│    :8080      │           │    :8081      │           │    :8082      │
└───────────────┘           └───────────────┘           └───────────────┘
        │                               │                               │
        └───────────────────────────────┼───────────────────────────────┘
                                        ▼
┌─────────────────────────────────────────────────────────────────────────────────┐
│                                基础设施层 (Infra Layer)                        │
├─────────────────────────────────────────────────────────────────────────────────┤
│                                                                                 │
│   ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐              │
│   │  Etcd   │  │  Redis  │  │  MySQL  │  │  Kafka  │  │ClickHouse│              │
│   │ Cluster │  │ Cluster │  │Master-  │  │ Cluster │  │ Cluster │              │
│   │  :2379  │  │  :6379  │  │Slave    │  │  :9092  │  │  :8123  │              │
│   │         │  │         │  │ :3306   │  │         │  │         │              │
│   │ 3节点   │  │  6节点   │  │ 2节点   │  │  3节点   │  │  2节点   │              │
│   │         │  │         │  │读写分离  │  │         │  │         │              │
│   │服务发现 │  │任务队列  │  │任务配置  │  │日志流   │  │时序指标 │              │
│   │分布式锁 │  │缓存     │  │审计日志  │  │事件流   │  │执行分析 │              │
│   │Leader   │  │Pub/Sub  │  │         │  │         │  │         │              │
│   │选举     │  │         │  │         │  │         │  │         │              │
│   └─────────┘  └─────────┘  └─────────┘  └─────────┘  └─────────┘              │
│                                                                                 │
│   ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐                           │
│   │Prometheus│  │Grafana │  │ Jaeger │  │   ELK   │                           │
│   │  :9090  │  │  :3000  │  │  :16686 │  │         │                           │
│   │指标采集  │  │可视化  │  │链路追踪 │  │日志聚合 │                           │
│   └─────────┘  └─────────┘  └─────────┘  └─────────┘                           │
│                                                                                 │
└─────────────────────────────────────────────────────────────────────────────────┘
```

#### 1.1.2 核心服务职责矩阵

| 服务 | 进程名 | 端口 | 健康检查 | 主要职责 |
|------|--------|------|----------|----------|
| Gateway | gateway | 8085 | /health | 限流、鉴权、路由 |
| Scheduler | scheduler | 8080 | /health | 任务调度、Leader选举、任务分发 |
| Executor | executor | 8081 | /health | Worker管理、任务执行 |
| Admin | admin | 8082 | /health | 任务管理、权限、审计 |
| Monitor | monitor | 8083 | /health | 指标采集、链路追踪 |
| Notifier | notifier | 8084 | /health | 通知推送 |

---

### 1.2 调度服务 (Scheduler) 详细设计

#### 1.2.1 Scheduler 架构

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          Scheduler Service (:8080)                         │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │                         Leader 选举模块                              │    │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐ │    │
│  │  │ Etcd Client │  │ Lease Keeper│  │ Leader Cache│  │Elector      │ │    │
│  │  │             │  │ TTL: 10s   │  │ isLeader()  │  │ Campaign()  │ │    │
│  │  │             │──│ 续约: 3s   │  │             │  │ Resign()    │ │    │
│  │  └─────────────┘  └─────────────┘  └─────────────┘  └─────────────┘ │    │
│  │                                                                     │    │
│  │  Leader职责:                                                         │    │
│  │  1. 扫描待调度任务 (TaskScanner)                                     │    │
│  │  2. 分发任务到执行器 (TaskDispatcher)                                │    │
│  │  3. 处理超时任务 (TimeoutHandler)                                    │    │
│  │                                                                     │    │
│  │  Follower职责:                                                       │    │
│  │  1. 监控Leader状态 (LeaderWatcher)                                  │    │
│  │  2. 同步任务配置 (ConfigSyncer)                                     │    │
│  │  3. 备用调度 (StandbyScheduler)                                     │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
│                                    │                                        │
│  ┌─────────────────────────────────┼─────────────────────────────────┐    │
│  │                         任务调度核心                                 │    │
│  │                                                                     │    │
│  │  ┌───────────────┐    ┌───────────────┐    ┌───────────────┐        │    │
│  │  │  CronParser   │    │ TaskScanner  │    │ TaskQueue    │        │    │
│  │  │               │───▶│               │───▶│               │        │    │
│  │  │ 秒级精度      │    │ 全量扫描     │    │ 优先级队列   │        │    │
│  │  │ 支持秒       │    │ 增量扫描     │    │ P0/P1/P2/P3  │        │    │
│  │  │ * * * * *   │    │ 分布式锁     │    │ Redis Stream │        │    │
│  │  └───────────────┘    └───────────────┘    └───────┬───────┘        │    │
│  │                                                      │                │    │
│  │  ┌───────────────┐    ┌───────────────┐    ┌───────┴───────┐        │    │
│  │  │ FailoverMgr  │    │Dispatcher    │    │ LoadBalancer │        │    │
│  │  │               │    │               │◀──│               │        │    │
│  │  │ 故障检测     │    │ 任务分发     │    │ 轮询/最少负载 │        │    │
│  │  │ 自动切换     │    │ 重试机制     │    │ 标签路由     │        │    │
│  │  │ 状态同步     │    │ 超时控制     │    │ 一致性Hash   │        │    │
│  │  └───────────────┘    └───────────────┘    └───────────────┘        │    │
│  │                                                                     │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 1.2.2 Leader 选举机制

```go
// Leader选举实现
type LeaderElection struct {
    etcd      *clientv3.Client
    leaseID   clientv3.LeaseID
    campaignKey string           // /hive/scheduler/leader
    isLeader  atomic.Bool
    stopCh    chan struct{}
}

// 竞选Leader流程
func (le *LeaderElection) Campaign(ctx context.Context) error {
    // 1. 创建TTL租约 (10秒)
    resp, err := le.etcd.Grant(ctx, 10)
    if err != nil {
        return err
    }
    le.leaseID = resp.ID

    // 2. 尝试抢注Leader锁 (乐观锁)
    _, err = le.etcd.Put(ctx, le.campaignKey, podIP, clientv3.WithLease(le.leaseID))
    if err != nil {
        return err
    }

    // 3. 启动续约goroutine (每3秒续约一次)
    go le.keepAlive(ctx)

    le.isLeader.Store(true)
    return nil
}

// 续约保活
func (le *LeaderElection) keepAlive(ctx context.Context) {
    ch, err := le.etcd.KeepAlive(ctx, le.leaseID)
    if err != nil {
        le.isLeader.Store(false)
        return
    }
    for {
        select {
        case <-ctx.Done():
            le.isLeader.Store(false)
            return
        case resp, ok := <-ch:
            if !ok {
                le.isLeader.Store(false)
                // 触发重新选举
                go le.retryCampaign()
                return
            }
        }
    }
}

// Follower监控Leader
func (le *LeaderElection) Watch(ctx context.Context) {
    rch := le.etcd.Watch(ctx, le.campaignKey)
    for {
        select {
        case <-ctx.Done():
            return
        case resp := <-rch:
            if resp.Err() != nil {
                continue
            }
            for _, ev := range resp.Events {
                if ev.Type == mvccpb.DELETE {
                    // Leader失联，触发重新选举
                    le.onLeaderLost()
                }
            }
        }
    }
}
```

#### 1.2.3 Cron 解析器 (秒级精度)

```go
// Cron表达式结构 (支持秒级)
type CronExpression struct {
    Second     []int  // 0-59
    Minute     []int  // 0-59
    Hour       []int  // 0-23
    DayOfMonth []int  // 1-31
    Month      []int  // 1-12
    DayOfWeek  []int  // 0-6 (周日=0)
}

// 解析 "0/5 * * * * *" => 每5秒
// 解析 "0 0 * * * *"  => 每小时整点
// 解析 "0 30 9 * * 1-5" => 每周一至周五 9:30

type CronParser struct {
    expressions map[string]*CronExpression
    mu          sync.RWMutex
}

func (p *CronParser) Parse(expr string) (*CronExpression, error) {
    // 6段: 秒 分 时 日 月 周
    parts := strings.Split(expr, " ")
    if len(parts) != 6 {
        return nil, ErrInvalidCronFormat
    }
    // ... 解析逻辑
}

// 计算下次触发时间
func (c *CronExpression) Next(now time.Time) time.Time {
    // 从秒开始逐位递增，找到第一个满足条件的时间
}

// 计算N次触发时间
func (c *CronExpression) NextN(now time.Time, n int) []time.Time {
    results := make([]time.Time, 0, n)
    t := now
    for len(results) < n {
        t = c.Next(t)
        results = append(results, t)
    }
    return results
}
```

#### 1.2.4 任务扫描与分发

```go
// TaskScanner - 分布式任务扫描
type TaskScanner struct {
    etcd      *clientv3.Client
    mysql     *sqlx.DB
    redis     *redis.Client
    lockTtl   time.Duration
    scanBatch int           // 每次扫描数量
}

func (s *TaskScanner) Scan(ctx context.Context) ([]*Task, error) {
    // 1. 获取分布式锁 (防止多节点重复扫描)
    lockKey := "/hive/scanner/lock"
    locked, err := s.acquireLock(ctx, lockKey, 30*time.Second)
    if err != nil || !locked {
        return nil, nil // 未获得锁，跳过本次扫描
    }
    defer s.releaseLock(ctx, lockKey)

    // 2. 查询待调度任务 (增量扫描)
    tasks, err := s.fetchDueTasks(ctx)
    if err != nil {
        return nil, err
    }

    // 3. 批量加入调度队列
    for _, task := range tasks {
        if err := s.enqueueTask(ctx, task); err != nil {
            log.Errorf("enqueue task %s failed: %v", task.ID, err)
            continue
        }
    }

    return tasks, nil
}

// 增量获取到期任务
func (s *TaskScanner) fetchDueTasks(ctx context.Context) ([]*Task, error) {
    now := time.Now()

    query := `
        SELECT id, name, cron_expression, next_run_time, task_type,
               target_executors, retry_policy, timeout, priority
        FROM hive_task
        WHERE enabled = true
          AND next_run_time <= ?
          AND (status = 'NORMAL' OR status = 'PAUSED')
        ORDER BY priority DESC, next_run_time ASC
        LIMIT ?
    `

    var tasks []*Task
    err := s.mysql.SelectContext(ctx, &tasks, query, now, s.scanBatch)
    if err != nil {
        return nil, err
    }

    return tasks, nil
}

// TaskDispatcher - 任务分发器
type TaskDispatcher struct {
    redis       *redis.Client
    etcd        *clientv3.Client
    loadBalancer *LoadBalancer
}

func (d *TaskDispatcher) Dispatch(ctx context.Context, task *Task) error {
    // 1. 选择执行器
    executor, err := d.loadBalancer.Select(ctx, task)
    if err != nil {
        return fmt.Errorf("no available executor: %w", err)
    }

    // 2. 构建分发消息
    msg := &TaskDispatchMsg{
        TaskID:     task.ID,
        ExecutorID: executor.ID,
        Config:     task.Config,
        Timeout:    task.Timeout,
        Retry:      task.RetryPolicy,
    }

    // 3. 发送分发请求 (gRPC)
    conn, err := d.getExecutorConn(executor.Host)
    if err != nil {
        return err
    }
    client := NewExecutorClient(conn)
    _, err = client.SubmitTask(ctx, msg)
    if err != nil {
        // 分发失败，任务重新入队
        d.requeueTask(ctx, task)
        return err
    }

    // 4. 更新任务状态
    return d.updateTaskStatus(ctx, task.ID, SCHEDULING)
}

// LoadBalancer - 负载均衡器
type LoadBalancer struct {
    strategies []SelectStrategy
    redis      *redis.Client
}

type SelectStrategy interface {
    Select(ctx context.Context, task *Task, executors []*Executor) (*Executor, error)
}

// 策略1: 轮询
type RoundRobinStrategy struct {
    counter uint64
    mu      sync.Mutex
}

// 策略2: 最少负载
type LeastLoadStrategy struct{}

func (lb *LoadBalancer) Select(ctx context.Context, task *Task) (*Executor, error) {
    // 获取所有在线执行器
    executors, err := lb.getOnlineExecutors(ctx, task)
    if err != nil || len(executors) == 0 {
        return nil, ErrNoExecutorAvailable
    }

    // 按标签筛选
    filtered := lb.filterByLabels(executors, task.TargetLabels)

    // 按策略选择
    for _, strategy := range lb.strategies {
        if strategy.CanHandle(task) {
            return strategy.Select(ctx, task, filtered)
        }
    }

    // 默认: 最少负载
    return NewLeastLoadStrategy().Select(ctx, task, filtered)
}
```

---

### 1.3 执行服务 (Executor) 详细设计

#### 1.3.1 Executor 架构

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          Executor Service (:8081)                          │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │                         Worker Pool Manager                          │    │
│  │                                                                     │    │
│  │   ┌─────────────────────────────────────────────────────────────┐  │    │
│  │   │                    Worker Pool (N workers)                    │  │    │
│  │   │                                                             │  │    │
│  │   │   ┌─────┐ ┌─────┐ ┌─────┐ ┌─────┐ ┌─────┐     ┌─────┐      │  │    │
│  │   │   │ W1  │ │ W2  │ │ W3  │ │ W4  │ │ W5  │ ... │ WN  │      │  │    │
│  │   │   │java │ │shell│ │http │ │python│ │ sql │     │     │      │  │    │
│  │   │   └─────┘ └─────┘ └─────┘ └─────┘ └─────┘     └─────┘      │  │    │
│  │   │                                                             │  │    │
│  │   │   MaxWorkers: 100 (可配置)                                   │  │    │
│  │   │   ActiveWorkers: 动态调整                                   │  │    │
│  │   │   QueueSize: 1000                                           │  │    │
│  │   └─────────────────────────────────────────────────────────────┘  │    │
│  │                              │                                      │    │
│  │   ┌──────────────────────────┼──────────────────────────────┐    │    │
│  │   │                   Worker Manager                         │    │    │
│  │   │   • 注册/注销 Worker                                     │    │    │
│  │   │   • 动态扩缩容 (HPA)                                     │    │    │
│  │   │   • 负载上报 (每5秒)                                     │    │    │
│  │   └──────────────────────────────────────────────────────────────┘    │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │                         执行器插件 (Executors)                       │    │
│  │                                                                     │    │
│  │   ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐        │    │
│  │   │   Java   │  │  Shell    │  │   HTTP   │  │  Python  │        │    │
│  │   │  Executor │  │  Executor │  │  Executor │  │  Executor │        │    │
│  │   │          │  │          │  │          │  │          │        │    │
│  │   │ jar运行  │  │exec.Cmd   │  │ http.Client│ │ venv +   │        │    │
│  │   │ JVM调用  │  │ bash -c  │  │ 重试3次  │  │ python3  │        │    │
│  │   └──────────┘  └──────────┘  └──────────┘  └──────────┘        │    │
│  │                                                                     │    │
│  │   ┌──────────┐  ┌──────────┐  ┌──────────┐                       │    │
│  │   │   SQL    │  │   Msg    │  │ Plugin   │                       │    │
│  │   │  Executor │  │  Executor │  │  Executor │                       │    │
│  │   │          │  │          │  │          │                       │    │
│  │   │  sqlx.DB │  │ DingTalk │  │ Go Plugin │                       │    │
│  │   │  事务    │  │ WeChat   │  │ 动态加载  │                       │    │
│  │   └──────────┘  └──────────┘  └──────────┘                       │    │
│  │                                                                     │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
│                                                                             │
│  ┌─────────────────────────────────────────────────────────────────────┐    │
│  │                         资源隔离层 (Container)                       │    │
│  │                                                                     │    │
│  │   • Docker容器化执行 (可选)                                         │    │
│  │   • Cgroup资源限制 (CPU/内存/磁盘)                                 │    │
│  │   • 网络隔离 (Network Namespace)                                   │    │
│  │   • 时间限制 (ulimit + timeout)                                    │    │
│  │                                                                     │    │
│  └─────────────────────────────────────────────────────────────────────┘    │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### 1.3.2 Worker 实现

```go
// Worker Pool
type WorkerPool struct {
    workers    map[int]*Worker
    taskQueue  chan *TaskExecution
    maxWorkers int
    mu         sync.RWMutex
    executor   *ExecutorServer
}

// Worker goroutine
func (w *Worker) Run(ctx context.Context) {
    for {
        select {
        case <-ctx.Done():
            return
        case task, ok := <-w.taskQueue:
            if !ok {
                return
            }
            w.executeTask(ctx, task)
        }
    }
}

func (w *Worker) executeTask(ctx context.Context, exec *TaskExecution) {
    // 1. 更新状态为运行中
    w.updateStatus(exec, STATUS_RUNNING)

    // 2. 创建执行上下文
    execCtx, cancel := context.WithTimeout(ctx, exec.Timeout)
    defer cancel()

    // 3. 执行任务
    var result *ExecuteResult
    switch exec.TaskType {
    case "java":
        result = w.executors.Java.Execute(execCtx, exec)
    case "shell":
        result = w.executors.Shell.Execute(execCtx, exec)
    case "http":
        result = w.executors.HTTP.Execute(execCtx, exec)
    case "python":
        result = w.executors.Python.Execute(execCtx, exec)
    case "sql":
        result = w.executors.SQL.Execute(execCtx, exec)
    case "plugin":
        result = w.executors.Plugin.Execute(execCtx, exec)
    default:
        result = &ExecuteResult{Success: false, Error: "unknown task type"}
    }

    // 4. 处理执行结果
    if result.Success {
        w.onSuccess(exec, result)
    } else {
        w.onFailure(exec, result)
    }
}

// Shell执行器
type ShellExecutor struct {
    workDir    string
    timeout    time.Duration
}

func (e *ShellExecutor) Execute(ctx context.Context, exec *TaskExecution) *ExecuteResult {
    cfg := exec.Config.(map[string]interface{})
    script := cfg["script"].(string)

    cmd := exec.CommandContext(ctx, "bash", "-c", script)
    cmd.Dir = e.workDir
    cmd.Stdout = &exec.OutputWriter{}
    cmd.Stderr = &exec.ErrorWriter{}

    err := cmd.Run()
    if err != nil {
        return &ExecuteResult{
            Success: false,
            Error:   err.Error(),
            Output:  exec.OutputWriter.String(),
        }
    }

    return &ExecuteResult{
        Success: true,
        Output:  exec.OutputWriter.String(),
        ExitCode: 0,
    }
}

// HTTP执行器
type HTTPExecutor struct {
    client     *http.Client
    maxRetries int
}

func (e *HTTPExecutor) Execute(ctx context.Context, exec *TaskExecution) *ExecuteResult {
    cfg := exec.Config.(map[string]interface{})
    url := cfg["url"].(string)
    method := cfg["method"].(string)
    headers := cfg["headers"].(map[string]string)
    body := cfg["body"].(string)

    req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
    if err != nil {
        return &ExecuteResult{Success: false, Error: err.Error()}
    }

    for k, v := range headers {
        req.Header.Set(k, v)
    }

    var resp *http.Response
    for i := 0; i <= e.maxRetries; i++ {
        resp, err = e.client.Do(req)
        if err == nil {
            break
        }
        time.Sleep(time.Duration(i+1) * time.Second) // 指数退避
    }

    if err != nil {
        return &ExecuteResult{Success: false, Error: err.Error()}
    }
    defer resp.Body.Close()

    bodyBytes, _ := io.ReadAll(resp.Body)
    if resp.StatusCode >= 200 && resp.StatusCode < 300 {
        return &ExecuteResult{Success: true, Output: string(bodyBytes)}
    }

    return &ExecuteResult{
        Success:   false,
        Error:     fmt.Sprintf("HTTP %d", resp.StatusCode),
        Output:    string(bodyBytes),
        ExitCode:  resp.StatusCode,
    }
}

// Java执行器 (基于进程)
type JavaExecutor struct {
    javaHome   string
    workDir    string
}

func (e *JavaExecutor) Execute(ctx context.Context, exec *TaskExecution) *ExecuteResult {
    cfg := exec.Config.(map[string]interface{})
    jarPath := cfg["jar_path"].(string)
    className := cfg["class"].(string)
    args := cfg["args"].([]string)

    javaArgs := []string{
        "-jar", jarPath,
        "--class", className,
    }
    javaArgs = append(javaArgs, args...)

    cmd := exec.CommandContext(ctx, filepath.Join(e.javaHome, "bin", "java"), javaArgs...)
    cmd.Dir = e.workDir

    out, err := cmd.CombinedOutput()
    if err != nil {
        return &ExecuteResult{
            Success: false,
            Error:   err.Error(),
            Output:  string(out),
        }
    }

    return &ExecuteResult{
        Success:  true,
        Output:   string(out),
        ExitCode: 0,
    }
}
```

#### 1.3.3 执行器注册与心跳

```go
// Executor注册
type ExecutorRegistration struct {
    ID           string            `json:"id"`
    Name         string            `json:"name"`
    Type         string            `json:"type"`
    Host         string            `json:"host"`
    Port         int               `json:"port"`
    Labels       map[string]string `json:"labels"`
    Capacity     ExecutorCapacity  `json:"capacity"`
    RegisteredAt time.Time         `json:"registered_at"`
}

type ExecutorCapacity struct {
    MaxWorkers   int     `json:"max_workers"`
    MaxMemoryMB  int     `json:"max_memory_mb"`
    MaxCPUCores  float64 `json:"max_cpu_cores"`
}

func (s *ExecutorServer) Register(ctx context.Context, req *RegisterRequest) (*RegisterResponse, error) {
    // 1. 创建注册信息
    reg := &ExecutorRegistration{
        ID:           generateUUID(),
        Name:         req.Name,
        Type:         req.Type,
        Host:         req.Host,
        Port:         req.Port,
        Labels:       req.Labels,
        Capacity:     req.Capacity,
        RegisteredAt: time.Now(),
    }

    // 2. 注册到Etcd
    key := fmt.Sprintf("/hive/executors/%s", reg.ID)
    _, err := s.etcd.Put(ctx, key, JSON(reg), clientv3.WithLease(s.leaseID))
    if err != nil {
        return nil, err
    }

    // 3. 添加到本地缓存
    s.executors.Store(reg.ID, reg)

    return &RegisterResponse{ID: reg.ID}, nil
}

// 心跳上报 (每5秒)
func (s *ExecutorServer) Heartbeat(ctx context.Context) {
    ticker := time.NewTicker(5 * time.Second)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            s.sendHeartbeat(ctx)
        }
    }
}

func (s *ExecutorServer) sendHeartbeat(ctx context.Context) {
    // 更新Etcd中的Executor信息 (续约 + 更新负载)
    key := fmt.Sprintf("/hive/executors/%s", s.ID)

    stat := s.pool.Stats()
    update := map[string]interface{}{
        "id":            s.ID,
        "current_load":  stat.ActiveWorkers,
        "status":        "online",
        "last_heartbeat": time.Now(),
    }

    s.etcd.Put(ctx, key, JSON(update), clientv3.WithLease(s.leaseID))
}
```

---

### 1.4 数据存储设计

#### 1.4.1 MySQL 表结构

```sql
-- 命名空间表
CREATE TABLE hive_namespace (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    code        VARCHAR(64) NOT NULL UNIQUE COMMENT '命名空间代码',
    name        VARCHAR(128) NOT NULL COMMENT '名称',
    description  VARCHAR(512) COMMENT '描述',
    owner       VARCHAR(64) NOT NULL COMMENT '负责人',
    quota_tasks  INT DEFAULT 1000 COMMENT '任务数量配额',
    quota_exec   INT DEFAULT 10000 COMMENT '日执行次数配额',
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_code (code),
    INDEX idx_owner (owner)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 任务表
CREATE TABLE hive_task (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    namespace_id     BIGINT NOT NULL COMMENT '所属命名空间',
    name            VARCHAR(128) NOT NULL COMMENT '任务名称',
    description     VARCHAR(512) COMMENT '任务描述',
    task_type       VARCHAR(32) NOT NULL COMMENT '任务类型: java/shell/http/python/sql/plugin',
    cron_expression VARCHAR(64) COMMENT 'Cron表达式 (秒级)',
    schedule_type   VARCHAR(16) NOT NULL COMMENT '调度类型: cron/interval/once/manual',
    config          JSON NOT NULL COMMENT '任务配置',
    target_labels   JSON COMMENT '目标执行器标签',
    retry_policy    JSON COMMENT '重试策略',
    timeout         INT DEFAULT 3600 COMMENT '超时时间(秒)',
    max_instances   INT DEFAULT 1 COMMENT '最大并发实例数',
    priority        TINYINT DEFAULT 2 COMMENT '优先级: 0-P0 1-P1 2-P2 3-P3',
    enabled         BOOLEAN DEFAULT true COMMENT '是否启用',
    status          VARCHAR(16) DEFAULT 'NORMAL' COMMENT '状态: NORMAL/PAUSED/STOPPED',
    next_run_time   DATETIME COMMENT '下次执行时间',
    last_run_time   DATETIME COMMENT '上次执行时间',
    created_by      VARCHAR(64) NOT NULL COMMENT '创建人',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    version         INT DEFAULT 1 COMMENT '版本号',
    INDEX idx_namespace (namespace_id),
    INDEX idx_next_run (next_run_time, enabled, status),
    INDEX idx_status (status),
    INDEX idx_created_by (created_by),
    FOREIGN KEY (namespace_id) REFERENCES hive_namespace(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 任务版本表
CREATE TABLE hive_task_version (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id     BIGINT NOT NULL,
    version     INT NOT NULL,
    config      JSON NOT NULL COMMENT '任务配置快照',
    created_by  VARCHAR(64) NOT NULL,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_task_version (task_id, version),
    FOREIGN KEY (task_id) REFERENCES hive_task(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 执行实例表
CREATE TABLE hive_task_instance (
    id              BIGINT PRIMARY KEY AUTO_INCREMENT,
    task_id         BIGINT NOT NULL COMMENT '关联任务',
    executor_id     VARCHAR(64) COMMENT '执行的执行器ID',
    status          VARCHAR(16) NOT NULL COMMENT '状态: PENDING/RUNNING/SUCCESS/FAILED/TIMEOUT/KILLED',
    trigger_type    VARCHAR(16) NOT NULL COMMENT '触发类型: cron/manual/api/dependency',
    trigger_time    DATETIME NOT NULL COMMENT '触发时间',
    start_time      DATETIME COMMENT '开始时间',
    end_time        DATETIME COMMENT '结束时间',
    execution_time  INT COMMENT '执行耗时(毫秒)',
    result          JSON COMMENT '执行结果',
    output          LONGTEXT COMMENT '执行输出',
    error_msg       TEXT COMMENT '错误信息',
    retry_count     INT DEFAULT 0 COMMENT '重试次数',
    instance_id     VARCHAR(64) UNIQUE COMMENT '全局唯一实例ID',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_task_id (task_id),
    INDEX idx_status (status),
    INDEX idx_trigger_time (trigger_time),
    INDEX idx_executor (executor_id),
    FOREIGN KEY (task_id) REFERENCES hive_task(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 执行器表
CREATE TABLE hive_executor (
    id              VARCHAR(64) PRIMARY KEY,
    name            VARCHAR(128) NOT NULL,
    executor_type   VARCHAR(32) NOT NULL COMMENT '执行器类型',
    labels          JSON COMMENT '标签',
    host            VARCHAR(128) NOT NULL,
    port            INT NOT NULL,
    status          VARCHAR(16) DEFAULT 'online' COMMENT 'online/offline/busy',
    current_load    INT DEFAULT 0 COMMENT '当前负载',
    max_load        INT DEFAULT 100 COMMENT '最大负载',
    registered_at   DATETIME DEFAULT CURRENT_TIMESTAMP,
    last_heartbeat  DATETIME,
    INDEX idx_status (status),
    INDEX idx_labels ((CAST(labels AS CHAR(255) ARRAY)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 审计日志表
CREATE TABLE hive_audit_log (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    namespace_id BIGINT COMMENT '所属命名空间',
    operator    VARCHAR(64) NOT NULL COMMENT '操作人',
    action      VARCHAR(32) NOT NULL COMMENT '操作类型',
    resource    VARCHAR(32) NOT NULL COMMENT '资源类型',
    resource_id VARCHAR(64) COMMENT '资源ID',
    detail      JSON COMMENT '操作详情',
    ip          VARCHAR(64) COMMENT '操作IP',
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_operator (operator),
    INDEX idx_created_at (created_at),
    INDEX idx_resource (resource, resource_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 用户表
CREATE TABLE hive_user (
    id          BIGINT PRIMARY KEY AUTO_INCREMENT,
    username    VARCHAR(64) NOT NULL UNIQUE,
    password    VARCHAR(256) NOT NULL COMMENT 'bcrypt hash',
    email       VARCHAR(128),
    role        VARCHAR(16) NOT NULL DEFAULT 'viewer' COMMENT 'admin/developer/viewer/operator',
    namespace_ids JSON COMMENT '可访问的命名空间',
    enabled     BOOLEAN DEFAULT true,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

#### 1.4.2 ClickHouse 时序表

```sql
-- 任务执行指标表 (时序)
CREATE TABLE hive.task_metrics (
    task_id         String,
    task_name       String,
    namespace       String,
    executor_id     String,
    status          String,
    trigger_type    String,
    start_time      DateTime,
    end_time        DateTime,
    duration_ms     UInt64,
    cpu_time_ms     UInt64,
    memory_mb       UInt32,
    error_code      String,
    retry_count     UInt8,
    receive_time    DateTime,
    schedule_time   DateTime,
    INDEX idx_task (task_id) TYPE bloom_filter,
    INDEX idx_time (start_time) TYPE minmax
) ENGINE = MergeTree()
PARTITION BY toYYYYMMDD(start_time)
ORDER BY (namespace, task_id, start_time)
TTL start_time + INTERVAL 30 DAY;

-- 系统指标表
CREATE TABLE hive.system_metrics (
    hostname        String,
    service         String,
    metric_name     String,
    metric_value    Float64,
    timestamp       DateTime,
    tags            Map(String, String)
) ENGINE = MergeTree()
ORDER BY (hostname, service, metric_name, timestamp)
TTL timestamp + INTERVAL 7 DAY;
```

---

### 1.5 服务间通信

#### 1.5.1 gRPC 服务定义

```protobuf
// scheduler.proto
syntax = "proto3";

package hive.scheduler.v1;

service SchedulerService {
    // 提交任务
    rpc SubmitTask(TaskSubmitRequest) returns (TaskSubmitResponse);

    // 取消任务
    rpc CancelTask(TaskCancelRequest) returns (TaskCancelResponse);

    // 查询任务状态
    rpc GetTaskStatus(TaskStatusRequest) returns (TaskStatusResponse);

    // 注册调度回调
    rpc RegisterCallback(CallbackRegister) returns (CallbackResponse);
}

message TaskSubmitRequest {
    string task_id = 1;
    string task_type = 2;
    map<string, string> config = 3;
    int32 timeout = 4;
    int32 priority = 5;
}

message TaskSubmitResponse {
    string instance_id = 1;
    string status = 2;
}

// executor.proto
syntax = "proto3";

package hive.executor.v1;

service ExecutorService {
    // 提交任务执行
    rpc SubmitTask(TaskDispatch) returns (TaskResult);

    // 心跳
    rpc Heartbeat(HeartbeatRequest) returns (HeartbeatResponse);

    // 注册执行器
    rpc Register(ExecutorRegisterRequest) returns (ExecutorRegisterResponse);

    // 获取执行器状态
    rpc GetStatus(ExecutorStatusRequest) returns (ExecutorStatusResponse);
}

message TaskDispatch {
    string instance_id = 1;
    string task_id = 2;
    string task_type = 3;
    bytes config = 4;
    int32 timeout = 5;
    RetryPolicy retry = 6;
}

message TaskResult {
    string instance_id = 1;
    bool success = 2;
    string output = 3;
    string error = 4;
    int32 exit_code = 5;
    int64 duration_ms = 6;
}
```

---

## 二、功能设计

### 2.1 任务管理功能

#### 2.1.1 任务创建流程

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          任务创建流程                                        │
└─────────────────────────────────────────────────────────────────────────────┘

  用户 ───▶ Web控制台 ───▶ API Gateway ───▶ Admin Service ───▶ MySQL
                              │                    │
                              │                    │
                              │              ┌─────┴─────┐
                              │              │ 参数校验   │
                              │              │ 鉴权检查   │
                              │              │ 写入任务表 │
                              │              └─────┬─────┘
                              │                    │
                              │              ┌─────┴─────┐
                              │              │ 更新NextRun│
                              │              │ 写入版本表 │
                              │              └─────┬─────┘
                              │                    │
                              │              ┌─────┴─────┐
                              │              │ 发送事件   │
                              │              │ (Kafka)   │
                              │              └───────────┘
                              │
                         响应用户
```

#### 2.1.2 任务类型处理

| 任务类型 | 执行器 | 超时控制 | 重试策略 | 日志输出 |
|----------|--------|----------|----------|----------|
| Java | 独立JVM进程 | Context+Kill | 是 | stdout/stderr |
| Shell | bash解释器 | Context+SIGTERM+SIGKILL | 是 | 实时流式 |
| HTTP | Go http.Client | 读超时 | 是(指数退避) | 响应Body |
| Python | python3进程 | Context+Kill | 是 | stdout/stderr |
| SQL | sqlx事务 | 查询超时 | 否 | 影响行数 |
| Plugin | Go Plugin | Context | 是 | 自定义 |

#### 2.1.3 任务调度策略

```go
// 调度策略接口
type ScheduleStrategy interface {
    NextRunTime(task *Task, baseTime time.Time) time.Time
}

// Cron调度
type CronStrategy struct {
    parser *CronParser
}

func (s *CronStrategy) NextRunTime(task *Task, baseTime time.Time) time.Time {
    cron, _ := s.parser.Parse(task.CronExpression)
    return cron.Next(baseTime)
}

// 固定间隔调度
type IntervalStrategy struct {
    Interval time.Duration
}

func (s *IntervalStrategy) NextRunTime(task *Task, baseTime time.Time) time.Time {
    return baseTime.Add(s.Interval)
}

// 一次性调度
type OnceStrategy struct{}

func (s *OnceStrategy) NextRunTime(task *Task, baseTime time.Time) time.Time {
    return task.ScheduleTime
}
```

### 2.2 执行器管理功能

#### 2.2.1 执行器生命周期

```
                    ┌─────────────┐
                    │   Start     │
                    └──────┬──────┘
                           │
                           ▼
                 ┌─────────────────┐
                 │     Register    │
                 │   (到Etcd)      │
                 └────────┬────────┘
                          │
                          ▼
                 ┌─────────────────┐
                 │   Heartbeat     │◀─────────────┐
                 │   (每5秒)       │              │
                 └────────┬────────┘              │
                          │                       │
              ┌───────────┴───────────┐          │
              │                       │          │
              ▼                       ▼          │
     ┌────────────────┐     ┌────────────────┐   │
     │  Load < 80%    │     │  Load >= 80%   │   │
     │  (可接收任务)   │     │  (繁忙)        │   │
     └────────┬───────┘     └────────┬───────┘   │
              │                       │          │
              │              ┌────────┴────────┐ │
              │              │  拒绝新任务    │ │
              │              │  状态=busy     │ │
              │              └────────┬────────┘ │
              │                       │          │
              └───────────────┬───────┴──────────┘
                              │
                              ▼
                     ┌────────────────┐
                     │   持续执行     │
                     │   Worker处理   │
                     │   任务中       │
                     └────────┬───────┘
                              │
                              ▼
                     ┌────────────────┐
                     │   超过心跳阈值 │
                     │   (30秒无心跳) │
                     └────────┬───────┘
                              │
                              ▼
                     ┌────────────────┐
                     │   标记Offline  │
                     │   (Etcd TTL)   │
                     └────────────────┘
```

#### 2.2.2 标签路由机制

```go
// 执行器标签
type ExecutorLabels struct {
    Env     string `json:"env"`      // dev/staging/prod
    Region  string `json:"region"`   // cn-east-1
    Team    string `json:"team"`     // payment
    Special string `json:"special"`  // gpu/memory-intensive
}

// 任务标签选择器
type LabelSelector struct {
    MatchLabels map[string]string `json:"match_labels"`    // 必须匹配
    MatchExpressions []LabelRequirement `json:"match_expressions"`
}

type LabelRequirement struct {
    Key      string   `json:"key"`
    Operator string   `json:"operator"`  // In/NotIn/Exists/DoesNotExist
    Values   []string `json:"values"`
}

// 标签匹配
func MatchLabels(executor *Executor, selector *LabelSelector) bool {
    // 检查 MatchLabels
    for k, v := range selector.MatchLabels {
        if executor.Labels[k] != v {
            return false
        }
    }

    // 检查 MatchExpressions
    for _, req := range selector.MatchExpressions {
        switch req.Operator {
        case "In":
            if !contains(executor.Labels[req.Key], req.Values) {
                return false
            }
        case "Exists":
            if _, ok := executor.Labels[req.Key]; !ok {
                return false
            }
        // ... 其他操作符
        }
    }

    return true
}
```

### 2.3 DAG工作流功能

#### 2.3.1 DAG定义

```go
// DAG任务节点
type DAGNode struct {
    TaskID      string   `json:"task_id"`
    Name        string   `json:"name"`
    DependsOn   []string `json:"depends_on"`   // 依赖的任务ID列表
    Config      map[string]interface{} `json:"config"`
    Timeout     int      `json:"timeout"`
    RetryPolicy *RetryPolicy `json:"retry_policy"`
}

// DAG工作流
type DAGWorkflow struct {
    ID          string    `json:"id"`
    Name        string    `json:"name"`
    NamespaceID int64     `json:"namespace_id"`
    Nodes       []*DAGNode `json:"nodes"`
    CreatedBy   string    `json:"created_by"`
    CreatedAt   time.Time `json:"created_at"`
}

// DAG执行实例
type DAGInstance struct {
    ID           string                  `json:"id"`
    WorkflowID   string                  `json:"workflow_id"`
    Status       DAGStatus               `json:"status"`  // PENDING/RUNNING/SUCCESS/FAILED
    NodeInstances map[string]*NodeInstance `json:"node_instances"`
    StartTime    time.Time               `json:"start_time"`
    EndTime      time.Time               `json:"end_time"`
}

// 执行状态机
// PENDING -> RUNNING -> SUCCESS/FAILED
//                  `-> 每个Node: PENDING -> RUNNING -> SUCCESS/FAILED/SKIPPED
```

#### 2.3.2 DAG调度算法

```go
// DAG调度器
type DAGScheduler struct {
    executorClient executor.ExecutorClient
}

func (s *DAGScheduler) Schedule(ctx context.Context, dag *DAGWorkflow, inst *DAGInstance) error {
    // 1. 构建依赖图
    graph := NewDependencyGraph(dag.Nodes)
    if err := graph.Validate(); err != nil {
        return fmt.Errorf("invalid DAG: %w", err)
    }

    // 2. 拓扑排序，获取执行顺序
    executionOrder, err := graph.TopologicalSort()
    if err != nil {
        return fmt.Errorf("circular dependency: %w", err)
    }

    // 3. 按顺序调度节点
    for _, nodeID := range executionOrder {
        node := dag.GetNode(nodeID)
        inst.NodeInstances[nodeID] = &NodeInstance{Status: PENDING}

        // 等待依赖节点完成
        if err := s.waitForDependencies(ctx, dag, inst, node); err != nil {
            inst.Status = FAILED
            return err
        }

        // 触发节点执行
        if err := s.triggerNode(ctx, dag, inst, node); err != nil {
            inst.Status = FAILED
            return err
        }
    }

    return nil
}

// 等待依赖节点完成
func (s *DAGScheduler) waitForDependencies(ctx context.Context, dag *DAGWorkflow, inst *DAGInstance, node *DAGNode) error {
    for _, depID := range node.DependsOn {
        depInst := inst.NodeInstances[depID]
        // 阻塞等待依赖完成
        for depInst.Status == RUNNING || depInst.Status == PENDING {
            select {
            case <-ctx.Done():
                return ctx.Err()
            case <-time.After(100 * time.Millisecond):
                // 重新读取状态
                depInst = s.reloadNodeInstance(depInst)
            }
        }
        if depInst.Status != SUCCESS {
            inst.NodeInstances[node.ID].Status = SKIPPED
            return fmt.Errorf("dependency %s failed", depID)
        }
    }
    return nil
}
```

### 2.4 监控告警功能

#### 2.4.1 指标采集

```go
// 自定义指标
var (
    // 任务调度指标
    TaskScheduleTotal = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "hive_task_schedule_total",
            Help: "Total number of tasks scheduled",
        },
        []string{"namespace", "task_type", "trigger_type"},
    )

    TaskScheduleDuration = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "hive_task_schedule_duration_seconds",
            Help:    "Task scheduling duration",
            Buckets: prometheus.DefBuckets,
        },
        []string{"namespace", "task_type"},
    )

    // 执行器指标
    ExecutorLoad = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "hive_executor_load",
            Help: "Current executor load",
        },
        []string{"executor_id", "executor_type"},
    )

    ExecutorTaskDuration = prometheus.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "hive_executor_task_duration_seconds",
            Help:    "Task execution duration",
            Buckets: []float64{.1, .5, 1, 5, 10, 30, 60, 120, 300},
        },
        []string{"executor_id", "task_type", "status"},
    )
)
```

#### 2.4.2 告警规则

```go
// 告警规则定义
type AlertRule struct {
    ID          string            `json:"id"`
    Name        string            `json:"name"`
    Namespace   string            `json:"namespace"`
    Condition   AlertCondition    `json:"condition"`
    Severity    AlertSeverity     `json:"severity"`   // critical/warning/info
    Channels    []string          `json:"channels"`   // dingtalk/wechat/email/sms
    Template    string            `json:"template"`
    Enabled     bool              `json:"enabled"`
    Cooldown    time.Duration     `json:"cooldown"`    // 告警冷却时间
}

type AlertCondition struct {
    Metric      string      `json:"metric"`
    Operator    string      `json:"operator"`  // >/< />=/<=/==/!=
    Value       float64     `json:"value"`
    Duration    time.Duration `json:"duration"`  // 持续时间
}

// 预定义告警规则
var DefaultAlertRules = []AlertRule{
    {
        Name:      "任务执行失败告警",
        Condition: AlertCondition{Metric: "task_failure_rate", Operator: ">", Value: 0.1, Duration: 5 * time.Minute},
        Severity:  "critical",
        Channels:  []string{"dingtalk", "email"},
        Template:  "任务失败率超过10%，请检查执行器状态",
    },
    {
        Name:      "执行器负载过高",
        Condition: AlertCondition{Metric: "executor_load", Operator: ">", Value: 0.9, Duration: 2 * time.Minute},
        Severity:  "warning",
        Channels:  []string{"dingtalk"},
        Template:  "执行器 {{ executor_id }} 负载过高",
    },
    {
        Name:      "调度延迟告警",
        Condition: AlertCondition{Metric: "schedule_delay_ms", Operator: ">", Value: 1000, Duration: 1 * time.Minute},
        Severity:  "warning",
        Channels:  []string{"wechat"},
        Template:  "任务调度延迟超过1秒",
    },
}
```

### 2.5 权限控制功能

#### 2.5.1 RBAC模型

```go
// 角色定义
const (
    RoleAdmin     = "admin"      // 超级管理员，所有权限
    RoleDeveloper = "developer"  // 开发者，可管理任务
    RoleOperator  = "operator"   // 操作员，可执行任务
    RoleViewer    = "viewer"     // 查看者，只读权限
)

// 权限矩阵
var RolePermissions = map[string][]Permission{
    RoleAdmin: {
        PermissionNamespaceCreate, PermissionNamespaceDelete,
        PermissionTaskCreate, PermissionTaskUpdate, PermissionTaskDelete,
        PermissionTaskExecute, PermissionTaskView,
        PermissionExecutorView, PermissionExecutorManage,
        PermissionUserCreate, PermissionUserUpdate, PermissionUserDelete,
        PermissionAlertManage, PermissionAlertView,
        PermissionAuditView,
    },
    RoleDeveloper: {
        PermissionTaskCreate, PermissionTaskUpdate,
        PermissionTaskExecute, PermissionTaskView,
        PermissionExecutorView,
        PermissionAlertView,
    },
    RoleOperator: {
        PermissionTaskExecute, PermissionTaskView,
        PermissionExecutorView,
        PermissionAlertView,
    },
    RoleViewer: {
        PermissionTaskView,
        PermissionExecutorView,
        PermissionAlertView,
    },
}

// 权限检查中间件
func PermissionMiddleware(required Permission) gin.HandlerFunc {
    return func(c *gin.Context) {
        user := c.MustGet("user").(*User)

        // Admin拥有所有权限
        if user.Role == RoleAdmin {
            c.Next()
            return
        }

        // 检查权限
        perms := RolePermissions[user.Role]
        if !contains(perms, required) {
            c.AbortWithStatusJSON(403, gin.H{"error": "permission denied"})
            return
        }

        c.Next()
    }
}
```

---

## 三、界面设计

### 3.1 整体布局

```
┌─────────────────────────────────────────────────────────────────────────────┐
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │  LOGO   │  蜂巢任务调度平台   │ 🔔 │ 👤 Jungle (Admin) │            │   │
│  └─────────────────────────────────────────────────────────────────────┘   │
├─────────────────────────────────────────────────────────────────────────────┤
│ ┌──────────┐ ┌──────────────────────────────────────────────────────────┐ │
│ │          │ │                                                          │ │
│ │  导航菜单 │ │                    主内容区                               │ │
│ │          │ │                                                          │ │
│ │ ┌──────┐ │ │ ┌──────────────────────────────────────────────────────┐ │ │
│ │ │首页   │ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ │ ┌──────┐ │ │ │                                                      │ │ │
│ │ │任务管理│ │ │ │                                                      │ │ │
│ │ │      │ │ │ │                                                      │ │ │
│ │ │ 任务列表│ │ │ │                                                      │ │ │
│ │ │ 创建任务│ │ │ │                                                      │ │ │
│ │ │ 任务模板│ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ │ ┌──────┐ │ │ │                                                      │ │ │
│ │ │执行管理│ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ │ ┌──────┐ │ │ │                                                      │ │ │
│ │ │执行器 │ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ │ ┌──────┐ │ │ │                                                      │ │ │
│ │ │监控中心│ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ │ ┌──────┐ │ │ │                                                      │ │ │
│ │ │告警管理│ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ │ ┌──────┐ │ │ │                                                      │ │ │
│ │ │系统管理│ │ │ │                                                      │ │ │
│ │ └──────┘ │ │ │                                                      │ │ │
│ └──────────┘ │ └──────────────────────────────────────────────────────┘ │ │
│              └──────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 3.2 首页 Dashboard

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              概览统计卡片                                  │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐        │
│  │   今日任务  │  │  运行中任务  │  │  执行成功率  │  │  执行器在线  │        │
│  │    12,345   │  │     156     │  │    99.2%    │  │     18/20   │        │
│  │   ↑12.5%   │  │    ↓3.2%   │  │   ↑0.3%    │  │   正常     │        │
│  └─────────────┘  └─────────────┘  └─────────────┘  └─────────────┘        │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                              实时监控图表                                   │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌────────────────────────────────┐  ┌────────────────────────────────┐   │
│  │   任务执行趋势 (近7天)          │  │   执行器负载分布               │   │
│  │   [折线图]                      │  │   [柱状图]                     │   │
│  │                                 │  │                                │   │
│  │   14k ┤        ╭─╮             │  │   100% ┤████                  │   │
│  │   12k ┤    ╭──╯  ╰──╮         │  │    80% ┤██████                │   │
│  │   10k ┤  ╭─╯        ╰─╮        │  │    60% ┤████████              │   │
│  │    8k ┤╭╯              ╰╮      │  │    40% ┤████████████          │   │
│  │       ╰──────────────────╯    │  │    20% ┤████████████████      │   │
│  └────────────────────────────────┘  └────────────────────────────────┘   │
│                                                                             │
│  ┌────────────────────────────────┐  ┌────────────────────────────────┐   │
│  │   任务类型分布                 │  │   任务执行耗时 Top10           │   │
│  │   [饼图]                       │  │   [列表]                       │   │
│  │                                 │  │                                │   │
│  │   Shell  35%                   │  │   1. 数据同步任务    45.2s     │   │
│  │   HTTP   28%                   │  │   2. 报表生成任务    32.1s     │   │
│  │   Java   20%                   │  │   3. 日志清洗任务    28.5s     │   │
│  │   Python 12%                   │  │   4. ...                       │   │
│  │   SQL    5%                    │  │                                │   │
│  └────────────────────────────────┘  └────────────────────────────────┘   │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                              最近执行记录                                   │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 任务名称        │ 类型   │ 状态      │ 开始时间         │ 耗时    │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │ 数据同步-订单   │ Shell │ ✅成功   │ 2026-07-09 10:30 │ 12.3s  │ │
│  │ 报表生成-日报   │ Python│ 🔄运行中 │ 2026-07-09 10:28 │ 45s    │ │
│  │ 库存同步        │ HTTP  │ ❌失败   │ 2026-07-09 10:25 │ 3.2s   │ │
│  │ 日志采集-错误日志│ Java  │ ✅成功   │ 2026-07-09 10:20 │ 8.1s   │ │
│  │ 数据库备份      │ SQL   │ ⏸️待执行 │ 2026-07-09 10:15 │ -      │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 3.3 任务创建页面

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         创建任务                                            │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 基础信息        │                                                         │
│  ├─────────────────┤                                                         │
│  │  任务名称:      │ [数据同步-订单表]                                        │
│  │                │                                                         │
│  │  任务类型:      │ ( ) Java  (●) Shell  ( ) HTTP  ( ) Python  ( ) SQL      │
│  │                │                                                         │
│  │  描述:         │ [定时同步订单数据到数据仓库]                               │
│  │                │                                                         │
│  │  命名空间:      │ [payment ▼]                                            │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 调度配置        │                                                         │
│  ├─────────────────┤                                                         │
│  │  调度方式:      │ (●) Cron   ( ) 固定间隔  ( ) 一次性  ( ) 手动            │
│  │                │                                                         │
│  │  Cron表达式:   │ [0 30 2 * * *]         💡 每晚2:30执行                    │
│  │                │                                                         │
│  │  时区:         │ [Asia/Shanghai ▼]                                        │
│  │                │                                                         │
│  │  下次执行:     │ 2026-07-10 02:30:00 (预览)                               │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 执行配置        │                                                         │
│  ├─────────────────┤                                                         │
│  │  执行器标签:    │ [env:prod] [region:cn-east]                             │
│  │                │                                                         │
│  │  超时时间:      │ [3600] 秒                                               │
│  │                │                                                         │
│  │  优先级:        │ ( ) P0  (●) P1  ( ) P2  ( ) P3                         │
│  │                │                                                         │
│  │  最大实例:      │ [1] (同一任务最大并发数)                                 │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 任务脚本        │                                                         │
│  ├─────────────────┤                                                         │
│  │ ┌─────────────────────────────────────────────────────────────────┐     │
│  │ │ #!/bin/bash                                                    │     │
│  │ │ # 订单数据同步脚本                                              │     │
│  │ │                                                                 │     │
│  │ │ DATE=$(date +%Y%m%d)                                           │     │
│  │ │ mysql -h$DB_HOST -u$DB_USER -p$DB_PASS \\                      │     │
│  │ │     -e "SELECT * FROM orders WHERE date='$DATE'" \\             │     │
│  │ │     > /data/orders_$DATE.csv                                   │     │     │
│  │ │                                                                 │     │
│  │ │ echo "同步完成: $DATE 共 $ROW 条记录"                           │     │     │
│  │ └─────────────────────────────────────────────────────────────────┘     │
│  │                                                                             │
│  │  支持变量: ${ETL_DATE} ${ETL增量} ${ETL_LAST_RUN}                          │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 重试策略        │                                                         │
│  ├─────────────────┤                                                         │
│  │  失败重试:      │ (●) 启用  ( ) 禁用                                       │
│  │                │                                                         │
│  │  最大重试次数:  │ [3] 次                                                  │
│  │                │                                                         │
│  │  重试间隔:     │ (●) 指数退避  ( ) 固定间隔                                │
│  │                │   初始 [10]秒  最多 [300]秒                              │
│  └─────────────────┘                                                         │
│                                                                             │
│                        [取消]                    [保存并创建]                 │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 3.4 执行监控页面

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         任务执行监控                                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  筛选: [任务名称 ▼] [执行状态 ▼] [时间范围 ▼] [执行器 ▼]    [🔍 搜索]       │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 实例ID          │ 任务名称      │ 状态    │ 执行器    │ 开始时间      │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │ ins_20260709_001│ 数据同步-订单 │ 🟢成功 │ exec-05 │ 10:30:00      │ │
│  │ ins_20260709_002│ 报表生成-日报 │ 🟡运行中│ exec-08 │ 10:28:15      │ │
│  │ ins_20260709_003│ 库存同步      │ 🔴失败 │ exec-03 │ 10:25:00      │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                         执行详情 - ins_20260709_002                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐        │
│  │ 任务名称     │ │ 执行器       │ │ 触发方式     │ │ 执行耗时     │        │
│  │ 报表生成-日报 │ │ exec-08      │ │ Cron         │ │ 45s / 60s    │        │
│  └──────────────┘ └──────────────┘ └──────────────┘ └──────────────┘        │
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │                           实时日志 (WebSocket)                        │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │  10:28:15 [INFO] 任务开始执行                                           │ │
│  │  10:28:16 [INFO] 加载配置: /etc/report/config.yaml                     │ │
│  │  10:28:17 [INFO] 连接数据库: mysql://db.internal:3306                  │ │
│  │  10:28:20 [INFO] 查询数据: SELECT ... FROM orders                      │ │
│  │  10:28:35 [INFO] 生成报表: /output/daily_report_20260709.pdf          │ │
│  │  10:28:40 [INFO] 上传OSS: bucket/reports/20260709/...                 │ │
│  │  10:28:43 [INFO] 发送通知: dingtalk webhook                           │ │
│  │  10:28:45 [INFO] 任务完成                                              │ │
│  │                                                                      │ │
│  │                                                                      │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │                           执行历史                                    │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │ 时间                │ 状态      │ 耗时      │ 错误信息                 │ │
│  │ 2026-07-09 10:28   │ 🟡运行中  │ 45s       │ -                       │ │
│  │ 2026-07-08 10:30   │ 🟢成功    │ 42s       │ -                       │ │
│  │ 2026-07-07 10:29   │ 🟢成功    │ 51s       │ -                       │ │
│  │ 2026-07-06 10:30   │ 🔴失败    │ 35s       │ Database connection...  │ │
│  │ 2026-07-05 10:28   │ 🟢成功    │ 48s       │ -                       │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
│                                          [重新执行] [取消执行] [导出日志]   │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 3.5 执行器管理页面

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         执行器管理                                          │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  状态: [全部▼] [在线(18)] [离线(1)] [繁忙(5)]              [🔍 搜索执行器]  │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 执行器ID      │ 名称       │ 类型  │ 标签           │ 状态 │ 负载   │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │ exec-01       │ 执行器-01  │ Shell │ env:prod       │ 🟢在线│ 45%   │ │
│  │ exec-02       │ 执行器-02  │ Java  │ env:prod,gpu   │ 🟢在线│ 60%   │ │
│  │ exec-03       │ 执行器-03  │ HTTP  │ env:prod       │ 🟡繁忙│ 85%   │ │
│  │ exec-04       │ 执行器-04  │ Python│ env:staging    │ 🟢在线│ 20%   │ │
│  │ ...           │ ...        │ ...   │ ...            │ ...  │ ...   │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 执行器详情: exec-01                                                │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │                                                                       │ │
│  │  基本信息                    实时监控                                │ │
│  │  ──────────────────────      ──────────────────────                  │ │
│  │  ID: exec-01                 CPU: [████████░░] 78%                   │ │
│  │  名称: 执行器-01             内存: [██████░░░░] 62%                   │ │
│  │  类型: Shell                 负载: [████░░░░░░] 45%                 │ │
│  │  IP: 10.0.1.101             任务数: 45 / 100                         │ │
│  │  端口: 8081                                                        │ │
│  │  状态: 🟢在线                                                     │ │
│  │  运行时长: 15天 6小时                                               │ │
│  │                                                                     │ │
│  │  标签:                                                                 │ │
│  │  ┌─────────┐ ┌─────────┐ ┌─────────┐ ┌─────────┐                   │ │
│  │  │env:prod │ │team:ops │ │region:cn│ │         │                   │ │
│  │  └─────────┘ └─────────┘ └─────────┘ └─────────┘                   │ │
│  │                                                                     │ │
│  │  操作: [编辑标签] [查看日志] [禁用] [删除]                           │ │
│  │                                                                     │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### 3.6 告警配置页面

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         告警管理                                            │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  [全部(12)] [启用(10)] [禁用(2)] [+ 创建告警规则]                            │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐ │
│  │ 告警名称              │ 条件                   │ 级别 │ 渠道  │ 状态 │ │
│  ├──────────────────────────────────────────────────────────────────────┤ │
│  │ 任务执行失败告警       │ 失败率 > 10%          │ 🔴严重│ 钉钉  │ 启用 │ │
│  │ 执行器负载过高        │ 负载 > 90%           │ 🟡警告│ 企业微信│ 启用 │ │
│  │ 调度延迟告警          │ 延迟 > 1秒            │ 🟡警告│ 邮件  │ 启用 │ │
│  │ 执行超时告警          │ 超时次数 > 5         │ 🔴严重│ 钉钉  │ 启用 │ │
│  │ 执行器离线            │ 离线 > 2分钟         │ 🔴严重│ 短信  │ 禁用 │ │
│  └──────────────────────────────────────────────────────────────────────┘ │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                         创建告警规则                                         │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 规则信息        │                                                         │
│  ├─────────────────┤                                                         │
│  │  规则名称:      │ [任务执行失败告警]                                      │
│  │  告警级别:      │ (●) 严重  ( ) 警告  ( ) 提示                             │
│  │  描述:         │ [监控任务执行失败率]                                      │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 触发条件        │                                                         │
│  ├─────────────────┤                                                         │
│  │  指标:         │ [任务执行失败率 ▼]                                        │
│  │                │ 任务执行失败率 / 任务执行超时数 / 执行器负载 / ...       │
│  │                │                                                         │
│  │  条件:         │ [> ▼]  [10] [% ▼]                                       │
│  │                │                                                         │
│  │  持续时间:     │ [5] 分钟 (指标超过阈值持续此时间才触发)                   │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 通知渠道        │                                                         │
│  ├─────────────────┤                                                         │
│  │  ☑ 钉钉机器人   │ [webhook地址 ________________]                          │
│  │  ☑ 企业微信     │ [webhook地址 ________________]                          │
│  │  ☐ 邮件         │ [收件人: admin@company.com]                             │
│  │  ☐ 短信         │ [手机号: 138****8888]                                   │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 消息模板        │                                                         │
│  ├─────────────────┤                                                         │
│  │ ┌─────────────────────────────────────────────────────────────────┐     │
│  │ │ 🔴 【{{ alert_name }}】                                          │     │
│  │ │                                                                 │     │
│  │ │ 告警级别: {{ severity }}                                       │     │
│  │ │ 发生时间: {{ start_time }}                                    │     │
│  │ │                                                                 │     │
│  │ │ 告警详情:                                                       │     │
│  │ │ - 指标: {{ metric_name }}                                      │     │
│  │ │ - 当前值: {{ current_value }}                                 │     │
│  │ │ - 阈值: {{ threshold }}                                       │     │
│  │ │                                                                 │     │
│  │ │ 请相关人员及时处理。                                            │     │
│  │ └─────────────────────────────────────────────────────────────────┘     │
│  └─────────────────┘                                                         │
│                                                                             │
│  ┌─────────────────┐                                                         │
│  │ 高级配置        │                                                         │
│  ├─────────────────┤                                                         │
│  │  告警冷却:     │ [30] 分钟 (同一告警触发后的冷却时间)                      │
│  │  生效时间:     │ [00:00 - 23:59]  (留空表示全天)                           │
│  └─────────────────┘                                                         │
│                                                                             │
│                        [取消]                    [保存]                    │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## 四、性能设计

### 4.1 性能目标

| 指标 | 目标值 | 测量方法 | 告警阈值 |
|------|--------|----------|----------|
| 调度吞吐量 | 5000 任务/秒 | 压测 10min 平均值 | < 4000 |
| API P99 延迟 | < 50ms | 全量 API 请求 | > 100ms |
| API P95 延迟 | < 30ms | 全量 API 请求 | > 50ms |
| 任务分发延迟 | < 100ms | 触发到执行器领取 | > 200ms |
| 执行器吞吐量 | 1000 任务/秒/节点 | 独立压测 | < 800 |
| 系统可用性 | 99.99% | 月度统计 | < 99.9% |
| 故障恢复时间 | < 10秒 | 故障注入测试 | > 30秒 |

### 4.2 性能优化策略

#### 4.2.1 数据库优化

```sql
-- 关键索引优化
-- 1. 任务扫描高频查询
ALTER TABLE hive_task ADD INDEX idx_next_run_time (next_run_time, enabled, status);

-- 2. 执行记录查询
ALTER TABLE hive_task_instance ADD INDEX idx_task_trigger (task_id, trigger_time DESC);

-- 3. 分页查询优化 (延迟关联)
SELECT t.*,
    (SELECT name FROM hive_namespace ns WHERE ns.id = t.namespace_id) as namespace_name
FROM hive_task t
ORDER BY t.id
LIMIT 100 OFFSET 10000;

-- 4. 读写分离
-- 写操作 -> Master
-- 读操作 -> Slave (强制走从库)
SELECT /*+ read_from_replica() */ * FROM hive_task_instance WHERE task_id = ?;
```

#### 4.2.2 缓存设计

```go
// 多级缓存
type MultiLevelCache struct {
    // L1: 本地缓存 (Guardian/RCU)
    local  *RCache
    // L2: Redis 分布式缓存
    redis  *redis.Client
    // L3: MySQL (永久存储)
    mysql  *sqlx.DB
}

// 缓存键设计
const (
    CacheKeyTask        = "hive:task:%d"         // 任务详情 (TTL: 5min)
    CacheKeyExecutor    = "hive:executor:%s"      // 执行器详情 (TTL: 1min)
    CacheKeyNamespace   = "hive:ns:%d"            // 命名空间 (TTL: 10min)
    CacheKeyCronNext    = "hive:cron:next:%d"     // 下次执行时间 (TTL: 实际间隔)
    CacheKeyLeader      = "hive:leader"          // Leader状态 (无TTL)
)

// 缓存预热
func (c *MultiLevelCache) Warmup(ctx context.Context) error {
    // 1. 预热热门任务 (Top 1000)
    tasks, _ := c.mysql.QueryContext(ctx, `
        SELECT * FROM hive_task
        WHERE enabled = true
        ORDER BY execution_count DESC
        LIMIT 1000
    `)
    for _, task := range tasks {
        c.Set(CacheKeyTask, task.ID, task, 5*time.Minute)
    }

    // 2. 预热命名空间
    namespaces, _ := c.mysql.QueryContext(ctx, `SELECT * FROM hive_namespace`)
    for _, ns := range namespaces {
        c.Set(CacheKeyNamespace, ns.ID, ns, 10*time.Minute)
    }

    return nil
}
```

#### 4.2.3 连接池优化

```go
// MySQL连接池配置
func NewMySQLPool() *sqlx.DB {
    db, _ := sqlx.Connect("mysql", os.Getenv("MYSQL_DSN"))

    // 通用配置
    db.SetMaxOpenConns(100)
    db.SetMaxIdleConns(20)
    db.SetConnMaxLifetime(time.Hour)

    // 读写分离连接池 (ProxySQL)
    // Read: 80% 流量 -> Slave
    // Write: 20% 流量 -> Master

    return db
}

// Redis连接池配置
func NewRedisPool() *redis.Client {
    return redis.NewClient(&redis.Options{
        Addr:         os.Getenv("REDIS_ADDR"),
        PoolSize:     100,              // 100k 并发支撑
        MinIdleConns: 10,
        ReadTimeout:  3 * time.Second,
        WriteTimeout: 3 * time.Second,
        PoolTimeout:  4 * time.Second,
    })
}

// gRPC连接池
func NewGRPCPool(target string) *grpc.Pool {
    return grpc.NewPool(target,
        grpc.WithInitialWindowSize(1<<30),    // 窗口大小 1GB
        grpc.WithInitialConnWindowSize(1<<30),
        grpc.WithMaxMsgSize(64<<20),          // 最大消息 64MB
    )
}
```

#### 4.2.4 并发模型

```go
// Scheduler并发模型
type SchedulerConcurrency struct {
    // 任务扫描协程池
    scanWorkers int = 10

    // 任务分发协程池
    dispatchWorkers int = 100

    // 使用errgroup控制并发
    scanGroup    *errgroup.Group
    dispatchGroup *errgroup.Group
}

// 批量扫描优化
func (s *SchedulerConcurrency) BatchScan(ctx context.Context) error {
    tasks, err := s.fetchDueTasks(ctx)
    if err != nil {
        return err
    }

    // 并发分发 (限制100并发)
    sem := make(chan struct{}, 100)
    var wg sync.WaitGroup

    for _, task := range tasks {
        wg.Add(1)
        go func(t *Task) {
            defer wg.Done()
            sem <- struct{}{}
            defer func() { <-sem }()

            if err := s.dispatchTask(ctx, t); err != nil {
                log.Errorf("dispatch failed: %v", err)
            }
        }(task)
    }

    wg.Wait()
    return nil
}

// Executor并发模型
type ExecutorConcurrency struct {
    // Worker池 (CPU密集型调整)
    maxWorkers int = 100   // CPU: 核心数*2, IO: 100+

    // 任务队列 (有界队列，背压控制)
    taskQueueSize int = 1000

    // 优雅关闭
    shutdownTimeout time.Duration = 30 * time.Second
}

// 背压机制
func (e *ExecutorConcurrency) SubmitTask(task *TaskExecution) error {
    select {
    case e.taskQueue <- task:
        return nil
    case <-time.After(5 * time.Second):
        return ErrQueueFull
    default:
        // 队列满，触发扩容通知
        e.notifyScaleOut()
        return ErrQueueFull
    }
}
```

### 4.3 容量规划

#### 4.3.1 资源需求计算

```go
// 容量计算公式
type CapacityCalculator struct{}

func (c *CapacityCalculator) Calculate(req *CapacityReq) *CapacityPlan {
    // 1. 计算日任务量
    dailyTasks := c.estimateDailyTasks(req)

    // 2. 计算峰值QPS
    peakQPS := c.estimatePeakQPS(dailyTasks)

    // 3. 计算调度器资源
    schedulerCPU := peakQPS / 5000 * 1.0 // 5000任务/秒需要1核CPU
    schedulerMem := 512 // MB

    // 4. 计算执行器资源
    execCPU := c.estimateExecutorCPU(req.TaskTypes)
    execMem := c.estimateExecutorMem(req.TaskTypes)
    execCount := c.calculateExecutorCount(dailyTasks, execCPU, execMem)

    // 5. 计算存储资源
    mysqlStorage := c.estimateMySQLStorage(dailyTasks)
    clickhouseStorage := c.estimateCHStorage(dailyTasks, 30) // 30天保留

    return &CapacityPlan{
        SchedulerReplicas:  c.scheduleReplicas(peakQPS),
        ExecutorReplicas:    execCount,
        MySQLInstances:      c.mysqlReplicas(req.Availability),
        RedisInstances:      6, // 集群模式最小6节点
        EtcdInstances:       3, // 集群模式最小3节点
        KafkaBrokers:        3,
        ClickHouseNodes:     2,
        TotalNodes:         25, // 估算总节点数
    }
}

// 示例: 大型场景
// 日任务量: 500万
// 峰值QPS: 50000
// 调度器: 5节点 (10核CPU each)
// 执行器: 20节点 (8核CPU/32GB each)
// 总计: ~25台服务器
```

#### 4.3.2 容量规划表

| 场景 | 日任务量 | 峰值QPS | 调度器 | 执行器 | MySQL | Redis | Etcd | Kafka | 节点总数 |
|------|----------|---------|--------|--------|-------|-------|------|-------|----------|
| 小型 | < 10万 | 500 | 2 | 3 | 1主1从 | 3节点 | 3节点 | - | 8 |
| 中型 | 10-100万 | 5000 | 3 | 8 | 1主2从 | 6节点 | 3节点 | 3节点 | 18 |
| 大型 | 100-1000万 | 50000 | 5 | 20 | 1主3从 | 6节点 | 3节点 | 3节点 | 35 |

### 4.4 压测方案

#### 4.4.1 压测场景

```yaml
# k6 压测脚本
scenarios:
  # 场景1: API吞吐测试
  - name: "API吞吐量测试"
    executor: constant-arrival-rate
    rate: 5000  # 5000 QPS
    duration: 10m
    preAllocatedVUs: 200
    maxVUs: 500
    steps:
      - name: "创建任务"
        request:
          method: POST
          url: "/api/v1/tasks"
          body:
            name: "load-test-task"
            task_type: "shell"
            cron_expression: "0/5 * * * * *"

  # 场景2: 调度压力测试
  - name: "调度引擎测试"
    executor: ramping-vus
    startVUs: 0
    endVUs: 100
    stages:
      - duration: 2m  target: 50
      - duration: 5m  target: 100
      - duration: 2m  target: 0
    executors:
      - name: "executor-stress"
        count: 10
        each:
          task_type: "shell"
          script: "sleep 1"

  # 场景3: 故障恢复测试
  - name: "故障恢复测试"
    executor: external
    stages:
      - 0s: 正常运行
      - 30s: Kill Leader
      - 35s: 检查故障转移
      - 60s: 恢复 Leader
```

#### 4.4.2 压测指标采集

```bash
#!/bin/bash
# 压测监控脚本

# 启动压测
k6 run load-test.js &

# 采集指标
while true; do
    echo "=== System Metrics ==="
    top -bn1 | grep "Cpu(s)"
    free -h

    echo "=== Network ==="
    ss -s

    echo "=== MySQL ==="
    mysql -e "SHOW STATUS LIKE 'Threads_connected';"
    mysql -e "SHOW STATUS LIKE 'QPS%';"

    echo "=== Redis ==="
    redis-cli info stats | grep ops

    echo "=== Scheduler ==="
    curl -s localhost:8080/metrics | grep hive_task_schedule

    sleep 10
done
```

---

## 附录

### A. 技术选型理由

| 组件 | 选型 | 理由 |
|------|------|------|
| Etcd | v3.5 | Go编写，Raft协议，天然支持服务发现和分布式锁 |
| Redis | v7 | Stream支持消息队列，Cluster高可用，Pub/Sub事件通知 |
| MySQL | v8.0 | 事务支持，成熟稳定，读写分离方案成熟 |
| Kafka | v3.0 | 高吞吐，日志持久化，事件溯源 |
| ClickHouse | v23 | 列式存储，时序优化，压缩率高 |
| Kubernetes | v1.28 | 事实标准，HPA自动扩缩容 |

### B. 部署检查清单

- [ ] Etcd 集群健康 (3节点)
- [ ] Redis Cluster 健康 (6节点)
- [ ] MySQL 主从同步正常
- [ ] Kafka Broker ISR正常
- [ ] ClickHouse 表创建完成
- [ ] Scheduler Leader选举正常
- [ ] Executor 注册成功
- [ ] API 网关路由正确
- [ ] 监控指标正常采集
- [ ] 告警规则已配置
- [ ] 日志收集正常
- [ ] 链路追踪已开启

### C. 运维命令

```bash
# 查看调度器Leader
kubectl exec -it scheduler-0 -n hive-system -- etcdctl get /hive/scheduler/leader

# 查看执行器列表
kubectl exec -it scheduler-0 -n hive-system -- etcdctl get /hive/executors/ --prefix

# 手动触发故障转移
kubectl exec -it scheduler-0 -n hive-system -- kill 1

# 查看任务队列深度
redis-cli -h redis.hive-system XLEN hive:tasks:pending

# 导出执行日志
kubectl exec -it mysql-0 -n hive-system -- mysql -e "SELECT * FROM hive_task_instance WHERE ..." > execution.log
```

---

_文档版本：v1.0_  
_编制日期：2026-07-09_  
_作者：蜂巢技术团队_
