# 「蜂巢」演进路线详解（v1.0 → v3.0）

> 版本：v1.0  ·  配套：`ARCHITECTURE.md` §15
> 时间跨度：2026 Q3 ~ 2027 Q4
> 评审：每月一次架构评审会跟踪进度

---

## 🎯 总览

| 版本 | 时间 | 核心目标 | 关键指标 |
|------|------|----------|----------|
| **v1.0** | 已发布 ✅ | 单机房基础调度 | 5000/s · P99 50ms · 99.99% |
| **v1.5** | 2026 Q3 | 多租户 + RBAC 完善 | 100 租户 · 10w 任务/天 |
| **v2.0** | 2026 Q4 | 多活 + 分库分表 | 10w 任务/秒 · 99.999% |
| **v2.5** | 2027 Q1 | DAG + 工作流 | 1000 DAG 实例 |
| **v3.0** | 2027 Q2-Q4 | Serverless + AI 调度 + 全球化 | 100w 任务/秒 |

---

## v1.5 — 多租户 + 权限完善（2026 Q3）

### 业务驱动

- 公司多个业务线接入蜂巢（电商、数据、广告、运营）
- 当前缺乏租户隔离 → 互相影响风险
- 审计合规要求 → 需要 RBAC

### 关键设计

#### 1. 多租户数据隔离（共享 DB + tenant_id 列）

```
┌──────────────────────────────────────────────┐
│                  MySQL                        │
│  ┌────────────────────────────────────────┐  │
│  │ task_instance                          │  │
│  │  id, tenant_id, task_id, status, ...  │  │
│  └────────────────────────────────────────┘  │
│  ┌────────────────────────────────────────┐  │
│  │ Index: (tenant_id, task_id)            │  │
│  │ Index: (tenant_id, fire_time)          │  │
│  └────────────────────────────────────────┘  │
└──────────────────────────────────────────────┘
```

**为什么不用独立 DB？**
- 100 租户 → 100 个 DB，运维噩梦
- 共享 DB + tenant_id 列足够，必要时再切分

#### 2. RBAC 模型

```yaml
# 角色定义
roles:
  - name: tenant_admin
    permissions: ["*"]  # 租户内全权
  - name: developer
    permissions: ["task:read", "task:write", "task:trigger"]
  - name: viewer
    permissions: ["task:read", "task:list"]
  - name: operator
    permissions: ["task:read", "task:rerun", "task:kill"]

# 资源归属
ownership:
  task: created_by
  instance: created_by
```

#### 3. 租户级限流

```go
// pkg/ratelimit/tenant.go
type TenantLimiter struct {
    tenantID string
    qps      int  // 配置: 1000/s
    concurrent int // 配置: 200
    bucket   *TokenBucket
}
```

#### 4. 资源配额

| 维度 | 配额 |
|------|------|
| 任务数 / 租户 | 10,000 |
| 实例数 / 租户 | 100,000/月 |
| 并发执行数 / 租户 | 500 |
| API QPS / 租户 | 1,000 |
| 执行超时 / 租户 | 300s |

### 验收标准

- [ ] 100 租户隔离压测通过
- [ ] RBAC 权限校验 100% 覆盖
- [ ] 租户级监控大盘上线
- [ ] 审计日志保留 180 天

---

## v2.0 — 多活 + 分库分表（2026 Q4）

### 业务驱动

- 单机房容量上限：5000/s，达到天花板
- 高可用要求提升到 99.999%（年停机 ≤ 5min）
- 数据量超 1 亿条 → 单库性能下降

### 关键设计

#### 1. 分库分表策略

```
库分片（按 tenant_id hash）：
  DB-0: hash(tenant_id) % 4 == 0
  DB-1: hash(tenant_id) % 4 == 1
  DB-2: hash(tenant_id) % 4 == 2
  DB-3: hash(tenant_id) % 4 == 3

表分片（按 fire_time 月份）：
  task_instance_202607
  task_instance_202608
  task_instance_202609
  ...

冷热分离：
  热数据（3 个月内）：MySQL
  冷数据（3 个月+）：OSS / ClickHouse
```

