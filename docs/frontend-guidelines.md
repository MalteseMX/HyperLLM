# 前端规范

适用于 `frontend/admin` 和 `frontend/console`。这是页面实现前的硬约束，不是建议。

## 1. 技术基线

- React + Vite + TypeScript。
- shadcn/ui preset：`b27GcrRo`，组件 base 使用 Base UI。
- CLI 统一使用 `pnpm dlx`，不使用 `npx`。
  - style: `rhea`
  - base color: `neutral`
  - theme: `neutral`
  - icon: `lucide`
  - body font: `Inter`
  - radius: `default`
  - menu: `default / subtle`
- 动效使用 Animate UI，通过其 CLI 替换已安装 shadcn 组件的 primitive import。
- 基础组件只来自 shadcn/ui 和 Animate UI。
- 禁止自己实现 Button、Input、Select、Dialog、Sheet、Dropdown、Tabs、Table、Form、Toast 等已有 primitive。
- 页面级组合允许，但必须由上述组件拼装。
- shadcn/Base UI 的所有可交互控件统一 `cursor: pointer`；禁用状态使用 `cursor: not-allowed`。该规则在全局 CSS 中定义，不只改 Button。
- 图标只用 Lucide。
- 禁止混用多个图标库或不同 stroke width。

## 2. 四条硬规则

### 2.1 禁止多层嵌套卡片

- 页面背景不是卡片。
- 卡片内部禁止再放卡片。
- 卡片内的分组只能使用：
  - 标题 + 间距；
  - `Separator`；
  - 无边框 section；
  - Table。
- 禁止 `Card > Card > Card`。
- 禁止 border、shadow、background 三层同时叠加。
- 一个区域最多一层 elevation：有 border 就不加明显 shadow，有 shadow 就不再加 border。
- 列表页使用 Table，不使用卡片网格。

### 2.2 同心圆角

圆角从父到子递减，内层不能比外层更圆。

```text
innerRadius = max(outerRadius - padding, 4px)
```

- 外层容器使用 `--radius` 派生 token，例如 `rounded-xl`。
- 内部按钮、输入框、badge 使用更小一级，例如 `rounded-md` 或 `rounded-lg`。
- 不允许在同一层级混用 `rounded-full`、`rounded-3xl`、`rounded-md`。
- 不写任意像素圆角。
- 卡片内边距变化时，内部圆角同步调整。
- 表格容器、按钮、弹层、侧栏使用同一套 token。

### 2.3 页面自解释，少解释文字

表达优先级：

```text
组件行为 > 标签 > 表头/字段名 > 空状态 > 简短说明 > 段落
```

- 表头必须说明列含义。
- 表单必须有 label，不能只用 placeholder。
- 状态用文字 badge，不只靠颜色或圆点。
- 空状态必须给出下一步动作。
- 错误状态必须包含：
  - 发生了什么；
  - request ID；
  - 可执行动作。
- 禁止在每个标题下加解释性副标题。
- 禁止欢迎语、产品介绍、功能介绍段落。
- 禁止 tooltip 替代 label。
- 禁止用大段文字解释一个组件已经能表达的行为。

### 2.4 禁止滥用渐变

- 禁止装饰性渐变背景、渐变文字、渐变按钮、发光边框。
- 禁止 glassmorphism、backdrop blur、noise、mesh gradient、radial blob。
- 渐变只允许用于有数据含义的图表，并且必须有图例和坐标。
- 状态色用语义 token，不用渐变表达状态。
- 默认 neutral + 单一 accent。

## 3. 其他 AI-slop 禁止项

### 布局

- 后台第一屏做 hero / 营销页。
- 居中 768px 窄容器承载后台。
- bento grid、卡片网格滥用。
- 每个区块都套 Card。
- 标题字号 48–56px。
- 过度留白导致信息密度过低。
- 卡片高度强行统一。
- 侧栏 icon-only 且没有 tooltip。
- 多层导航。

### 颜色与质感

- 紫色/靛蓝 SaaS 默认色滥用。
- 深色模式纯黑 + 霓虹色。
- 灰底灰字、低对比度。
- 每个状态都用彩色 pill、彩色圆点、彩色左边框。
- 所有图标都塞进彩色圆角方块。
- 发光、光晕、玻璃、3D、透视、hover tilt。
- 圆角过大。
- 过度使用 border + shadow。

### 文案

- “Seamless”“effortless”“supercharge”“unlock”“empower”“next-generation”。
- 每个标题下都有副标题。
- “Pro tip”“Did you know”“AI-powered”。
- Emoji、✨、🚀、sparkles 图标。
- Lorem ipsum、假用户、假头像、假客户 logo。
- 假指标、随机 sparkline、无时间范围的 `+12.5%`。
- 用图表展示一个数字就能说明的事情。
- 只有相对时间，没有绝对时间和时区。
- 金额、币种、单位格式不统一。
- Title Case 与 sentence case 混用。

### 动效

