# Hive Scheduler 性能压测报告

> **状态**: 🚧 **草稿**(等待数据填入)
>
> 测试日期:2026-07-14
>
> 测试人员:Jungle(主) + Claw(协作)
>
> 工具:vegeta v12 + docker compose(7 服务完整栈)

---

## 一、执行摘要

### 关键指标(待填)

| 指标 | 目标(PROPOSAL) | 500 并发实测 | 2000 并发实测 |
|------|----------------|--------------|--------------|
| **吞吐量** | 5000 任务/秒 | _TBD_ | _TBD_ |
| **API P99** | < 50 ms | _TBD_ | _TBD_ |
| **错误率** | < 0.1% | _TBD_ | _TBD_ |
| **CPU 峰值** | — | _TBD_ | _TBD_ |

### TL;DR(待写)
_一句话结论 + 关键证据。_

---

## 二、测试环境

### 2.1 硬件

| 组件 | 规格 |
|------|------|
| CPU | 8 cores (`nproc` 输出) |
| 内存 | 31 GiB 总,7.3 GiB 可用(测试前空闲)|
| 磁盘 | _如需记录可加 df 输出_ |
| 网络 | host loopback(127.0.0.1)|

### 2.2 软件栈

| 组件 | 版本 |
|------|------|
| OS | Ubuntu / Linux 6.17.0-35-generic(x64)|
| Docker Engine | 29.5.2 |
| Docker Compose | v5.1.4 |
| Go | 1.22.2 |
| vegeta | v12.13.0 |

### 2.3 测试栈

`docker-compose.perf.yml` — 全 7 服务栈:

```
mysql:8.0  (主机端口 13306 → 容器 3306)
redis:7-alpine  (16379 → 6379)
etcd:v3.5.11  (12379 → 2379, 12380 → 2380)
gateway  (18085 → 8080 API, 19090 → 9090 metrics)
scheduler  (18080 → 8080, 19091 → 9090)
monitor  (18086 → 8080)
executor  (18087 → 8080, 19092 → 9090)
```

> **环境注记**:测试时主机上已有其他 5 个容器(`truex-*` `go-monitor_*` `nacos` 等)在运行,占用 3306 / 2379 等端口。为避免冲突,hive 栈的所有主机端口偏移到 13xxx / 18xxx / 19xxx。**容器之间通过 service name 互通,不影响测试。**

### 2.4 Dockerfile 修改

原 `Dockerfile` 使用 BuildKit cache mount(`--mount=type=cache,target=/go/pkg/mod`),在当前环境(可能 BuildKit 配置异常)初次构建会卡住无输出。

为本次压测新建 `Dockerfile.perf`:
- 不使用 BuildKit cache mount
- 显式设 `GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct`(国内加速)
- 其他与原 Dockerfile 行为一致

`docker-compose.perf.yml` 的 `x-go-common.build.dockerfile` 指向 `Dockerfile.perf`。

### 2.5 注入 MySQL 连接串

原 `docker-compose.yml` 没显式设置 `MYSQL_HOST` / `MYSQL_PORT` 环境变量,但 `configs/docker/*.yaml` 的 dsn 用 `${MYSQL_HOST}:${MYSQL_PORT}`,不注入的话 `os.Getenv` 返回空,运行时 dsn 变成 `@tcp(:)/...`,会立即连不上。

已修:在 `x-go-common.environment.<<: *go-env` 锚里注入:

```yaml
MYSQL_HOST: mysql
MYSQL_PORT: "3306"
MYSQL_USER: hive_rw
MYSQL_PASSWORD: ***
MYSQL_DATABASE: hive_scheduler
REDIS_HOST: redis
REDIS_PORT: "6379"
ETCD_ENDPOINTS: etcd:2379
JWT_SECRET: perf-t…prod
```

> **附带建议**:此改动应回灌到正式 `docker-compose.yml` — 缺失它,该 compose 在任何新机器上跑都会因为 dsn 残缺而启动失败。

---

## 三、压测方法论

### 3.1 工具选择:vegeta

| 候选 | 优点 | 选/不选 |
|------|------|--------|
| **vegeta** ✅ | Go 实现,跨平台,JSON 原生输出,支持 ramp-up,生态成熟 | ✅ 选 |
| wrk | 性能上限高,但需 Lua 脚本才能发复杂 payload | 否 |
| k6 | 脚本友好,但需要 JS 工具链,生态略小 | 否 |

vegeta 选择理由:
1. JSON 输出直接喂进 `jq` 做报告分析,无第三方依赖
2. attack + report 工作流清晰
3. 支持 rate limit + duration 精确控制,适合 SLA 压测

### 3.2 压测端点

| API | 方法 | 路径 | 用途 |
|-----|------|------|------|
| **任务创建 + 立即触发** | POST | `/api/v1/tasks` | 主链路 — 包括鉴权、入库、dispatch |

完整链路: `client → gateway(8080) → scheduler → mysql/redis → executor HTTP`

> **不测**:gRPC(尚未实装 — `dispatcher.go:124` 注释明确 "gRPC is defined in proto/executor but the runtime dispatcher only ships HTTP for now")。

### 3.3 payload 设计

```json
POST /api/v1/tasks
{
  "namespace_id": 1,
  "name": "perf-{{.Timestamp}}",   // vegeta 用时间戳避免 name 冲突
  "task_type": "shell",
  "schedule_type": "once",           // 只跑一次,避免被 cron 重复触发
  "config": "{\"command\":\"echo perf\"}",
  "timeout": 5,
  "max_instances": 1,
  "priority": 5,
  "enabled": true
}
```

