# Hive Scheduler 生产部署指南

## 1. 快速验证（开发/测试）

```bash
# 一键启动全栈
docker compose up -d

# 等待 30s 让 MySQL 初始化
docker compose ps  # 应该全部 healthy
```

访问入口：
- API: http://localhost:8085
- Web UI: http://localhost:8085 (由 web/dist 服务)
- Prometheus: http://localhost:9093（需 `--profile monitoring`）

## 2. 生产部署（K8s）

### 2.1 镜像准备

```bash
# 从 GHCR 拉取（已自动构建）
docker pull ghcr.io/hive-scheduler/gateway:v1.0.0
docker pull ghcr.io/hive-scheduler/scheduler:v1.0.0
docker pull ghcr.io/hive-scheduler/monitor:v1.0.0
docker pull ghcr.io/hive-scheduler/executor:v1.0.0

# 或本地构建
docker build --build-arg SERVICE=gateway -t hive-gateway:v1.0.0 .
# ... (4 次)
```

### 2.2 部署中间件

建议生产用托管服务：
- **MySQL**: AWS RDS / 阿里云 RDS（启用 binlog + 慢查询日志）
- **Redis**: AWS ElastiCache / 阿里云 Redis（启用持久化）
- **Etcd**: 3 节点集群（高可用）

### 2.3 应用部署（示例）

```yaml
# gateway-deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: hive-gateway
spec:
  replicas: 3
  selector:
    matchLabels:
      app: hive-gateway
  template:
    metadata:
      labels:
        app: hive-gateway
    spec:
      containers:
      - name: gateway
        image: ghcr.io/hive-scheduler/gateway:v1.0.0
        ports:
        - containerPort: 8080
        - containerPort: 9090
        env:
        - name: TZ
          value: Asia/Shanghai
        - name: GIN_MODE
          value: release
        resources:
          requests:
            cpu: 200m
            memory: 256Mi
          limits:
            cpu: 1000m
            memory: 1Gi
        livenessProbe:
          httpGet:
            path: /healthz
            port: 8080
          initialDelaySeconds: 30
          periodSeconds: 10
        readinessProbe:
          httpGet:
            path: /healthz
            port: 8080
          initialDelaySeconds: 10
          periodSeconds: 5
---
apiVersion: v1
kind: Service
metadata:
  name: hive-gateway
spec:
  selector:
    app: hive-gateway
  ports:
  - name: api
    port: 8080
  - name: metrics
    port: 9090
  type: ClusterIP
```

类似的 manifest 适用于 scheduler / monitor / executor。

### 2.4 HPA（弹性伸缩）

```yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: hive-scheduler-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: hive-scheduler
  minReplicas: 2
  maxReplicas: 10
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70
```

## 3. 配置管理

### 3.1 环境变量覆盖

```bash
docker run -e DATABASE_DSN="user:pass@tcp(host:3306)/db" hive-gateway
```

### 3.2 ConfigMap 挂载（K8s）

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: hive-scheduler-config
data:
  scheduler.yaml: |
    app:
      name: scheduler
      port: 8080
    etcd:
      endpoints:
        - etcd-1:2379
        - etcd-2:2379
        - etcd-3:2379
---
# 挂载到 Pod
volumeMounts:
- name: config
  mountPath: /app/configs
volumes:
- name: config
  configMap:
    name: hive-scheduler-config
```

### 3.3 Secrets（K8s）

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: hive-db-secret
type: Opaque
stringData:
  dsn: "hive_rw:CHANGE_ME@tcp(mysql:3306)/hive_scheduler"
---
env:
- name: DATABASE_DSN
  valueFrom:
    secretKeyRef:
      name: hive-db-secret
      key: dsn
```

## 4. 监控告警

### 4.1 关键指标

| 指标 | 告警阈值 |
|------|----------|
| `hive_tasks_failed_total` 增长率 | > 10/min |
| `hive_dispatch_delay_seconds` P99 | > 5s |
| `hive_executor_load` | > 80% |
| `hive_scheduler_is_leader` | = 0（所有实例都不是 leader） |
| 容器重启次数 | > 3 次/小时 |

### 4.2 Grafana Dashboard

启动 `docker compose --profile monitoring up -d`，访问 http://localhost:3000。
导入 dashboard JSON（待补充）。

## 5. 备份与恢复

### 5.1 数据库备份

```bash
# 全量备份
docker exec hive-mysql mysqldump -uroot -p hive_scheduler > backup.sql

# 每日定时备份（cron）
0 2 * * * /usr/local/bin/backup-hive.sh
```

### 5.2 Etcd 备份

```bash
docker exec hive-etcd etcdctl snapshot save /tmp/snapshot.db
docker cp hive-etcd:/tmp/snapshot.db ./etcd-$(date +%Y%m%d).db
```

## 6. 故障排查

### 6.1 Scheduler 不是 Leader

```bash
# 查看 lease
docker exec hive-etcd etcdctl get /hive-scheduler/leader --prefix

# 查看 scheduler 日志
docker compose logs scheduler | grep -i "leader"
```

### 6.2 任务积压

```bash
# 查看队列长度
curl http://localhost:8085/api/v1/queue/stats

# 查看 executor 负载
curl http://localhost:8087/api/v1/executor/status
```

### 6.3 MySQL 连接耗尽

```bash
docker exec hive-mysql mysql -uroot -p -e "SHOW PROCESSLIST"
docker exec hive-mysql mysql -uroot -p -e "SHOW STATUS LIKE 'Threads_connected'"
```

## 7. 升级流程

```bash
# 1. 备份
docker exec hive-mysql mysqldump > pre-upgrade-backup.sql

# 2. 拉取新镜像
docker pull ghcr.io/hive-scheduler/scheduler:v1.1.0

# 3. 滚动升级（K8s）
kubectl set image deployment/hive-scheduler scheduler=ghcr.io/hive-scheduler/scheduler:v1.1.0

# 4. 验证
kubectl rollout status deployment/hive-scheduler
docker compose logs scheduler | tail -50
```

## 8. 安全清单

- [ ] JWT secret 改为强随机（生产）
- [ ] 启用 HTTPS（前置 Nginx / ALB）
- [ ] 数据库使用专用账号，限制权限
- [ ] Etcd 启用 TLS
- [ ] Redis 启用密码
- [ ] 网络隔离（K8s NetworkPolicy）
- [ ] 镜像签名验证（cosign）
- [ ] 定期漏洞扫描（Trivy）
EOF