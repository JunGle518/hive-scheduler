# 「蜂巢」架构设计说明书（Architecture Design Specification）

> 版本：v1.0  ·  适用：面试 / 技术方案展示  ·  配套：ARCHITECTURE_DIAGRAM.md、ADR-*.md

---

## 0. 文档定位

| 维度 | 说明 |
|------|------|
| 读者 | 面试官 / 技术评审 / 高级研发 |
| 目标 | 5 分钟讲清"为什么这么设计"，30 分钟讲清"每一处权衡怎么落地" |
| 与既有文档关系 | `PROPOSAL.md` = 产品视角 · `DETAIL_DESIGN.md` = 实现视角 · **本文件 = 架构权衡视角** |
| 不重复内容 | 任务模型、字段定义、API 列表、部署脚本（见 `DETAIL_DESIGN.md`） |

---

## 1. 一页纸摘要（TL;DR）

**蜂巢 = "调度一致性优先 + 执行隔离 + 多语言 Worker + 可观测内建" 的分布式任务调度平台。**

| 关键指标 | 目标 | 关键支撑 |
|----------|------|----------|
| 吞吐 | 5000 任务/秒 | 时间轮 + 分片 + 异步分发 |
| 延迟 | API P99 < 50ms | Gin + 内存索引 + 本地缓存 |
| 可用性 | 99.99%（年停机 ≤ 52min） | Leader 选举 + 多活 + 降级开关 |
| 一致性 | 同一任务**最多执行一次**（at-least-once + 幂等校验） | Etcd 租约 + DB 唯一约束 + 版本号 |
| 扩展 | 横向扩 Executor 即可 | Worker 无状态 + K8s HPA |

---

## 2. 架构原则（Why before How）

面试必问"你为什么这么设计"——以下 6 条原则是整个架构的根：

| # | 原则 | 含义 | 反例（如果违反） |
|---|------|------|------------------|
| P1 | **调度与执行分离** | Scheduler 只管"什么时候跑"，不管"怎么跑" | Executor 故障炸整个调度 |
| P2 | **Leader 唯一** | 同一时刻只有一个调度大脑 | 多实例重复触发，重复扣款 |
| P3 | **任务状态外置** | 调度内存里**不持久化业务状态**，全在 DB + Etcd | 进程崩了任务丢 |
| P4 | **失败有据可查** | 每次执行必留 trace_id + 全链路日志 | 出了问题只能猜 |
| P5 | **配置即代码** | 所有调度规则可 YAML/JSON 描述、可 Git 版本化 | 改 cron 表达式靠 SSH 改文件 |
| P6 | **优雅降级 > 硬扛** | 监控/告警挂了不影响调度主链路 | 一个告警平台故障全站雪崩 |

---

## 3. 总体架构（C4 Level 1 — System Context）

```
            ┌────────────────────────────────────────────────────────────┐
            │                       外部世界                              │
            │                                                            │
  ┌─────────┴────────┐    ┌──────────────┐    ┌────────────────────────┴─┐
  │  业务系统 A/B/C   │    │  运维人员     │    │   第三方回调 (WebHook)   │
  │  (Java/Go/Python)│    │  (Web Console)│    │   飞书/钉钉/Slack/PagerDuty│
  └─────────┬─────────┘    └──────┬───────┘    └──────────────┬───────────┘
            │ HTTP/gRPC           │ HTTPS                    │ HTTP
            │ (注册任务/触发)      │ (CRUD/查询)              │ (告警回调)
            ▼                     ▼                          ▲
  ═══════════════════════════════════════════════════════════════════════
                    ┌──────────────────────────────────┐
                    │           蜂巢 Hive Scheduler      │
                    │                                  │
                    │   Gateway ── Scheduler ── Executor│
                    │      │           │           │   │
                    │      └───── Monitor ───────────┘   │
                    └────┬──────────────────┬────────────┘
                         │                  │
                    ┌────▼─────┐      ┌─────▼──────┐
                    │  Etcd    │      │  MySQL/PG  │
                    │ (协调)   │      │ (任务存储) │
                    └──────────┘      └────────────┘
  ═══════════════════════════════════════════════════════════════════════
```

