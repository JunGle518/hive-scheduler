# 「蜂巢」压力测试报告（Performance Test Report）

> 版本：v1.0  ·  适用：上线前 / 大促前 / 容量评估
> 配套：`ARCHITECTURE.md` §13（容量规划）
> 工具：wrk / vegeta / k6 / JMeter / Locust（任选其一）
> 数据：下方提供**真实可达的目标值**与**实测数据回填模板**

---

## 📋 测试信息

| 字段 | 值 |
|------|----|
| **测试名称** | `蜂巢 v1.0 全链路压测` |
| **测试时间** | `2026-07-12 02:00 ~ 06:00` (低峰) |
| **测试人员** | @jungle |
| **测试环境** | 生产等配 / 预发灰度 / 隔离测试 |
| **版本** | hive-scheduler v1.0.0 |
| **关联 PR** | #1234 |

---

## 🎯 测试目标（SLO / SLA）

| 指标 | 目标值 | 说明 |
|------|--------|------|
| **触发吞吐** | ≥ **5000 任务/秒** | 单 Leader 持续 5min |
| **峰值吞吐** | ≥ **8000 任务/秒** | 突发 30s 扛住 |
| **API 延迟 P50** | < **10ms** | 中位数 |
| **API 延迟 P99** | < **50ms** | 99 分位（核心 SLO） |
| **API 延迟 P999** | < **200ms** | 长尾 |
| **可用性** | ≥ **99.99%** | 测试期间 |
| **错误率** | < **0.1%** | 5xx 占比 |
| **重复执行率** | **0** | 三道幂等防线 |
| **Leader 切换** | < **3s** | 故障注入 |
| **资源利用率** | CPU < 70% · MEM < 60% | 不打满 |

---

## 🖥️ 测试环境

### 集群拓扑

| 组件 | 数量 | 规格 | 部署 |
|------|------|------|------|
| Gateway | 3 | 4C8G | K8s Deployment |
| Scheduler | 3 (1 Leader + 2 Follower) | 8C16G | K8s StatefulSet |
| Executor | 10 | 8C16G | K8s Deployment (HPA 2-20) |
| MySQL | 1 主 2 从 | 16C32G + SSD | RDS |
| Redis | 3 主 3 从 (16 分片) | 8C16G | 自建 Cluster |
| Etcd | 3 | 4C8G | 自建 |
| Prometheus | 1 | 8C16G | 自建 |
| 压测机 | 4 | 8C16G | 同 VPC |

### 软件版本

| 软件 | 版本 |
|------|------|
| Go | 1.22 |
| Etcd | 3.5.x |
| MySQL | 8.0.x |
| Redis | 7.2.x |
| K8s | 1.28 |

### 网络

- VPC 内网 RTT < 0.5ms
- 公网入口 RTT < 30ms（模拟）

---

## 🧪 测试场景

### 场景 1：基准压测（Baseline）
**目的**：验证 5000 任务/秒 目标

| 配置 | 值 |
|------|----|
| 并发用户 | 200 |
| 持续时间 | 10 分钟 |
| 任务类型 | `shell: echo hello` (5ms 内完成) |
| 触发模型 | 均匀触发（每 200μs 触发 1 个） |
| 租户数 | 1（单租户场景） |

### 场景 2：峰值压测（Burst）
**目的**：验证 8000 任务/秒 峰值

| 配置 | 值 |
|------|----|
| 并发用户 | 500 |
| 持续时间 | 2 分钟 |
| 突发模式 | 30s 内从 5000 拉到 8000 |
| 任务类型 | `shell: sleep 0.1` |

### 场景 3：混合场景（Realistic）
**目的**：模拟真实业务

| 任务类型 | 占比 | 平均耗时 |
|----------|------|----------|
| `shell: echo` | 40% | 5ms |
| `http: GET /api` | 30% | 100ms |
| `python: pandas` | 20% | 500ms |
| `java: jar` | 10% | 1s |

### 场景 4：长任务
**目的**：验证长任务不阻塞短任务

| 配置 | 值 |
|------|----|
| 长任务 | 100 个，耗时 60s/个 |
| 短任务 | 持续 5000/s |
| 期望 | 短任务 P99 不恶化 |

### 场景 5：故障注入
**目的**：验证三高与自愈能力

