---
name: WeBook
description: 清晰克制的中文内容社区 — 靛紫导航、翠绿创作、纸面中性底
colors:
  primary: "#8b3a2a"
  primary-deep: "#6f2e21"
  primary-soft: "rgba(139, 58, 42, 0.1)"
  accent-write: "#0d6e5f"
  accent-write-deep: "#0a5c4f"
  accent-digest: "#b45309"
  neutral-bg: "#f3efe8"
  neutral-surface: "#fffcf7"
  neutral-ink: "#1a1714"
  neutral-muted: "#6b6459"
  neutral-border: "#e2e8f0"
typography:
  display:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, PingFang SC, Microsoft YaHei, sans-serif"
    fontSize: "1.75rem"
    fontWeight: 800
    lineHeight: 1.2
    letterSpacing: "-0.03em"
  headline:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, PingFang SC, Microsoft YaHei, sans-serif"
    fontSize: "1.25rem"
    fontWeight: 700
    lineHeight: 1.3
    letterSpacing: "-0.02em"
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, PingFang SC, Microsoft YaHei, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.6
    letterSpacing: "normal"
  label:
    fontFamily: "-apple-system, BlinkMacSystemFont, Segoe UI, Roboto, PingFang SC, Microsoft YaHei, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 600
    lineHeight: 1.4
    letterSpacing: "0.01em"
rounded:
  sm: "10px"
  md: "14px"
  lg: "16px"
  xl: "20px"
spacing:
  xs: "8px"
  sm: "12px"
  md: "16px"
  lg: "24px"
  xl: "40px"
components:
  button-primary-nav:
    backgroundColor: "{colors.primary}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    padding: "0 14px"
    height: "36px"
  button-primary-write:
    backgroundColor: "{colors.accent-write}"
    textColor: "#ffffff"
    rounded: "{rounded.sm}"
    padding: "0 22px"
    height: "44px"
  button-outline:
    backgroundColor: "{colors.neutral-surface}"
    textColor: "#334155"
    rounded: "{rounded.sm}"
    padding: "0 18px"
    height: "44px"
  card-feed:
    backgroundColor: "{colors.neutral-surface}"
    rounded: "{rounded.lg}"
    padding: "24px"
---

# Design System: WeBook

## Overview

**Creative North Star: "The Reading Desk"**

暖纸色背景、衬线标题、赤陶色品牌锚点、翠绿创作按钮——像一张干净的书桌，而非 SaaS 模板站。全站弃用 Ant Design ProLayout，统一 `SiteShell` 顶栏。

**Key Characteristics:**

- 双 accent 分工：靛紫 = 导航/链接/资料；翠绿 = 创作/发布；琥珀 = 站外聚合
- 大圆角表面（14–20px）+ 轻阴影，悬停时轻微抬升（translateY -4px）
- 系统中文友好字体栈，无 Inter 依赖
- 分区标题带色块图标底，而非通用圆角图标砖
- 全文阅读区 max-width 880px，首页 feed max-width 1440px

## Colors

靛紫锚定信任与导航，翠绿专用于创作主操作，背景保持冷灰纸感。

### Primary

- **Studio Indigo** (#4f46e5): 顶栏「创作中心」、链接 hover、评论强调、资料页主按钮渐变起点
- **Ink Indigo** (#312e81): 渐变深色端、标题强调

### Secondary

- **Write Teal** (#059669): 「写文章」「去创作」主 CTA，与导航紫刻意区分
- **Digest Amber** (#d97706): 每日速递分区图标与标签

### Neutral

- **Paper Cool** (#f1f3f9): 页面背景 + 径向淡染
- **Surface White** (#ffffff): 卡片、Hero、顶栏
- **Slate Ink** (#0f172a): 标题与正文主色
- **Slate Muted** (#475569): 摘要与次要说明（禁止再浅于 #64748b 用于正文级文字）
- **Hairline** (#e2e8f0): 卡片边框与分隔

### Named Rules

**The Two-Accent Rule.** 靛紫与翠绿不得在同一按钮上混用；一页最多一个翠绿实心主按钮。

**The Muted-Text Rule.** 彩色 Hero 或标签底上不用 `type="secondary"` 默认灰；改用 `#334155` 或带色相的深 tint。

## Typography

**Display / Body Font:** 系统栈（PingFang SC / Microsoft YaHei 优先）

**Character:** 偏中性、略紧字距的标题；正文 1.6 行高，长文 1.9。

### Hierarchy

- **Display** (800, 28px, -0.03em): 首页 Hero、页面主标题
- **Headline** (700–800, 20px, -0.02em): 分区标题（站内创作 / 每日速递）
- **Title** (700, 17px): 卡片标题，最多 2 行截断
- **Body** (400, 15px, 1.6): 描述、摘要；max 65–75ch
- **Label** (600, 13–14px): 表单标签、元数据、时间戳

### Named Rules

**The Balance Rule.** `h1`–`h3` 使用 `text-wrap: balance`；长段落使用 `text-wrap: pretty`。

## Elevation

混合策略：默认轻阴影界定卡片；悬停加深并抬升。不用深色大模糊（避免 2014 风）。

### Shadow Vocabulary

- **Rest** (`0 1px 3px rgba(15,23,42,0.04)`):  feed 卡片默认
- **Lift** (`0 12px 24px -6px rgba(15,23,42,0.08)`): 卡片 hover
- **Panel** (`0 12px 40px rgba(15,23,42,0.1)`): 文章阅读、资料大卡

### Named Rules

**The Flat Hero Rule.** Hero 区阴影弱于内容卡片；靠边框与淡渐变区分，不靠重阴影。

## Components

### Buttons

- **Shape:** 10–12px 圆角
- **Primary Nav:** 靛紫渐变，白字，高 36px（顶栏）
- **Primary Write:** 翠绿渐变，白字，高 44px（创作）
- **Outline:** 白底 + 1.5px #cbd5e1 描边，hover 靛紫描边
- **Hover / Focus:** 150–200ms ease；focus 3px primary-soft 外发光

### Cards / Containers

- **Corner:** 16px（feed），20px（Hero / 阅读）
- **Background:** #fff；避免卡片内再套虚线大 Card（空态除外）
- **Border:** 1px #e2e8f0
- **Hover:** translateY(-4px) + Lift 阴影
- **Padding:** 20–24px

### Inputs

- **Search:** 全圆角 pill，focus 靛紫描边 + soft glow
- **Auth:** 50px 高输入框，1.5px #ecedec 边框

### Navigation

- ProLayout 顶栏：白底半透明、搜索居中 grid、右侧创作中心 + 我的
- 移动端：搜索换行、右侧按钮可折行

## Do's and Don'ts

### Do:

- **Do** 用 CSS 变量 `--wb-*` 或 Ant Design token 扩展色，避免散落硬编码
- **Do** 为加载、空态、AI 审核提供全屏或区块级明确反馈
- **Do** 保持「创作」按钮在全站同为翠绿渐变

### Don't:

- **Don't** 使用典型 SaaS 落地页套路：紫蓝渐变 Hero、Inter、图标方块标题
- **Don't** 卡片嵌套卡片（列表项已是卡片时，外层不再包厚 Card）
- **Don't** 在彩色背景上使用浅灰 secondary 正文
- **Don't** 使用 bounce / elastic 缓动
- **Don't** 各页 invent 新按钮样式；复用 `home-btn-write`、`webook-nav-create-hub` 等已有类