**系统外部角色只有 3 类**：业务调用方、运维人员、第三方通知通道。

---

## 4. 核心组件职责（C4 Level 2 — Container）

| 容器 | 职责 | **不**做什么 | 关键依赖 |
|------|------|--------------|----------|
| **Gateway** | 协议适配、鉴权、限流、熔断、灰度路由 | 不调度任务、不持久化状态 | Redis, Etcd (路由表) |
| **Scheduler** (Leader x1 + Follower N) | 时间轮扫描、分片、Leader 选举、任务编排 | 不执行任务代码、不直接对外 | Etcd, MySQL, Redis |
| **Executor** (无状态, N 个) | 拉取任务、隔离执行、回报结果、上报日志 | 不主动调度、不存任务元数据 | MySQL, Redis (Sharded) |
| **Monitor** | 指标采集 (Prometheus)、日志聚合、告警判定、审计查询 | 不修改任务状态、不调度 | MySQL, Loki/ES, Prometheus |
| **Web Console** (Vue3 + AntD) | 任务 CRUD、监控大盘、权限管理 | 不直接连 DB（只走 API） | Gateway |
| **CLI / SDK** | 业务方接入（Java/Go/Python SDK） | — | gRPC/HTTP |

> **面试要点**：为什么 Scheduler 拆 Leader/Follower？
> 因为同一时刻只能有一个大脑出"触发"动作（避免重复触发），但读 API（查询、列表）可以走 Follower 提升吞吐。

---

## 5. 三高设计（High Concurrency / Performance / Availability）

### 5.1 高并发 —— 5000 任务/秒怎么来的？

```
                    ┌─────────────────┐
                    │  Scheduler LB   │  ← Nginx/Envoy，3 副本
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              ▼              ▼              ▼
        ┌─────────┐    ┌─────────┐    ┌─────────┐
        │Sch-0(主)│    │Sch-1    │    │Sch-2    │   ← Leader/Follower
        └────┬────┘    └────┬────┘    └────┬────┘    角色由 Etcd 选举
             │              │              │
             └──────────────┼──────────────┘
                            ▼
                    ┌───────────────┐
                    │  分片调度      │   ← 1 个 Leader 拆 256 个 slot
                    │  slot 0..255  │      每 slot 独立 goroutine
                    └───────┬───────┘
                            │
                  ┌─────────┼─────────┐
                  ▼         ▼         ▼
              Redis  Redis  Redis  Redis
              shrd0  shrd1  shrd2  shrd3      ← Executor 端按 hash 拉取
```

**三层并发模型**：

1. **集群层**：多 Scheduler 实例分担 API 流量（Leader 仅负责调度触发，读流量 Follower 可服务）。
2. **分片层**：Leader 内部把任务按 `task_id % 256` 拆分到 256 个时间轮槽位，每个槽位独立 goroutine，避免锁竞争。
3. **执行层**：Executor 端按 Redis 分片拉取，**pull 模型天然背压**——下游慢不会拖垮上游。

**关键参数**：

| 参数 | 值 | 来源 |
|------|-----|------|
| 时间轮槽位数 | 256 | 2^8，hash 均匀 + goroutine 数适中 |
| 时间轮 tick | 100ms | 调度精度 + CPU 占用平衡 |
| 单 Leader 分片并发 | 256 goroutine | 调度和 IO 分离 |
| Redis 队列分片数 | 16 | 与 Executor 副本数匹配 |
| 单 Executor Worker 数 | CPU 核数 × 4 | IO 密集型 |

---

### 5.2 高性能 —— P99 < 50ms 怎么保证？

| 阶段 | 延迟预算 | 优化手段 |
|------|----------|----------|
| 网关接入 | 1ms | Gin 路由预编译 + sync.Pool 复用 ctx |
| 鉴权 | 2ms | JWT 本地验签（公钥缓存），不走中心 |
| 限流 | < 1ms | Redis Lua 令牌桶单次 RTT < 0.5ms |
| 业务校验 | 2ms | 规则预编译（cron 解析缓存） |
| DB 写入 | 10ms | 批量写（100 条/批）+ 索引最优化 |
| 触发通知 | 5ms | Redis LPUSH（分片队列） |
| 返回 | < 1ms | — |
| **合计** | **< 22ms** | 留 28ms 给网络 + GC |

