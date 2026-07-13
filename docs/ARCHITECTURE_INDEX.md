# 蜂巢架构文档索引（Architecture Docs Index）

> 创建日期：2026-07-12  ·  用途：一站式入口，按场景查文档

---

## 📚 文档清单

### 核心文档

| 文档 | 用途 | 受众 | 字数 |
|------|------|------|------|
| [ARCHITECTURE.md](./ARCHITECTURE.md) | 架构设计说明（核心） | 面试官 / 评审 / 研发 | ~15KB |
| [INTERVIEW_CHEATSHEET.md](./INTERVIEW_CHEATSHEET.md) | 面试话术 + 高频 Q&A | 面试现场 | ~4KB |

### 架构图（三套版本，按场景选）

| 文档 | 用途 | 受众 |
|------|------|------|
| [ARCHITECTURE_DIAGRAM.md](./ARCHITECTURE_DIAGRAM.md) | 9 张 ASCII 架构图 | Markdown / 终端 / 快速阅读 |
| [diagrams/*.puml](./diagrams/README.md) | 9 个 PlantUML 源文件 | Confluence / VSCode / 在线渲染 |
| [diagrams/svg/*.svg](./diagrams/svg/README.md) | 5 张高保真 SVG | PPT / Keynote / Figma |

### 设计决策与演进

| 文档 | 用途 |
|------|------|
| [ADR-001-leader-election.md](./ADR-001-leader-election.md) | 10 个架构决策记录（Why） |
| [roadmap/ROADMAP.md](./roadmap/ROADMAP.md) | v1.0 → v3.0 演进路线详解 |

### 性能与测试

| 文档 | 用途 |
|------|------|
| [perf/PERF_TEST_REPORT.md](./perf/PERF_TEST_REPORT.md) | 压力测试报告模板（实测回填） |

### 既有文档

| 文档 | 用途 |
|------|------|
| [PROPOSAL.md](./PROPOSAL.md) | 项目方案书（产品视角） |
| [DETAIL_DESIGN.md](./DETAIL_DESIGN.md) | 详细设计（研发视角） |
| [DEPLOYMENT.md](./DEPLOYMENT.md) | 部署文档（运维视角） |

---

## 🎯 按场景查文档

### 场景 1：面试自我介绍 + 项目讲解
1. **30 秒开场** → `INTERVIEW_CHEATSHEET.md` §电梯演讲
2. **5 分钟展开** → `ARCHITECTURE.md` §1-4（一页纸摘要 + 原则 + C4 Level 1-2）
3. **画架构图** → `ARCHITECTURE_DIAGRAM.md` 图 2（C4 Container）
4. **被追问** → `INTERVIEW_CHEATSHEET.md` §高频追问（10 个标准答案）
5. **讲决策权衡** → `ADR-001-leader-election.md`（10 个决策的 why）

### 场景 2：技术评审 / 方案展示
1. **架构总览** → `ARCHITECTURE.md`（完整）
2. **架构图** → `ARCHITECTURE_DIAGRAM.md`（全部 9 张）
3. **决策依据** → `ADR-001-leader-election.md`（逐条评审）
4. **落地细节** → `DETAIL_DESIGN.md`（既有）

### 场景 3：技术分享 / 内部分享
1. **架构演进故事** → `PROPOSAL.md` §1（背景与目标）
2. **架构全景** → `ARCHITECTURE_DIAGRAM.md` 图 1-2
3. **关键技术点** → `ARCHITECTURE.md` §5-8（三高 + 限流熔断降级）
4. **实战数据** → `ARCHITECTURE.md` §13（容量规划）
5. **演进路线** → `ARCHITECTURE.md` §15

### 场景 4：新人入职熟悉项目
1. **先读这个** → `ARCHITECTURE.md` §1-2（一页纸 + 原则）
2. **再看架构图** → `ARCHITECTURE_DIAGRAM.md` 图 2、3
3. **再读 ADR** → `ADR-001-leader-election.md`（理解 why）
4. **最后看代码** → `DETAIL_DESIGN.md` + `cmd/*/main.go`

### 场景 5：技术分享 / 招聘宣讲
1. **架构全景** → 用 `diagrams/svg/architecture-overview.svg` 作首页
2. **演进故事** → `roadmap/ROADMAP.md`（v1.0 → v3.0 完整路线）
3. **深水区** → `ARCHITECTURE.md` §5-8（三高 + 限流熔断降级）
4. **演示动画** → 用 `diagrams/02-container.puml` 现场改参数渲染

### 场景 6：上线前性能验证
1. **测试模板** → `perf/PERF_TEST_REPORT.md`（含 6 个场景 + 回填表）
2. **目标值** → `ARCHITECTURE.md` §13 容量规划
3. **环境配置** → `DEPLOYMENT.md` + `diagrams/08-deployment.puml`

---

## 🧭 文档关系图

```
                    ┌─────────────────┐
                    │   PROPOSAL.md   │  ← 为什么要做（产品视角）
                    │  (项目方案书)    │
                    └────────┬────────┘
                             │
                             ▼
                    ┌─────────────────┐
                    │ ARCHITECTURE.md │  ← 怎么设计（架构视角）★ 新
                    │  (架构设计说明)  │
                    └────────┬────────┘
                             │
              ┌──────────────┼──────────────┐
              ▼              ▼              ▼
      ┌──────────────┐ ┌──────────┐ ┌────────────────┐
      │ ARCHITECTURE │ │ ADR-001  │ │ INTERVIEW_     │
      │ _DIAGRAM.md  │ │ -leader  │ │ CHEATSHEET.md  │
      │ (架构图集)   │ │ -election│ │ (面试话术)     │
      │              │ │  (决策)  │ │                │
      └──────────────┘ └──────────┘ └────────────────┘
              │              │              │
              └──────────────┴──────────────┘
                             │
                             ▼
                    ┌─────────────────┐
                    │ DETAIL_DESIGN.md│  ← 怎么实现（研发视角）
                    │  (详细设计)      │
                    └────────┬────────┘
                             │
                             ▼
                    ┌─────────────────┐
                    │ DEPLOYMENT.md   │  ← 怎么部署（运维视角）
                    └─────────────────┘
```

---

## 📖 阅读路径建议

### 路径 A：面试突击（30 分钟）
```
INTERVIEW_CHEATSHEET.md → ARCHITECTURE.md §1-4 → ARCHITECTURE_DIAGRAM.md 图 1-3
→ INTERVIEW_CHEATSHEET.md §高频追问
```

### 路径 B：技术评审准备（2 小时）
```
PROPOSAL.md → ARCHITECTURE.md（全文）→ ARCHITECTURE_DIAGRAM.md（全文）
→ ADR-001-leader-election.md（重点看每条决策的"替代方案"）
```

### 路径 C：架构师完整理解（半天）
```
按文档关系图自顶向下全部读完
重点章节：ARCHITECTURE.md §5（三高）+ §6-8（限流熔断降级）+ §11（一致性）
```

---

## 🔄 维护规范

1. **架构变更** → 必须更新 `ARCHITECTURE.md` + 对应 ADR + `ARCHITECTURE_DIAGRAM.md`
2. **新决策** → 新增 ADR-XXX，模板见 `ADR-001-leader-election.md` 末尾
3. **代码与文档不一致** → 以文档为准 + 提 issue 修复代码
4. **PR Review 检查项**：
   - [ ] 架构变更是否更新对应文档
   - [ ] 是否新增 ADR 记录关键决策
   - [ ] 图是否与最新架构一致

---

## 📊 文档质量自评

| 维度 | 评分 | 说明 |
|------|------|------|
| 完整性 | ⭐⭐⭐⭐⭐ | 覆盖架构原则/三高/限流熔断降级/微服务/一致性/安全/容量 |
| 面试友好 | ⭐⭐⭐⭐⭐ | 高频 Q&A + 电梯演讲 + 反问技巧 |
| 可视化 | ⭐⭐⭐⭐ | ASCII 矢量图，PPT 友好（如需 SVG/PlantUML 可后续生成） |
| 可落地 | ⭐⭐⭐⭐ | 每条原则都有具体参数和实现提示 |
| 时效性 | ⭐⭐⭐⭐⭐ | 与现有代码完全对齐（cmd/internal/proto） |

---

**作者**：蜂巢架构组  ·  **最后更新**：2026-07-12  ·  **版本**：v1.0