#### 2. 多活架构

```
                    ┌─────────────────┐
                    │   Global DNS    │
                    │   GeoDNS        │
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              ▼              ▼              ▼
       ┌────────────┐  ┌────────────┐  ┌────────────┐
       │ 华东 (主)   │  │ 华南 (备)   │  │ 华北 (备)   │
       │            │  │            │  │            │
       │  Leader 跑 │  │  Follower  │  │  Follower  │
       │  全量 Executor│ │ 备份 Exec │  │ 备份 Exec  │
       └────────────┘  └────────────┘  └────────────┘
              │                │                │
              └────────────────┼────────────────┘
                               │
                    MySQL Binlog 双向同步
                    (DTS / 自研 cannel)
```

**关键设计决策**：
- ❌ **不**用双活（双 Leader 会重复触发任务）
- ✅ 用主备 + 一致性协议保证调度唯一性
- ✅ 备机房承担查询流量（资源利用率 60%+）

#### 3. Scheduler 集群分片

```
当前: 1 个 Leader 处理所有调度
演进: 按 tenant_id hash 分片到 N 个 Leader

  Tenant A,B,C → Leader-1
  Tenant D,E,F → Leader-2
  Tenant G,H,I → Leader-3
  ...

每个 Leader 独立选举、独立处理
整体调度能力 = N × 5000/s
```

**挑战**：DAG 跨租户时如何调度？
- 方案 A：DAG 必须在同租户（同 Leader）
- 方案 B：跨租户 DAG 用全局协调器（牺牲一点性能换灵活性）

### 验收标准

- [ ] 10w 任务/秒（4 Leader × 2.5w/s）
- [ ] RTO < 30s（机房故障切换）
- [ ] RPO < 1s（数据同步延迟）
- [ ] 99.999% 可用性

---

## v2.5 — DAG + 工作流（2027 Q1）

### 业务驱动

- 业务方反馈：任务依赖用代码硬编码，不直观
- 复杂数据处理流程（ETL）需要可视化编排
- 失败重试粒度太粗（整个任务 vs 单个节点）

### 关键设计

#### 1. DAG 模型

```yaml
# dag_demo.yaml
name: etl_user_order
nodes:
  - id: extract_order
    task_type: sql
    config: SELECT * FROM order WHERE dt='${fire_date}'
    retry: 3
    timeout: 60s

  - id: extract_user
    task_type: sql
    config: SELECT * FROM user WHERE dt='${fire_date}'
    retry: 3
    timeout: 60s

  - id: join
    task_type: spark
    depends_on: [extract_order, extract_user]
    config: orders.join(users, "uid")
    retry: 2

  - id: load_warehouse
    task_type: sql
    depends_on: [join]
    config: INSERT INTO dws.user_order SELECT * FROM tmp.join_result
```

#### 2. DAG 调度器

```
┌─────────────────────────────────────┐
│          DAG 调度器                  │
│  ┌──────────────────────────────┐  │
│  │  解析 DAG → 拓扑排序         │  │
│  │  识别并行节点                 │  │
│  └──────────────────────────────┘  │
│               │                     │
│               ▼                     │
│  ┌──────────────────────────────┐  │
│  │  状态机:                     │  │
│  │  PENDING → RUNNING →         │  │
│  │    ├─ SUCCESS → next node   │  │
│  │    ├─ FAILED → 重试 / 失败   │  │
│  │    └─ SKIPPED (条件分支)     │  │
│  └──────────────────────────────┘  │
└─────────────────────────────────────┘
```

#### 3. DAG 状态持久化