**内存索引**：任务元数据在 Scheduler 启动时**全量加载到内存**（10w 任务 ≈ 50MB），查询不走 DB。

**对象池**：高频创建的对象（TaskInstance、Event）走 `sync.Pool`，实测 GC 频率下降 60%。

---

### 5.3 高可用 —— 99.99% 怎么做到？

#### 5.3.1 故障模型与对策矩阵

| 故障 | 概率 | 影响 | 对策 |
|------|------|------|------|
| Scheduler Leader 宕机 | 中 | 调度暂停 | Etcd 选举，< 3s 切换 |
| Scheduler 整个集群宕机 | 低 | 调度暂停 | Executor 仍能执行已派发任务；DB 中任务保留，恢复后追赶 |
| Executor 单节点宕机 | 高 | 该节点任务卡住 | Executor 无状态，重启后从 DB 拉取 RUNNING 中任务继续 |
| Executor 全集群宕机 | 极低 | 任务积压 | 任务入 Redis 队列，重启后加速消费 |
| Etcd 不可用 | 极低 | Leader 选不出 | 旧 Leader 继续工作（脑裂风险由租约控制），新 Leader 等恢复后选出 |
| MySQL 不可用 | 低 | 新任务注册失败 | 降级到只读模式；已派发任务继续 |
| Redis 不可用 | 低 | 派发失败 | 降级为 DB 轮询模式（性能降级，不可用降级） |
| 网络分区 | 中 | 跨区不一致 | 多数派写入 + 业务幂等兜底 |

#### 5.3.2 RTO / RPO

| 场景 | RTO | RPO |
|------|-----|-----|
| Scheduler 单点故障 | < 3s | 0（任务状态在 DB） |
| Scheduler 全集群故障 | < 5min | 0（恢复后从 DB 追跑） |
| Executor 故障 | < 30s | 0（DB 中 RUNNING 任务可重试） |
| DB 故障 | < 1min | < 1s（主从半同步） |
| 机房整体故障 | < 30min（切流） | < 1s（多活） |

---

## 6. 限流（Rate Limiting）

### 6.1 分层限流策略

```
客户端
  │ (1) 网关层：租户级 QPS 限流        ← 防止恶意/失控租户
  ▼
Gateway
  │ (2) 用户/应用级 QPS + 并发限流     ← 防止单租户打满
  ▼
Scheduler
  │ (3) 任务类型级 并发限流            ← 防止某类任务占满资源
  ▼
Executor
  │ (4) Worker 槽位限流                ← 物理资源硬上限
```

### 6.2 算法选择

| 层级 | 算法 | 原因 |
|------|------|------|
| 入口 QPS | **令牌桶** | 支持突发流量，平滑限流 |
| 并发控制 | **滑动窗口 + 计数** | 精度高，实现简单 |
| 资源隔离 | **信号量** (channel) | 精确控制并发上限 |

**令牌桶 Redis Lua 实现要点**：

```lua
-- KEYS[1]=bucket_key, ARGV[1]=capacity, ARGV[2]=rate, ARGV[3]=now, ARGV[4]=cost
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local cost = tonumber(ARGV[4])

local data = redis.call('HMGET', KEYS[1], 'tokens', 'last')
local tokens = tonumber(data[1]) or capacity
local last = tonumber(data[2]) or now

local delta = math.max(0, now - last) * rate / 1000
tokens = math.min(capacity, tokens + delta)
local ok = tokens >= cost and 1 or 0
if ok == 1 then tokens = tokens - cost end
redis.call('HMSET', KEYS[1], 'tokens', tokens, 'last', now)
redis.call('PEXPIRE', KEYS[1], 60000)
return ok
```

### 6.3 限流规则维度