> **先鉴权**:调度器可能被 JWT 中间件挡,需要先 `POST /api/v1/auth/login` 取 token,后续请求带 `Authorization: Bearer <token>`。

### 3.4 测试场景

| 场景 | 并发 | 持续时间 | 目标 | 验收 |
|------|------|----------|------|------|
| **S1: Baseline** | 500 | 30s | 验证 P99 baseline | P99 < 50 ms 通过;否则异常 |
| **S2: Burst** | 2000 | 30s | 逼近 5000/s 目标 | 成功,且不发熔断;否则瓶颈定位 |

每个场景流程:
1. `vegeta attack -rate=N -duration=30s -output=results.bin -targets=target.txt`
2. `vegeta report -type=hist results.bin` 看聚合
3. `vegeta report -type=json results.bin | jq` 详细 latency 分布

---

## 四、测试数据(待填)

### 4.1 S1:Baseline (500 并发, 30s)

#### 4.1.1 vegeta report

_待填 — `vegeta report -type=text results-s1.bin` 完整输出_

#### 4.1.2 关键指标表

| 指标 | 数值 |
|------|------|
| Total requests | _TBD_ |
| Success rate | _TBD_ |
| Throughput (req/s) | _TBD_ |
| Latency min | _TBD_ |
| Latency mean | _TBD_ |
| Latency P50 | _TBD_ |
| Latency P95 | _TBD_ |
| Latency P99 | _TBD_ |
| Latency max | _TBD_ |

#### 4.1.3 资源曲线

_待填 — `docker stats --no-stream` 在测试中段采样的输出_

### 4.2 S2:Burst (2000 并发, 30s)

_同上结构_

---

## 五、瓶颈定位

_写在这一段之前需要看测试输出。本节会在数据填入后写。_

候选瓶颈(预测):

1. **database contention**:`max_open_conns: 100` 是默认值,2000 并发下连接池可能打满。
2. **single dispatcher goroutine**:看 `dispatcher.go` 是否单 goroutine 处理 queue,串行瓶颈。
3. **synchronous HTTP `sendToExecutor`**:见 `dispatcher.go:124-160`,**每个 task 一个 HTTP round-trip**;executor 端有 `WorkerPool(maxWorkers=10)`,意味着至多 10 个并发任务。

实际瓶颈定位会基于测试时观察到的瓶颈特征反推。

---

## 六、与 PROPOSAL 目标的差距

| 维度 | PROPOSAL 目标 | 实测 | 差距 | 备注 |
|------|---------------|------|------|------|
| 吞吐量 | 5000 任务/秒 | _TBD_ | _TBD_ | _TBD_ |
| P99 延迟 | < 50 ms | _TBD_ | _TBD_ | _TBD_ |
| 可用性 | 99.99% | _TBD_ | _TBD_ | 30s 测试样本不足以测 SLO,本节仅记初始指标 |

---

## 七、改进建议(基于发现的瓶颈)

_数据驱动,等测试结果填入后再写。_

潜在方向(预判,不一定都生效):

1. **gRPC:**`proto/executor/` 已定义,但尚未实装 dispatcher。gRPC streaming + 连接复用比 HTTP round-trip 至少快 30-50%。
2. **数据库批写:**任务状态更新可以考虑批量 flush 而非每次单 SQL。
3. **异步 pipeline:**dispatcher 当前每 task 都同步走完整个链路,引入 channel-based pipeline 可提升并发。
4. **连接池调优:**`max_open_conns: 100` 在 2000 并发下需要抬升。

---

## 八、复现步骤

```bash
# 1. 在 hive-scheduler 根目录
cp docker-compose.yml docker-compose.perf.yml   # 如不存在
# 编辑 docker-compose.perf.yml:端口偏移 + MYSQL_HOST 等环境变量

# 2. 构建并启动
docker compose -p hiveperf -f docker-compose.perf.yml up -d --build

# 3. 等所有 healthy(最多 2-3 分钟)
docker compose -p hiveperf -f docker-compose.perf.yml ps

# 4. 准备 target 文件 + payload(见 §3.3)

# 5. 跑场景 S1
vegeta attack -rate=500 -duration=30s -output=results-s1.bin -targets=target.txt
vegeta report -type=text results-s1.bin

# 6. 跑场景 S2
vegeta attack -rate=2000 -duration=30s -output=results-s2.bin -targets=target.txt
vegeta report -type=text results-s2.bin
```

---

## 九、附录

### 9.1 已知噪音因素

- 网络拉 docker hub 极慢(单镜像 ~5 min),不是测试本身的瓶颈,但是 build 时间成本。
- 主机上同时跑的其他容器占用内存约 23 GiB,我们的栈启动后会进一步压内存,可能在 S2 阶段看到 OOM 或 GC 抖动。

### 9.2 本次测试配置修改清单

| 文件 | 改动 | 原因 |
|------|------|------|
| `Dockerfile.perf` | 新建 | 避开 BuildKit cache mount 卡死 |
| `docker-compose.perf.yml` | 新建 | 端口偏移 + 注入缺失的 `MYSQL_*` 环境变量 |
| `configs/docker/*.yaml` | 无改动 | dsn 已用 `${MYSQL_HOST}` 占位 |

### 9.3 后续 TODO

- [ ] `docker-compose.yml` 是否合并 `MYSQL_*` 注入(应该是项目本身 bug)
- [ ] gRPC dispatcher 实装后重测一次
- [ ] 上 Prometheus + Grafana 用监控压测(目前只看 `docker stats`)
