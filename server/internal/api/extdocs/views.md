---
title: 插件视图（VTL）
slug: views
description: VTL 流式 DSL、标签集与属性、动作回路、pane 与刷新、从声明式卡片迁移
category: 贡献面
order: 80
---

# 插件视图（VTL）

插件可以在对话流里、或钉在工作区面板上，渲染**原生外观**的交互视图。

视图的内容是一段 **VTL**——一门方括号 DSL，由原生解释器逐段渲染成真实组件：

```
[card tt:北京天气]
[row]
  [stat l:气温 tx:31°C v:accent]
  [badge tx:升温 v:warn]
[/row]
[p 未来三小时持续升温，注意补水。]
[/card]
```

两条底线决定了这套东西的形状：

- **DSL 里没有代码这个概念。** 没有 `<script>`、没有 `style` 直通、没有任意事件、没有求值器。前端是静态导出 + 回环无鉴权——往前端塞任意 JS 等于越过整个权限模型。
- **数据推送式。** 插件 `emit`，前端渲染；前端不回拉插件。

「原生外观」正是从「只能用白名单标签」这条约束里来的：视觉密度、圆角、材质全部继承主题 token，明暗与质感自动跟随。

> **从声明式卡片迁移？** 直接跳到本页末尾的「从 `cards` 迁移」。

## 视图 = 自包含事件

一帧视图就是一条普通插件事件，载荷里带着那段 DSL：

```jsonc
{
  "id": "plugin:com.demo.weather:view:weather:beijing",
  "kind": "view",
  "title": "北京天气",
  "payload": {
    "vtl": "[card tt:北京天气]\n[stat l:气温 tx:31°C]\n[/card]",
    "source": "plugin:com.demo.weather",
    "viewId": "weather",
    "instance": "beijing",
    "actions": ["refresh"]
  }
}
```

**为什么自包含**（而不是前端按 id 回拉）：

1. **转录是唯一真源**——历史会话重开、回退/分支之后、插件已卸载或已更新，视图都按**当时**的内容原样渲染。
2. **跨机/移动端零改动**——远程会话的事件经现有代理原样到达，控制端不需要再去属主机器拉插件资产。
3. 没有缓存失效问题。

DSL 比等价的 spec+data 小一个数量级，而同 EventID 重发是**替换**不是追加，盘上恒一份。

**刷新 = 同 EventID 重发**，SSE 实时到前端，视图原位更新。

## 语法

两种形式，仅此而已：

```
[标签名 属性:值 正文]          自闭合
[标签名 属性:值]…[/标签名]     容器
```

- 属性是 `键:值`。值含空格或冒号时加引号：`tt:"磁盘 占用"`。
- **属性键是封闭集合**：键不在表里，整个 token 归正文。所以正文里写 `结果: 成功` 不会被切碎。
- 正文里的字面方括号写 `\[` `\]`。
- 布尔属性只写键：`[table stripe]`。

**没有插值、没有 `if`、没有 `forEach`、没有本地状态。** 视图模型的计算发生在你的 JS 里——要展开一张表，就在 JS 里把每一行拼进字符串。少一门语言，也就少一个注入面。

## 标签集

| 类别 | 标签 | 要点 |
|---|---|---|
| 结构 | `card` `row` `col` `sec` `hr` `space` | `card` 不是一张视觉卡片，是**分节容器**：默认无边框无底色，靠留白与细分隔线组织。`row`/`col` 收 `gap:sm\|md\|lg` |
| 文本 | `h` `p` `q` `small` `muted` `md` `code` `katex` | `h` 收 `lv:1..4`；`md`/`code`/`katex` 是原始块，内部原样保留。⚠️ `md` / `katex` 依赖宿主注入的渲染器（各面都已供给），见下方「这三个标签依赖宿主注入的渲染器」 |
| 数据 | `stat` `badge` `kv` `table` `tr` `td` `progress` `chart` `list` `li` | `table` 由 `tr`/`td` 子标签构成，`[tr hd]` 是表头行，`td` 收 `al:c\|r`；`chart` 见下 |
| 反馈 | `note` `empty` | `note` 收 `v:info\|warn\|err\|ok` |
| 折叠 | `det` `tabs` `tab` | `det` 收 `tt` 与布尔 `open` |
| 媒体 | `img` `icon` `mermaid` `diff` | `img` **只收 `data:image/`**——外链图片是追踪像素/隐私外泄向量，禁。`icon` 的 `n` 见下方白名单。⚠️ `mermaid` 同上，见下 |
| 交互 | `form` `input` `ta` `sel` `chk` `btn` | **仅插件视图可用**（agent 自己画的汇报里全部渲染成禁用态） |

### 这三个标签依赖宿主注入的渲染器