```sql
CREATE TABLE dag_instance (
  id BIGINT PRIMARY KEY,
  dag_id VARCHAR(64),
  fire_time DATETIME,
  status ENUM('PENDING','RUNNING','SUCCESS','FAILED','PARTIAL'),
  node_states JSON,  -- 每个节点的状态
  started_at DATETIME,
  finished_at DATETIME,
  INDEX idx_dag_fire (dag_id, fire_time)
);
```

### 验收标准

- [ ] DAG 解析 < 100ms（100 节点）
- [ ] 1000 DAG 并发实例
- [ ] 节点级重试 / 跳过
- [ ] DAG 可视化编辑器（Web）

---

## v3.0 — Serverless + AI 调度 + 全球化（2027 Q2-Q4）

### 业务驱动

- 用户反馈：执行环境配置复杂，希望"开箱即用"
- 任务模式差异化大（短任务 vs 大数据任务），资源浪费
- AI 调度：自动预测负载、自动调整调度参数

### 关键设计

#### 1. Serverless Executor

```
传统 Executor：固定规格 (8C16G) × N 个节点
Serverless Executor：按需启动 Pod，毫秒级伸缩

┌─────────────────────────────────────────┐
│  Kubernetes (Knative / KEDA)            │
│                                         │
│  ┌─────────┐  ┌─────────┐  ┌────────┐ │
│  │ Pod 短任务│  │ Pod 中任务│  │Pod长任务│ │
│  │ 0.1C0.2G│  │ 1C2G    │  │ 4C8G   │ │
│  │ < 5s    │  │ < 5min  │  │ > 5min │ │
│  └─────────┘  └─────────┘  └────────┘ │
│                                         │
│  Knative 提供：                         │
│  * 缩容到 0 (空闲不收费)                │
│  * 请求驱动 (突发秒级拉起)              │
│  * 自动终止 (空闲后清理)                │
└─────────────────────────────────────────┘
```

#### 2. 资源弹性矩阵

| 任务特征 | 推荐资源 | 启动时间 | 单价 (元/小时) |
|----------|----------|----------|----------------|
| 极短任务 < 1s | 0.1C 0.2G | 200ms | 0.005 |
| 短任务 1-30s | 0.5C 1G | 300ms | 0.03 |
| 中任务 30s-5min | 1C 2G | 500ms | 0.12 |
| 长任务 5min-1h | 4C 8G | 1s | 0.80 |
| 超长任务 > 1h | 8C 16G | 2s | 1.60 |
| 大数据任务 | 16C 32G + GPU | 10s | 12.00 |

#### 3. AI 智能调度

```python
# 调度预测模型 (示意)
class SchedulingPredictor:
    """基于历史数据预测任务负载"""

    def predict_next_hour_load(self, tenant_id):
        features = self._extract_features(tenant_id)
        # features: 时间段、星期、历史任务数、租户行业等
        predicted_qps = self.model.predict(features)
        return predicted_qps

    def recommend_schedule(self, task):
        """智能推荐最佳调度策略"""
        candidates = [
            ScheduleOption(start_time=t, resources=r)
            for t in self._candidate_times(task)
            for r in self._candidate_resources(task)
        ]
        return min(candidates,
                   key=lambda c: self._cost_function(c, task))
```

**AI 能力清单**：
- 🔮 **负载预测**：预测下 1h/24h/7d 的任务量，提前扩容
- 🎯 **错峰调度**：把非紧急任务调度到低峰时段（成本 ↓ 30%）
- 💰 **成本优化**：推荐最低成本资源组合
- 🚨 **异常检测**：自动识别异常任务模式（如某租户任务突然暴增）
- 🔧 **参数调优**：自动调整超时、重试、并发等参数

#### 4. 全球化部署