| 维度 | 示例 | 默认值 |
|------|------|--------|
| 全局 | 平台总 QPS | 100,000 |
| 租户 | 单租户 QPS | 1,000 |
| 应用 | 单应用 QPS | 500 |
| 用户 | 单用户 QPS | 50 |
| IP | 单 IP QPS | 20 |
| 任务类型 | 单任务类型并发 | 100 |

返回统一 `429 Too Many Requests`，响应头带：
- `X-RateLimit-Limit`
- `X-RateLimit-Remaining`
- `Retry-After`

---

## 7. 熔断（Circuit Breaker）

### 7.1 熔断对象

不是所有下游都熔断——只熔断"**远端 + 慢 + 可降级**"的服务：

| 熔断对象 | 阈值（错误率） | 熔断时长 | 降级策略 |
|----------|----------------|----------|----------|
| MySQL | 50% / 10s | 30s | 走只读缓存 |
| Redis | 50% / 5s | 15s | 走本地缓存 |
| Etcd | 30% / 5s | 10s | 保留旧 Leader |
| 告警通道 | 80% / 30s | 60s | 消息进本地队列重试 |
| **Scheduler ↔ Executor** | 20% / 10s | 20s | 任务暂存 DB，等恢复 |

> **反例**：不熔断 DB 是大忌——一旦 DB 慢，所有请求堆积，30 秒后整个集群雪崩。

### 7.2 三态状态机

```
       失败率超阈值                半开探测成功
  ┌──────┐ ─────────────▶ ┌──────┐ ─────────────▶ ┌──────┐
  │Closed│                │ Open │                │Half- │
  │ 正常 │ ◀───────────── │ 熔断 │                │ Open │
  └──────┘   半开探测失败  └──────┘                └──────┘
     ▲                                                  │
     └──────────────────────────────────────────────────┘
                       探测成功 → Closed
```

### 7.3 熔断关键参数

- **窗口**：10s 滑动窗口，最少 20 个请求才评估（防小流量误判）
- **半开探测**：放行 1 个请求试探，成功 → Closed，失败 → Open 再等 20s
- **分级熔断**：网关 → 调度 → 执行 三层独立熔断，避免级联

---

## 8. 降级（Degradation）

### 8.1 降级优先级（核心原则）

**保住"调度主链路"，砍掉"锦上添花"功能**：

| 优先级 | 功能 | 降级策略 |
|--------|------|----------|
| P0（保） | 任务触发、执行、状态回报 | **永不降级** |
| P1（保） | 鉴权、限流 | 鉴权降级为白名单；限流降级为本地计数 |
| P2（缓） | 实时日志推送 | 降级为只存 DB，事后查询 |
| P3（可砍） | 监控指标上报 | 本地聚合后批量上报，丢部分精度 |
| P4（可砍） | 告警通知 | 进重试队列，30min 内合并发送 |
| P5（必砍） | Web Console 非核心功能（统计报表、趋势图） | 返回 503 + 维护页 |

### 8.2 降级开关实现

```yaml
# config/degrade.yaml
degrade:
  global: false                     # 全局熔断（紧急时一键开启）
  rules:
    - feature: realtime_log
      condition: cpu > 85%
      action: fallback_to_db
    - feature: alert_notify
      condition: error_rate > 50%
      action: queue_local
    - feature: metrics_export
      condition: queue_backlog > 100000
      action: sample_50%
```

降级判定走**两个独立信号**：
1. **资源信号**：CPU/内存/队列深度
2. **业务信号**：错误率/延迟 P99

任一触发即生效；两个都恢复才退出降级（防抖动）。

### 8.3 限流/熔断/降级的关系（面试高频）

```
       ┌──────────┐
请求 → │  限流     │ → 拒流量（429）           ← 第一道：拒绝过多请求
       └────┬─────┘
            ▼
       ┌──────────┐
       │  熔断     │ → 快速失败（fallback）     ← 第二道：切断故障下游
       └────┬─────┘
            ▼
       ┌──────────┐
       │  降级     │ → 砍功能保核心              ← 第三道：牺牲非核心
       └────┬─────┘
            ▼
         正常服务
```

