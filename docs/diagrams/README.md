# 「蜂巢」架构图集（PlantUML 版）

> 配套：`ARCHITECTURE.md` · `ARCHITECTURE_DIAGRAM.md`
> 工具：PlantUML（VSCode 插件 / IntelliJ / [plantuml.com](https://www.plantuml.com/plantuml/uml) / Confluence PlantUML 宏）
> 渲染：所有图均可输出 PNG / SVG / PDF，**直接粘贴到 Confluence 即用**

---

## 文件清单

| 文件 | 对应原图 | 渲染命令 |
|------|----------|----------|
| `01-system-context.puml` | 图 1 — C4 Level 1 系统全景 | `plantuml 01-system-context.puml` |
| `02-container.puml` | 图 2 — C4 Level 2 容器视图 | 同上 |
| `03-sequence-trigger.puml` | 图 3 — 任务触发时序 | 同上 |
| `04-protection-chain.puml` | 图 4 — 限流/熔断/降级防护链 | 同上 |
| `05-sharded-wheel.puml` | 图 5 — 分片时间轮 | 同上 |
| `06-failover.puml` | 图 6 — Leader 故障切换 | 同上 |
| `07-multi-region.puml` | 图 7 — 多活部署拓扑 | 同上 |
| `08-deployment.puml` | 图 8 — K8s 部署架构 | 同上 |
| `09-observability.puml` | 图 9 — 可观测性架构 | 同上 |

---

## 快速渲染

### 本地（需要 plantuml + java）

```bash
# 安装（macOS）
brew install plantuml

# 安装（Ubuntu）
sudo apt install plantuml

# 批量渲染
cd docs/diagrams
for f in *.puml; do plantuml -tsvg "$f"; done
# 输出 SVG 到 svg/ 目录
```

### VSCode

1. 安装插件 `PlantUML` by jebbs
2. 打开 .puml 文件 → `Alt+D` 预览
3. `Ctrl+Shift+P` → `PlantUML: Export Current Diagram`

### 在线

- 官方渲染：<https://www.plantuml.com/plantuml/uml/>
- 把 .puml 文件内容粘贴进去 → 导出 PNG/SVG

### Confluence

1. 安装 **PlantUML for Confluence** 插件
2. 插入宏 → PlantUML → 粘贴 .puml 内容
3. 保存即渲染（自动支持主题）

---

## 主题与样式

所有图统一使用 `hive-theme.puml`，包含品牌色、字体、皮肤。

修改主题：编辑 `hive-theme.puml` 顶部变量，重新渲染全部图即可统一风格。

---

## 与 ASCII 版的差异

| 维度 | ASCII（ARCHITECTURE_DIAGRAM.md） | PlantUML（本目录） |
|------|----------------------------------|-------------------|
| 适用场景 | Markdown / 终端 / 快速阅读 | Confluence / PPT / 高保真文档 |
| 可编辑性 | 改起来麻烦 | 改 .puml 一行即可全图更新 |
| 视觉 | 字符艺术风 | 专业矢量图 |
| 维护成本 | 高（改一处全图手调） | 低（结构化定义） |

**建议**：日常用 ASCII 版快速看图，正式文档/PPT 用 PlantUML 渲染的 SVG/PNG。