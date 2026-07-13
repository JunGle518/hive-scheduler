# 「蜂巢」SVG 高保真架构图

> 配套：PlantUML 版 / ASCII 版
> 用途：直接放进 PPT / Keynote / Keynote / Figma / Sketch / 设计稿
> 格式：SVG 矢量，任意缩放无损

---

## 文件清单

| 文件 | 内容 | 尺寸 | 推荐场景 |
|------|------|------|----------|
| `logo-hive.svg` | 蜂巢品牌 Logo | 512×512 | PPT 封面 / 文档角标 / 头像 |
| `architecture-overview.svg` | 整体架构一张图（4 层） | 1600×1000 | 技术分享首页 / 评审 PPT |
| `request-lifecycle.svg` | 请求生命周期（左到右时间线） | 1800×600 | 性能调优分享 / 压测报告 |
| `protection-layers.svg` | 限流/熔断/降级防护层级 | 1400×1000 | 三高设计分享 |
| `deployment-topology.svg` | K8s 部署拓扑 | 1600×1000 | 部署评审 / 运维手册 |

---

## 渲染特性

- ✅ 矢量 SVG（任意缩放）
- ✅ 嵌入字体（中文支持 Microsoft YaHei / PingFang SC）
- ✅ 模块化（每个组件是独立 `<g>`，可在 Figma 二次编辑）
- ✅ 配色统一（hive-theme.puml 同款色板）

---

## 在 PPT 中使用

1. **直接插入**：PowerPoint → 插入 → 图片 → 选择 .svg
2. **可编辑**：右键 → "转换为形状"（Office 365 支持）
3. **高保真**：另存为 PNG（300 DPI）用于打印

---

## 在 Figma 中编辑

1. Figma → File → Import → 选择 .svg
2. 所有图层自动识别为 Vector
3. 可改色、拆组件、加动画

---

## 自定义配色

编辑每个 SVG 文件顶部的 `<defs>` 中的变量：

```xml
<style>
  :root {
    --brand-primary: #1E88E5;
    --brand-secondary: #FF9800;
    --brand-success: #43A047;
    --brand-danger: #E53935;
    --brand-neutral: #546E7A;
  }
</style>
```

替换后所有引用 `fill="var(--brand-primary)"` 的元素自动更新。

---

## 制作工具

| 工具 | 用途 |
|------|------|
| PlantUML | 一键生成 SVG（推荐） |
| Excalidraw | 手绘风格（适合分享） |
| draw.io | 流程图（适合运维） |
| Figma | 高保真设计（适合产品） |
| Adobe Illustrator | 印刷级输出 |

**推荐工作流**：先用 PlantUML 画结构 → 导出 SVG → 进 Figma 美化 → 嵌入 PPT