`md` / `katex` / `mermaid` **本身不带渲染器**——它们把内容交给宿主在渲染面上注入的
两个钩子（markdown 与 mermaid；`katex` 走 markdown 那一个）。**今天每一个渲染面都供给了
它们**：对话流、插件工作台的 VTL 演练场、钉在工作区的 pane、模型渠道卡。所以这三个标签
在哪一面上都正常渲染，你不需要为此调整写法。

⚠️ 之所以专门留一条，是因为**它塌过一次**：0.16.3 接 `mermaid` 时把构造点数漏了一个，
漏掉的恰好是本文档主推的 pane——于是钉住的插件视图里 `[md]` 显示成原始 markdown、
`[katex]` 显示成字面 `$x^2$`、`[mermaid]` 掉回 `<pre>`，而**全程没有任何报错**。
0.16.63 新增渠道卡这一面时一并核过了全部构造点。

对你的影响只有一句：这类故障的形状是**静默降级**而不是异常。如果你在某个面上看到这三个
标签输出了源码文本，那是宿主的缺陷，**请报给我们，不要改你的 DSL 去绕开它**。

`code` / `diff` 不受影响（它们是自带实现的原始块），`chart` 也不受影响（宿主编译成 SVG）。

### `icon` 的名字白名单（24 个，写别的落中性圆点）

```
branch  check   chevron  clock   database  down    file   folder
globe   info    layers   minus   plus      right   search server
spark   terminal trenddown trendup up      warn    x      zap
```

拼错**不会报错也不会消失**，会渲染成一个中性圆点——所以名字写错的症状是「图标不对」，
而不是「图标没了」。

### 两个「写了不生效」的属性

| 属性 | 现状 |
|---|---|
| `code` / `diff` 的 `lang` | 只写进 DOM 的 `data-lang`，**没有语法高亮、也不显示语言名**。今天写它等于什么都没写（`diff` 的增删着色是按行首字符判的，与 `lang` 无关）|
| `sel` 的 `req` | 渲染器不读它。必填在效果上靠「初值回落第一项」成立——下拉永远有值，所以提交时这一项不会缺 |

颜色只有**五档语义**，走 `v:` 属性：`accent` / `ok` / `warn` / `err` / `muted`。没有自由颜色值——样式完全由组件决定，这正是「长得像应用而不像网页」的来源。

### 图表

```
[chart typ:bar cats:"C,D,E" vals:"412,220,88" unit:GB tt:磁盘占用]
```

- `typ` ∈ `bar` / `line` / `area` / `scatter` / `pie` / `donut`
- `cats` 是类目串，`vals` 是数值串，都是逗号分隔
- 多系列：`vals` 用 `|` 分组，`series` 给每组命名——`vals:"12,15|9,11" series:"收入,支出"`
- `scatter` 的 x 取 `cats`（必须是数值）、y 取 `vals`
- `pie`/`donut` 的标签取 `cats`、数值取第一个系列

图表是宿主编译的纯 SVG，零脚本、零外链。

### 表单

```
[form sub:save]
  [input n:city ph:"城市" val:北京]
  [sel n:unit opts:"摄氏,华氏" val:摄氏]
  [btn tx:保存 typ:submit v:primary]
[/form]
```

提交时收集所有 `n:` 命名的输入值，一次性交给动作 `save`。不需要「本地 state + bind + args 引用 state」那条三段式。

- 值一律是**字符串**（`payload` 的类型是 `Record<string, string>`）。数字、布尔要自己转。
- `dis`（禁用）的项**不参与提交**——它在载荷里整个不出现，不是出现一个空串。读的时候要判断键在不在。
- `chk` 未勾选同理，键不出现。
- `sel` 没给 `val` 时回落 `opts` 的**第一项**，所以下拉永远有值。

## 硬上限

| 项 | 上限 | 执法点 |
|---|---|---|
| 单视图字节 | 256 KB | **Go 侧发射端硬拒**（`vantaloom.view()` 抛异常，不截断） |
| 节点数 | 800 | 渲染器 |
| 嵌套深度 | 16 层 | 渲染器（超深子树丢弃） |
| 单属性长度 | 16 KB（`img` 的 `src` 除外，它只受整段视图的字节上限约束） | 渲染器 |
| 事件载荷 | 1 MB | Go 侧 `vantaloom.emit()` |

四项视图上限**均可配**（插件工作台 → 配置面板，全局或逐插件；渲染器经
`GET /v1/plugins/runtime-config/view-limits` 现取）。

超限的处理**按位置分两种，不要混**：