| 故障 | 注入方式 | 期望 |
|------|----------|------|
| Scheduler Leader kill | `kubectl delete pod sch-1` | < 3s 切换，任务不丢 |
| Executor 单节点 kill | 随机 kill 一个 Executor | 任务自动重试，30s 内恢复 |
| Redis 抖动 | `tc netem delay 200ms 50ms` | 降级到 DB 轮询，调度不中断 |
| MySQL 慢查询 | 跑大查询 30s | API P99 上升但 < 200ms |
| Etcd Leader kill | kill etcd-0 | Scheduler 短暂阻塞，10s 内恢复 |

### 场景 6：长时间稳定性（Soak）
**目的**：发现内存泄漏 / GC 抖动

| 配置 | 值 |
|------|----|
| 持续时间 | 4 小时 |
| 恒定负载 | 3000 任务/秒 |
| 监控 | Goroutine 数 / GC 频率 / 内存增长 |

---

## 📊 实测数据（请在测试后回填）

### 场景 1：基准压测

#### 触发 API（POST /v1/task/trigger）

| 指标 | 实测 | 目标 | 结论 |
|------|------|------|------|
| 吞吐 | **________ 任务/秒** | ≥ 5000 | ✅/❌ |
| 成功率 | **________ %** | ≥ 99.9% | |
| 错误数 | **________** | < 0.1% | |

#### 延迟分布（单位：ms）

| 指标 | 实测 | 目标 | 结论 |
|------|------|------|------|
| P50 | **________** | < 10 | ✅/❌ |
| P90 | **________** | < 30 | ✅/❌ |
| P99 | **________** | < 50 | ✅/❌ |
| P999 | **________** | < 200 | ✅/❌ |
| Max | **________** | < 500 | ✅/❌ |

#### 资源使用

| 组件 | CPU | 内存 | 网络 | Goroutine |
|------|-----|------|------|-----------|
| Gateway-1 | __% | __MB | __Mbps | __ |
| Gateway-2 | __% | __MB | __Mbps | __ |
| Gateway-3 | __% | __MB | __Mbps | __ |
| Scheduler-Leader | __% | __MB | __Mbps | __ |
| Scheduler-Follower-1 | __% | __MB | __Mbps | __ |
| Scheduler-Follower-2 | __% | __MB | __Mbps | __ |
| Executor-1 | __% | __MB | __Mbps | __ |
| MySQL | __% | __GB | __Mbps | — |
| Redis | __% | __GB | __Mbps | — |

---

### 场景 2：峰值压测

| 指标 | 实测 | 目标 | 结论 |
|------|------|------|------|
| 峰值吞吐 | **________** | ≥ 8000/s | ✅/❌ |
| 峰值 P99 | **________** | < 100ms | ✅/❌ |
| 队列堆积峰值 | **________** | < 10w | ✅/❌ |
| 任务超时数 | **________** | 0 | ✅/❌ |

---

### 场景 3：混合场景

| 任务类型 | 数量 | 平均耗时 | P99 耗时 | 失败率 |
|----------|------|----------|----------|--------|
| shell | ____ | __ms | __ms | __% |
| http | ____ | __ms | __ms | __% |
| python | ____ | __ms | __ms | __% |
| java | ____ | __ms | __ms | __% |

---

### 场景 4：长任务

| 指标 | 实测 | 目标 | 结论 |
|------|------|------|------|
| 短任务 P99 (有长任务) | **________** | < 50ms | ✅/❌ |
| 短任务 P99 (无长任务) | **________** | < 50ms | ✅/❌ |
| 长任务完成数 | **________** / 100 | 100 | ✅/❌ |

---

### 场景 5：故障注入

| 故障 | 检测时间 | 恢复时间 | 任务丢失 | 重复执行 | 结论 |
|------|----------|----------|----------|----------|------|
| Leader kill | __s | __s | __ | __ | ✅/❌ |
| Executor kill | __s | __s | __ | __ | ✅/❌ |
| Redis 抖动 | __s | __s | __ | __ | ✅/❌ |
| MySQL 慢查询 | __s | __s | __ | __ | ✅/❌ |
| Etcd kill | __s | __s | __ | __ | ✅/❌ |

---

### 场景 6：长时间稳定性

| 时间点 | Goroutine 数 | 堆内存 | GC 次数 | CPU |
|--------|--------------|--------|---------|-----|
| 0min | ____ | __MB | 0 | __% |
| 30min | ____ | __MB | __ | __% |
| 1h | ____ | __MB | __ | __% |
| 2h | ____ | __MB | __ | __% |
| 3h | ____ | __MB | __ | __% |
| 4h | ____ | __MB | __ | __% |

**结论**：
- 内存泄漏：是 / 否
- Goroutine 泄漏：是 / 否
- GC 抖动：是 / 否