```
                ┌─────────────────┐
                │   Global LB     │
                │   (Anycast IP)  │
                └────────┬────────┘
                         │
        ┌────────────────┼────────────────┐
        ▼                ▼                ▼
   ┌─────────┐      ┌─────────┐      ┌─────────┐
   │ 亚太区   │      │ 欧洲区   │      │ 美洲区   │
   │ (主)    │      │ (备)    │      │ (备)    │
   └─────────┘      └─────────┘      └─────────┘
        │
        ▼
   ┌─────────────────────────────────────┐
   │         跨区数据层                   │
   │  * 多主写入 (CRDT)                  │
   │  * 冲突解决 (LWW + Vector Clock)    │
   │  * GDPR 合规 (欧区数据不出欧)        │
   └─────────────────────────────────────┘
```

**全球化挑战**：
- 数据主权（GDPR / 中国数据出境）
- 跨区延迟（中美 200ms+）
- 时区差异（任务定时调度要适配本地时区）
- 多语言（控制台 i18n）

### 验收标准

- [ ] 100w 任务/秒（Serverless 弹性）
- [ ] 资源利用率 > 70%（vs 当前 40%）
- [ ] 成本下降 30%（智能调度）
- [ ] 3 大洲部署
- [ ] 99.9999% 可用性

---

## 📅 里程碑甘特图

```
季度    Q3-2026  Q4-2026  Q1-2027  Q2-2027  Q3-2027  Q4-2027
        ───────  ───────  ───────  ───────  ───────  ───────
v1.5    ████████
        多租户+RBAC

v2.0            ████████
                多活+分库分表

v2.5                      ████████
                          DAG

v3.0                                  ████████████████████████
                                      Serverless+AI+全球化

里程碑  M1:v1.5    M2:v2.0   M3:v2.5   M4:Serverless  M5:全球化
       上线       上线      上线      GA             GA
```

---

## ⚠️ 风险与应对

| 版本 | 风险 | 影响 | 应对 |
|------|------|------|------|
| v1.5 | 租户数据隔离不彻底 | 严重 | 强制 tenant_id 必传 + 数据库中间件校验 |
| v2.0 | 分库分表后跨库查询难 | 中 | ES 兜底做宽表查询 |
| v2.0 | 多活数据冲突 | 严重 | 严格主备 + 业务幂等 |
| v2.5 | DAG 死循环 | 中 | 超时控制 + 静态检测 |
| v3.0 | Serverless 冷启动 | 中 | 预热池 + Knative minScale |
| v3.0 | AI 模型效果差 | 低 | A/B 测试 + 人工兜底 |
| v3.0 | 跨区数据合规 | 严重 | 数据本地化 + 合规审计 |

---

## 🎯 投入产出分析

| 版本 | 投入 (人月) | 收益 | ROI |
|------|-------------|------|-----|
| v1.5 | 4 | 100+ 租户复用一套平台 | ⭐⭐⭐⭐⭐ |
| v2.0 | 8 | 容量 × 10，可用性 ↑ | ⭐⭐⭐⭐⭐ |
| v2.5 | 6 | 业务接入效率 × 3 | ⭐⭐⭐⭐ |
| v3.0 | 18 | 成本 ↓ 30%，能力领先 | ⭐⭐⭐ |

---

## 📝 评审机制

| 阶段 | 频率 | 参与者 | 决策 |
|------|------|--------|------|
| 架构评审 | 月度 | 架构组 + 业务方代表 | 路线调整 |
| RFC 评审 | 双周 | 架构组 | 新功能/技术选型 |
| 里程碑评审 | 版本发布前 | 全员 | Go / No Go |

**RFC 模板**：`docs/rfcs/RFC-XXX-name.md`

---

## 🔗 相关文档

- [ARCHITECTURE.md](../ARCHITECTURE.md) §15 演进路线概览
- [ADR-001-leader-election.md](../ADR-001-leader-election.md) 已有决策记录
- [DETAIL_DESIGN.md](../DETAIL_DESIGN.md) 当前实现细节
- [PROPOSAL.md](../PROPOSAL.md) 产品愿景

---

**维护人**：架构组  ·  **下次评审**：2026-08-12  ·  **版本**：v1.0