- **单视图字节**在 Go 侧就**抛异常**——截断点可能落在 `[code]` 这类原始块或半个标签里，补在末尾的说明会被一起吞掉，那是一次静默毁形。视图太大就拆小。
- **节点数 / 深度 / 属性长度**在渲染器侧生效：截断 + **在页面上明说**，不静默。

> 口径差异（不影响你写代码，但排障时会看到）：Go 侧量**字节**，渲染器量 **UTF-16
> 码元**。中文内容下 Go 侧更严、先拦。

## 降级：未知一律静默降级，不报错

输入是**不可信文本**（可能来自旧版本插件或远端机器）。报错会让一个拼错的标签毁掉整个视图，而降级只损失那一处：

| 情形 | 行为 |
|---|---|
| 未知标签 | 原样降级成文本——你看得见自己写了什么，不静默吞掉 |
| 未知变体（`v:` 的值不在五档里） | 丢弃该属性，标签照常渲染 |
| 未知属性键 | 键是别的标签的合法属性 ⇒ 丢弃；键根本不是 VTL 属性 ⇒ 归正文 |
| 未知 `icon` 名 | 渲染成中性圆点，不丢弃、不报错 |
| **容器里放了不该放的子标签** | ⚠️ **静默丢弃**，见下 |
| 单个节点渲染出错 | 就地兜住，兄弟节点照常 |
| 未闭合的尾巴 | 容器出续写指示；自闭合标签一个字都不出（流式期间这是常态） |
| 插件已卸载/停用 | 历史视图照常渲染（载荷自包含）；点动作 → 明确提示 |
| 动作端点 4xx/5xx | 按钮错误态 + 提示带后端原文 |

⚠️ **「不静默吞掉」这条只对未知标签成立，不对非法子节点成立。** 四个容器只收固定的
子标签，别的**一律静默消失**（不降级成文本、不出提示）：

| 容器 | 只收 |
|---|---|
| `table` | `tr` |
| `tr` | `td` |
| `tabs` | `tab` |
| `list` | `li` |

所以 `[table][p 这张表统计了…][tr]…[/tr][/table]` 里那句 `[p]` 会**无声消失**。
说明文字请放到容器**外面**。

## 清单声明

```jsonc
{
  "views": [
    {
      "id": "weather",
      "title": "天气",
      "surfaces": ["conversation", "pane"],
      "actions": ["refresh", "save"],
      "refresh": { "intervalSec": 300, "signals": ["run"] }
    }
  ],
  "permissions": { "emitEvents": true }
}
```

`actions` 是**该视图的动作注册表**：`clk:名字` / `sub:名字` 里的名字不在这张表里，按钮就渲染成禁用态，服务端也会拒绝派发。

声明了 `views` 就必须申请 `emitEvents`——视图帧只有一条下发通道，缺授权时每次渲染都会被拒，而症状发生在运行期。装载期直接拒绝，好过让你在运行时猜。

## 宿主 API

```js
// 推一段视图。同 (viewId, instance) 重复推 = 原位刷新。
vantaloom.view(viewId, dsl, { title, instance })

// 注册动作处理器。
vantaloom.viewAction(viewId, (action, payload, ctx) => {
  if (action === "refresh" || action === "$init") {
    vantaloom.view(viewId, render(fetchData()), { title: "天气" })
  }
})
```

`payload` 是表单收集到的 `n:` 命名值（`{[name]: string}`）；`clk:` 触发时为空对象，或在按钮带 `arg:` 时为 `{ arg: "…" }`。

处理器内部通常再调一次 `vantaloom.view()` 把新视图推回去——**刷新就是重发整段 DSL**。

## 动作回路

### 插件动作

```
[btn tx:刷新 clk:refresh]
[form sub:save] … [/form]
```

前端 POST 到会话作用域端点，后端派发到插件的 `viewAction` handler。

- **无审批门**——动作是用户亲手点的（点击即授权），但仍在授权 + 看门狗 + 崩溃隔离伞下。
- 后端校验 pluginId 必须拥有该视图，插件不能替兄弟插件发动作。
- 动作名不在清单的 `actions` 里 → 拒绝派发。

### `$init` / `$refresh` 约定动作

- pane 空态（会话里还没有该视图的事件）显示「向插件请求数据」按钮 → 发 `$init`。插件应响应它推出首帧，pane 就不依赖 agent 先调工具即可自举。
- 渲染模式的宿主挂载时发 `$init`，刷新时发 `$refresh`。插件通常用同一个 handler 处理两者，并且**不能假设 `ctx.conversationId` 在场**（设置面/全局面渲染没有会话）。

### 宿主动作（前端直接执行，不经插件）

以 `$` 开头，作用对象来自按钮的 `arg`：

```
[btn tx:复制 clk:$copy arg:"要复制的文本"]
[btn tx:打开 clk:$open-url arg:"https://example.com"]
```