**关系**：
- 限流是**入口**问题（"别进来太多"）
- 熔断是**出口**问题（"下游不行别硬调"）
- 降级是**内部**问题（"自己不行砍功能"）

---

## 9. 微服务治理

### 9.1 服务发现与注册

```
┌─────────┐  PUT /hive/scheduler/leader  ┌──────┐
│Scheduler │ ──────────────────────────▶ │ Etcd │
│  节点    │  PUT /hive/executor/ip-1      │      │
└─────────┘ ─────────────────────────────▶│      │
                                        │      │
┌─────────┐  GET /hive/executor/...      │      │
│Scheduler │ ◀─── watch ─────────────────│      │
└─────────┘                              └──────┘
```

- **Scheduler** 用 Etcd 做 Leader 选举 + 元信息广播
- **Executor** 注册到 Etcd（带租约），Scheduler 通过 watch 感知上下线
- 健康检查：**主动心跳（5s）+ 被动探测（30s 超时）** 双重

### 9.2 负载均衡

| 调用方 | 被调方 | 策略 |
|--------|--------|------|
| Client → Gateway | 多 Gateway | DNS + 客户端重试 |
| Gateway → Scheduler | 多 Scheduler | 一致性 hash（按 task_id） |
| Scheduler → Executor | 多 Executor | **加权轮询 + 实时负载** |
| Executor → MySQL | 主从 | 读写分离 |

**Executor 实时负载采集**：每 5s 上报 `{cpu, mem, running_count}` 到 Etcd，Scheduler 优先选低负载节点。

### 9.3 流量调度

- **灰度发布**：Scheduler 支持按 `task_id % 100` 路由到新版本 Executor
- **蓝绿切换**：通过 Etcd 配置中心秒级切换
- **地域就近**：Gateway 根据客户端 IP 路由到最近机房

---

## 10. 可观测性（内建，零侵入）

### 10.1 三大支柱

| 支柱 | 工具 | 关键指标 / 日志 |
|------|------|----------------|
| Metrics | Prometheus | `hive_task_dispatch_total`、`hive_task_latency_seconds` |
| Logs | Loki / ELK | 结构化 JSON，含 `trace_id`、`task_id`、`tenant_id` |
| Traces | Jaeger / OpenTelemetry | 全链路 trace，关键路径打 span |

### 10.2 必须监控的核心 SLI

| SLI | 告警阈值 | 响应 |
|-----|----------|------|
| 任务触发延迟 P99 | > 1s | 钉钉 + PagerDuty |
| 任务执行失败率 | > 5%（5min） | 钉钉群 |
| 调度队列堆积 | > 10w | 钉钉 + 自动扩容 |
| Leader 切换次数 | > 3 次/h | 钉钉 + 排查 |
| DB 主从延迟 | > 5s | 钉钉 + DBA |

### 10.3 链路追踪关键 Span

```
[API] /v1/task/trigger
  └─ [Auth] JWT verify (2ms)
     └─ [RateLimit] check (0.5ms)
        └─ [Scheduler] submit (5ms)
           ├─ [Etcd] acquire_lock (1ms)
           ├─ [MySQL] insert_task (8ms)
           └─ [Redis] lpush_queue (1ms)
              └─ [Executor] pull (50ms)
                 └─ [Worker] execute (200ms)
                    └─ [MySQL] update_status (5ms)
```

---

## 11. 数据一致性

### 11.1 任务状态机

```
   ┌──────┐ trigger  ┌────────┐ dispatch ┌────────┐
   │ NEW  │ ───────▶ │ READY  │ ───────▶ │RUNNING │ 
   └──────┘          └────────┘          └───┬────┘
                                              │
                          ┌───────────────────┼───────────────────┐
                          ▼                   ▼                   ▼
                     ┌─────────┐         ┌─────────┐         ┌─────────┐
                     │SUCCESS  │         │ FAILED  │         │TIMEOUT  │
                     └─────────┘         └────┬────┘         └────┬────┘
                                              │ retry?           │ retry?
                                              ▼                  ▼
                                          ┌────────┐         ┌────────┐
                                          │ READY  │         │ READY  │
                                          └────────┘         └────────┘
```