- 页面加载所有元素依次 fade/slide。
- 所有卡片 hover 上浮。
- 无限循环动画、自动轮播、打字机效果。
- 装饰性 confetti、庆祝动画。
- 每个操作都 toast。
- 不尊重 `prefers-reduced-motion`。
- Animate UI 只用于装饰，而不是表达状态变化。

### 数据与表格

- 表格列过多。
- 每行塞头像、图标、多个 badge。
- 数字不用 tabular-nums，金额不对齐。
- 空状态没有动作。
- 错误只有“Something went wrong”。
- 装饰性 activity feed。
- 不可用的搜索、筛选、命令面板、快捷键提示。
- 永远 pulse 的假 skeleton。

### 表单

- placeholder 当 label。
- 输入框过大，像 landing page。
- 没有字段级校验。
- 多主按钮。
- destructive 操作与普通操作同色同权重。
- 简单表单使用 Dialog，较复杂的编辑优先使用页面内表单。
- modal 中再开 drawer。

### 可访问性

- 缺少 focus-visible。
- icon-only 按钮没有 aria-label。
- 只用颜色表达状态。
- 键盘不可用。
- 对比度不足。
- 不尊重 reduced motion。
- 没有语义化标题层级。

## 4. 页面结构

Admin 和 Console 统一：

```text
Sidebar
Header
Content
```

- Header：
  - SidebarTrigger；
  - 当前区域；
  - 账号菜单。
- 页面标题区：
  - 标题；
  - 一句必要的上下文（可省略）；
  - 右侧主操作。
- 列表页：
  - 筛选栏（仅在有筛选需求时）；
  - Table；
  - 分页；
  - 空状态。
- 详情页：
  - 标题 + 状态 + 操作；
  - 属性区；
  - 关联资源 Table/Tabs。
- 表单：
  - 页面内表单或 Dialog；
  - 字段级错误；
  - 清晰的提交/取消。
- 危险操作：
  - AlertDialog；
  - 明确对象名称；
  - destructive 按钮。

## 5. 组件规则

- 先查 shadcn 是否已有；没有再看 Animate UI；两者都没有才允许写页面级组合。
- 不 fork shadcn 组件来改风格；用 class 覆盖和 preset token。
- 不新增自定义 variant，除非该状态在多个页面重复出现。
- 动效只用于：
  - 弹层进入/退出；
  - 展开/收起；
  - 页面切换；
  - 加载状态；
  - 状态变化提示。
- 不做装饰性文字动画、背景动画、循环动画。
- 动画时长以 150–250ms 为主，退出快于进入。

## 6. 字体与排版

- 使用 preset 的 Inter。
- 后台页面标题 20–24px。
- 区块标题 16px。
- 正文 14px。
- 辅助文字 12–13px。
- 数字和金额使用 `tabular-nums`。
- 标题使用 sentence case。
- 禁止在后台使用 hero 级大标题。

## 7. 数据展示

- 只显示真实后端数据。
- 没有数据时显示空状态，不生成假数据。
- 列表优先 Table，不用卡片网格。
- 金额、币种、时间格式统一。
- 时间同时提供绝对时间；时区明确。
- 状态 badge 必须有文字。
- 图表只在数据关系需要时使用，必须有图例、坐标和时间范围。

## 8. 空状态、错误、加载

- 空状态：一句说明 + 一个动作。
- 错误：原因 + request ID + 重试/返回动作。
- 加载：简短文本或 Skeleton，不使用装饰性 spinner。
- 禁止假 loading、无限 skeleton、每个操作都 toast。
- 成功反馈只在结果不明显时使用。

## 9. 初始化前置条件

当前 Vite 项目需要先完成 Tailwind 和路径别名，再执行 shadcn preset：

```bash
pnpm add tailwindcss @tailwindcss/vite
```

- `vite.config.ts` 引入 `@tailwindcss/vite` 和 `@` alias。
- `tsconfig` 配置 `@/*` paths。
- `src/index.css` 引入 Tailwind。
- 然后执行：

```bash
pnpm dlx shadcn@latest init --preset b27GcrRo --template vite --base base
```

- 再按需安装 shadcn 组件。
- Animate UI：

```bash
pnpm add @animate-ui/react motion
pnpm dlx @animate-ui/cli@latest animate all
```

- 不一次性安装所有 Animate UI 装饰性组件。

## 10. Review Checklist

提交前端改动前逐项检查：

- 是否出现嵌套卡片？
- 内层圆角是否大于外层？
- 是否有装饰性渐变、玻璃、发光？
- 是否有营销 hero 或解释性段落？
- 是否用了自己写的 primitive？
- 是否混用了图标库？
- 是否有假数据、假指标、假头像？
- 是否有不可用的搜索/筛选/命令面板？
- 是否所有状态都有文字和动作？
- 是否支持键盘、focus-visible、reduced motion？
- 页面是否在 1280 / 1024 宽度可用？
- 表格数字是否对齐？
- 是否每个操作都 toast？
- 是否存在卡片 hover 上浮、页面加载级联动画？