白名单五个，不可扩展：`$copy` / `$open-url`（仅 http/https）/ `$open-file` / `$jump-round` / `$toast`。

`$` 前缀对插件**保留**——不要用它命名自己的动作。

## pane：钉在工作区的常驻视图

清单里给视图加 `"surfaces": ["conversation", "pane"]` 就能钉。两种数据源：

> 还有第三种面：`channel`——渲染在**模型渠道卡**上（设置 → 模型和路由），由 `modelProviders[].view` 点名。典型用途是托管一条登录流。见[模型渠道](model-providers.md)。

| 模式 | 数据从哪来 | 用在哪 |
|---|---|---|
| 事件模式（默认） | 本会话中该 `(插件, 视图, 实例)` 的**最新事件** | 「把对话流里的视图钉到工作区」。零新后端、零轮询，SSE 天然实时 |
| 渲染模式 | 宿主主动发 `$init`/`$refresh`，插件当场返回一帧 | 控制面板类视图——数据从来不来自对话流。**不写事件流**，不污染转录 |

从对话流视图角上的「钉住」按钮进来的是事件模式；从画布「添加窗口」菜单加进来的是渲染模式。

**外观差**：对话流里视图**无壳**——排版、行高、颜色与助手正文一致，只带一行极轻的来源标记（它是第三方内容，得说清楚是谁画的）。面板里保留外框，因为面板本来就是一个框。

## 自动刷新

```json
"refresh": { "intervalSec": 300, "signals": ["run", "events"] }
```

- `intervalSec` = 0（无周期）或 5..3600。视图可见时才跑。
- `signals` ⊆ `{tasks, plan, run, events}` 且 ≤4：对应事件到达时触发一次 `$refresh`（约 500ms 防抖）。

## 从 `cards` 迁移

声明式卡片（`cards` + 组件树 JSON + `{{path}}` 插值）已废弃。带 `cards` 的清单**仍能装载**，但那些卡片不再渲染，插件日志里会留一条废弃提示。

| 旧 | 新 |
|---|---|
| `cards: [{id, surfaces, spec: "cards/x.json"}]` | `views: [{id, surfaces, actions}]`——**没有 spec 路径**，DSL 在运行期产出 |
| `vantaloom.card(id, data, opts)` | `vantaloom.view(id, dsl, opts)` |
| `vantaloom.cardAction(id, fn)` | `vantaloom.viewAction(id, fn)` |
| `{{data.x}}` 插值 | 在 JS 里拼字符串 |
| `if` / `forEach` | JS 的 `if` / `for` |
| `props.bind` + 卡片本地 state | `[form sub:名字]` + `n:` 命名的输入 |
| `on.click.action` | `clk:名字` |
| `on.click.host` | `clk:$名字 arg:…` |

**原语映射**：`CardPanel`→`card`、`Row`→`row`、`Stack`→`col`、`Separator`→`hr`、`Collapsible`→`det`、`Tabs`→`tabs`+`tab`、`CardSectionTitle`→`h`、`Text`→`p`/`small`/`muted`、`Markdown`→`md`、`CodeBlock`→`code`、`MetricCard`→`stat`、`Badge`→`badge`、`Progress`→`progress`、`Table`→`table`+`tr`+`td`、`KeyValue`→`kv`、`Sparkline`/`BarChart`→`chart`、`Alert`→`note`、`EmptyState`→`empty`、`Button`→`btn`、`TextInput`→`input`、`TextArea`→`ta`、`Select`→`sel`、`Checkbox`→`chk`、`Image`→`img`、`Icon`→`icon`。

**三个没有对应物的**，直说：

- `Link` —— VTL v1 没有行内链接标签。用 `md` 块写 `[文本](url)`，或用 `[btn clk:$open-url arg:…]`。
- `WebView` —— **能力已移除**。VTL 全程不走 iframe。
- `HtmlView` —— **能力已移除**。它正是 VTL 要取代的东西。

历史会话里的旧卡片会被转成 VTL 只读渲染：控制流与插值照当时的数据求值，交互原语一律禁用态（历史快照里的按钮本来就按不动了），上面那两个已移除的原语渲染成一句说明。

## 为什么不做「插件塞任意 React / 任意 HTML」

静态导出没有安全的远程代码加载路径；无鉴权回环下任意前端代码 = 任意本地 API 调用 = 越过整个权限模型；而「原生外观」要求用的就是组件库本体——DSL 正好强制这一点。

上一版留了 `HtmlView` 作为出口，代价是一整套要反复论证的沙箱机制（CSP 封脚本、剥 meta refresh、无 same-origin、主题快照注入）。VTL 把这条出口关掉，换来的是**结构上无法执行任何东西**——没有需要论证的地方。
