# DESIGN.md — MLTD Official Theater Visual System

## 美学方向：剧场官方站视觉体系（复用官网样式与组件）

查阅站直接复用《偶像大师 百万现场 剧场时光》官网现有组件与样式体系（与 `MLTDLocalServer` 同源），全部资源随站本地打包，**运行时零流量发往官网或 Google Fonts**：

- **级联层架构**：`src/styles/layers.css` 显式声明 `@layer fallback, official, app;`；`src/official/share.css` 运行于 `@layer official`；`src/app.css` 在 `@layer fallback` 提供断链兜底，在 `@layer app` 安全中和官网全局 reset（`font-size: 62.5%`、`img { width: 100%; pointer-events: none; }`、`:focus { outline: 0; }`）并完成查阅站模块与暗色模式适配。
- **复用官网核心组件**：
  - 剧场暗红菱格星芒背景（`.common-bg` / `.common-bg__mask` / `.common-bg__blink`）
  - 剧场子页横幅顶栏（`.common-header` + `.system-header__bg` / `.story-header__bg` + `.header-logo` + 金色丝带 `.common-h1`）
  - 剧场跑马灯泡分割条（`.common-line` / `.common-line__dot`）
  - 金色胶囊导航栏（`.system-navi` / `.system-navi__item--btn`）
  - 四角星芒羊皮纸主面板与交替色带（`.system-block` / `.system-details__block`）、点线标题（`.system-h2`）与深红双星小标题（`.system-h3`）
  - 告知框（`.announce-block`，用于致命错误回退）
  - 官网金/黑位图按钮（`.common-button.button-gold` / `.btn-official-blk` / `.btn-official-blk--rect`）
  - 偶像三大属性微徽章（`.idol-group.g1/g2/g3 .idol-group__logo`：Princess / Fairy / Angel）
  - 红星引导折叠面板（`<details class="disclosure-panel">` / `.song-versions` / `.song-singers`）
  - 官网页脚导航（`.footer-navi` + `icon_blink.png.webp` 星形分隔）

## 色彩令牌（Light & Backstage Dark，正文 WCAG AA ≥ 4.5:1）

| 语义角色 | 浅色模式（Official Ivory） | 深色模式（Backstage Velvet） | 用途说明 |
| --- | --- | --- | --- |
| `--stage-bg-b` | `#cf000a` | `#54040a` | 剧场幕布底色 |
| `--surface` | `#fff4d9` | `#1f1718` | 主羊皮纸面板 |
| `--surface-stripe` | `#fae9c3` | `#261d1f` | 交替色带、弹窗头尾 |
| `--surface-card` | `#fffdf7` | `#2b2123` | 内容卡片、表单输入框 |
| `--surface-sunken` | `#f5e2b5` | `#35292b` | 进度槽、缩略图底面、代码块 |
| `--border` / `--border-strong` | `#e3c586` / `#c9972e` | `#5c4524` / `#8f6b32` | 香槟金边框与分隔 |
| `--text` | `#4d040d` | `#f7ecd6` | 主正文、译文、标题 |
| `--text-secondary` | `#622227` | `#e2d2b5` | 日文原文、列表正文 |
| `--text-muted` | `#744338` | `#c2b092` | 次要元信息、标签 |
| `--primary` / `--primary-fill` | `#b00911` / `#cf000a` | `#ff8b94` / `#b80f1a` | 主色文字与实心强调 |
| `--accent` | `#004ec7` | `#7db4ff` | 多页标记、无需翻译、术语下划线 |
| `--gold` | `#8f5600` | `#f5c35e` | 待确认状态 |
| `--success` | `#166534` | `#5cd694` | 已确认、可写状态 |
| `--teal` | `#0f766e` | `#62e3d0` | 缩略图派生状态 |
| `--danger` | `#9e1b18` | `#ff9994` | 告警与危险操作 |

## 官网位图按钮比例红线

所有官网位图按钮严禁使用 `background-size: 100% 100%`，必须使用 `background-size: contain` 并锁定素材原生宽高比，避免四角星形与虚线圆点拉伸变形：

- `bg_btn_gold.png.webp`（`900×210`）→ `aspect-ratio: 30 / 7`
- `bg_btn_blk.png.webp`（`690×160`）→ `aspect-ratio: 69 / 16`
- `bg_btn_blk_pc.png.webp`（`600×90`）→ `aspect-ratio: 20 / 3`

## 排版、主题同步与无障碍

- **字体与数字**：中文优先 `Noto Sans SC` / `PingFang SC` / `Microsoft YaHei`，日文原文统一 `lang="ja"` 并兼容 `M PLUS 1p`；统计、页码、行号启用 `font-variant-numeric: tabular-nums`。
- **主题切换**：`<meta name="color-scheme">` 与 `localStorage["mltd.theme"]`（`system` / `light` / `dark`）在首屏内联脚本与跨标签页 `storage` 事件中保持同步，防止主题闪烁。
- **焦点与动画**：统一使用高对比度 `:focus-visible` 焦点环、跳过导航链接 `.skip-link`、当前页 `aria-current="page"` 标识，并在 `@media (prefers-reduced-motion: reduce)` 下关闭动画过渡。
- **资产与隐私边界**：`src/official/` 中仅打包渲染必需的 22 个官网静态资源，经 Vite 相对路径哈希输出；`test/test_frontend_contract.mjs` 自动守门禁止出现官网域名、Google Fonts、`/relive/official/`、`@charset`、`@import` 与 `background-size: 100% 100%`。