**唯一硬约束**：`(task_id, fire_time)` 在 DB 中**唯一**——这是"不重复触发"的最后防线。

### 11.2 幂等三道防线

1. **Etcd 分布式锁**：调度前抢锁，10s TTL
2. **DB 唯一索引**：`UNIQUE(task_id, fire_time)`，触发瞬间插入
3. **业务幂等**：由业务方实现（Execute ID 透传给业务）

### 11.3 分布式事务（Saga）

跨服务任务用 **Saga + 补偿**：
- 正向：T1 → T2 → T3
- 失败：C3 → C2 → C1（反向补偿）
- 超时未补偿：人工介入 + 监控告警

---

## 12. 安全

| 维度 | 措施 |
|------|------|
| 鉴权 | OAuth2 + JWT，密钥轮转（季度） |
| 鉴权降级 | 网关维护白名单（紧急时跳过） |
| 通信加密 | mTLS（内部）+ TLS 1.3（外部） |
| 敏感数据 | DB 字段加密（AES-256），KMS 管理密钥 |
| SQL 注入 | 100% 参数化，禁止字符串拼接 |
| 操作审计 | 所有 CRUD 写审计日志，保留 180 天 |
| 防越权 | RBAC + 资源归属检查（用户只能改自己的任务） |

---

## 13. 容量规划（实战数据）

| 资源 | 单节点规格 | 单节点容量 | 3 副本总容量 |
|------|-----------|------------|--------------|
| Gateway | 4C8G | 20,000 QPS | 60,000 QPS |
| Scheduler (Leader) | 8C16G | 5,000 触发/s + 50,000 查询/s | — |
| Scheduler (Follower) | 4C8G | 30,000 查询/s | 90,000 查询/s |
| Executor | 8C16G | 200 并发任务 | 2,400 并发（10 节点） |
| MySQL 主 | 16C32G + SSD | 20,000 QPS | — |
| Redis | 8C16G | 100,000 QPS | — |
| Etcd | 4C8G × 3 | 10,000 QPS | — |

---

## 14. 面试高频问题清单（自检用）

| # | 问题 | 本文档对应章节 |
|---|------|----------------|
| 1 | 为什么调度和执行分离？ | §2 P1, §4 |
| 2 | 5000 任务/秒怎么来的？ | §5.1 |
| 3 | P99 50ms 怎么保证？ | §5.2 |
| 4 | Leader 挂了怎么办？ | §5.3.1 |
| 5 | 限流熔断降级区别？ | §8.3 |
| 6 | 怎么保证不重复触发？ | §11.2 |
| 7 | 任务执行超时怎么兜底？ | §5.3.1 + DETAIL_DESIGN §超时控制 |
| 8 | Executor 怎么水平扩展？ | §5.1 第三层 |
| 9 | 数据库扛不住怎么办？ | §13 + 分库分表策略 |
| 10 | 多机房怎么部署？ | §9.3 + DEPLOYMENT.md |

---

## 15. 演进路线

| 阶段 | 时间 | 目标 |
|------|------|------|
| v1.0 | 已完成 | 单机房 5000 任务/秒 |
| v1.5 | Q3 | 多租户 + RBAC 完善 |
| v2.0 | Q4 | 多活 + 分库分表 + 10w 任务/秒 |
| v3.0 | 次年 | DAG + Serverless Executor + 全球化 |

---

## 附录：术语表

| 术语 | 解释 |
|------|------|
| Task | 任务定义（静态） |
| TaskInstance | 任务实例（一次触发） |
| Fire Time | 触发时间 |
| Worker | Executor 内的执行线程 |
| Shard | 分片（按 task_id 取模） |
| Slot | 时间轮槽位 |
| Saga | 分布式事务模式 |
| SLI | 服务等级指标 |

---

**维护**：架构变更必须更新本文件 + 同步 ADR 决策记录。