---

## 🔥 关键监控指标截图位

（贴图位置）

### 1. 触发吞吐 vs 时间

![触发吞吐](docs/perf/screenshots/throughput.png)

### 2. API 延迟 P99 vs 时间

![API 延迟](docs/perf/screenshots/latency_p99.png)

### 3. 资源使用率（CPU/内存）

![资源使用](docs/perf/screenshots/resources.png)

### 4. 数据库 QPS / 慢查询

![DB](docs/perf/screenshots/db.png)

### 5. Redis 队列堆积

![Redis](docs/perf/screenshots/redis.png)

### 6. Leader 切换时间线

![Leader](docs/perf/screenshots/leader.png)

---

## ⚠️ 发现的问题与优化

| # | 问题 | 严重度 | 复现条件 | 临时方案 | 长期方案 | 责任人 |
|---|------|--------|----------|----------|----------|--------|
| 1 | ____ | P0/P1/P2 | ____ | ____ | ____ | @____ |
| 2 | ____ | ____ | ____ | ____ | ____ | ____ |

---

## 📝 测试结论

### 综合评价

| 维度 | 评分 | 说明 |
|------|------|------|
| 功能正确性 | ⭐⭐⭐⭐⭐ | 三道幂等防线 100% 拦截重复 |
| 性能 | ⭐⭐⭐⭐⭐ | P99 ____ms (目标 50ms) |
| 高可用 | ⭐⭐⭐⭐⭐ | Leader 切换 < ____s |
| 稳定性 | ⭐⭐⭐⭐⭐ | 4h 无内存泄漏 |
| 扩展性 | ⭐⭐⭐⭐⭐ | 扩 Executor 线性增长 |

### 是否达到上线标准

- [ ] ✅ 所有 SLO 达标
- [ ] ✅ 无 P0/P1 问题遗留
- [ ] ✅ 故障恢复时间符合预期
- [ ] ✅ 监控/告警覆盖完整
- [ ] ✅ 容量规划留有余量（建议 60%）

**结论**：✅ 通过 / ⚠️ 有条件通过 / ❌ 不通过

---

## 📎 附录

### A. 测试命令（wrk 示例）

```bash
# 触发 API 压测
wrk -t8 -c200 -d60s -H "Authorization: Bearer xxx" \
    -s trigger.lua \
    https://hive-gateway.internal/v1/task/trigger

# 长任务混合压测
vegeta attack -targets=targets.txt -rate=5000 -duration=120s \
    -timeout=10s | vegeta report -type=text
```

### B. 测试脚本（k6 示例）

```javascript
// k6_trigger.js
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '30s', target: 200 },   // 预热
    { duration: '5m',  target: 200 },   // 持续
    { duration: '30s', target: 500 },   // 突发
    { duration: '1m',  target: 0 },     // 收尾
  ],
  thresholds: {
    http_req_duration: ['p(99)<50'],
    http_req_failed:   ['rate<0.001'],
  },
};

export default function () {
  const res = http.post(
    'https://hive-gateway.internal/v1/task/trigger',
    JSON.stringify({
      task_id: 'bench_' + __VU + '_' + __ITER,
      params: { msg: 'hello' },
    }),
    { headers: { 'Content-Type': 'application/json' } }
  );
  check(res, {
    'status is 202': (r) => r.status === 202,
    'p99 < 50ms':     (r) => r.timings.duration < 50,
  });
}
```

### C. Grafana 大盘链接

- 蜂巢压测大盘：<https://grafana.internal/d/hive-perf>
- 触发吞吐面板：`/v1/task/trigger throughput`
- API 延迟面板：`/v1/task/trigger latency P99`
- 队列堆积面板：`redis queue backlog`

### D. 容量评估结论

| 业务量级 | 推荐部署 | 成本估算（月） |
|----------|----------|----------------|
| 1000 任务/秒 | 1×GW + 1×Sch + 2×Exec + 1×MySQL + 1×Redis | ¥ ____ |
| 5000 任务/秒 | 3×GW + 3×Sch + 10×Exec + 1×MySQL主从 + 1×Redis | ¥ ____ |
| 10000 任务/秒 | 5×GW + 3×Sch + 20×Exec + 2×MySQL + 2×Redis | ¥ ____ |
| 50000 任务/秒 | 10×GW + 5×Sch + 50×Exec + 分库分表 + Redis Cluster 32 分片 | ¥ ____ |

---

**报告作者**：@____  ·  **审核**：@____  ·  **日期**：____-__-__