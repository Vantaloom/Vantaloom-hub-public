---
title: 清单参考
slug: manifest
description: plugin.json 全字段与校验规则
category: 参考
order: 40
---

# 清单参考（`plugin.json`）

清单是插件的**唯一真源**：宿主不加载代码就能知道这个插件有哪些工具、哪些视图、要什么权限。它是不可信输入，所以每一项都有边界，任何一项不合法 = **拒绝安装**（不是警告，不是降级）。

## 完整示例

```json
{
  "id": "com.acme.weather",
  "version": "1.2.0",
  "name": "天气",
  "description": "在对话里插入实时天气视图",
  "author": "acme",
  "minHostVersion": "0.15.0",
  "runtime": "js",
  "entry": "index.js",
  "permissions": {
    "model": ["summary"],
    "network": ["wttr.in"],
    "api": [{ "method": "GET", "path": "/v1/agent/conversations/**" }],
    "emitEvents": true
  },
  "tools": [
    {
      "name": "weather_lookup",
      "description": "查询实时天气",
      "risk": "normal",
      "parametersSchema": {
        "type": "object",
        "properties": { "city": { "type": "string" } },
        "required": ["city"]
      }
    }
  ],
  "views": [
    {
      "id": "weather",
      "title": "天气",
      "surfaces": ["conversation", "pane"],
      "actions": ["refresh"],
      "refresh": { "intervalSec": 300, "signals": ["events"] }
    }
  ]
}
```

## 顶层字段

| 字段 | 必填 | 规则 |
|---|---|---|
| `id` | 是 | 反域名式小写标识，`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.…)*$`，≤128 字符。**同时是安装目录名**，所以按构造就是路径安全的 |
| `version` | 是 | 语义化版本（最多三段数字） |
| `name` | 是 | ≤200 字，非空 |
| `description` | 否 | ≤2000 字 |
| `author` | 否 | 自由文本 |
| `minHostVersion` | 否 | 语义化版本；宿主低于它会拒绝 |
| `configSchema` | 否 | 用户配置项声明（0.23.20 之后的版本）：`[{key, label, type?, default?, options?, min?, max?, required?, placeholder?, description?}]`，≤32 项。`key` 字母开头 ≤48（字母数字 `_` `.` `-`）且不重复；`type` ∈ `string`（缺省）/ `number` / `boolean` / `select` / `secret`；`options` 只用于且必须用于 `select`；`min` / `max` 只用于 `number`；`secret` 不能写 `default`。宿主据此校验配置写入、给 `vantaloom.config()` 补默认值、在读接口里给密钥打码。**写了它就必须同时写 `minHostVersion`** |
| `requires` | 否 | 能力级兼容声明（0.23.20 之后的版本）：宿主**能力名**数组，≤32 项，如 `["files", "canvasNodes.jobs"]`。宿主缺任何一项就拒装并**点名缺的是哪个**。能力名表见[能力现状](capabilities.md)；运行期探测用 `vantaloom.host.has()`。**写了它就必须同时写 `minHostVersion`**（更老的宿主不认识这个字段，有 `minHostVersion` 才会报成「版本不够」）|
| `runtime` | 是 | `js` ｜ `mcp` ｜ `sidecar-stdio` ｜ `sidecar-http` |
| `entry` | 除 `mcp` 外必填 | 净相对路径。`js` 指向 bundle 后的单文件 JS；边车指向随包分发的那个脚本（**必填是刻意的**：它保证脚本真的在包里，而不是清单指着用户磁盘上某个文件）。`mcp` 可省略 |
| `mcp` | `mcp` 必填 | 连接配置，见 [MCP 运行时](mcp.md)。**非 mcp 运行时携带它 = 拒装** |
| `sidecar` | 边车必填 | 启动配置，见下。**非边车运行时携带它 = 拒装** |
| `permissions` | 否 | 见 [权限模型](permissions.md) |
| `tools` | 否 | ≤64 项 |
| `views` | 否 | ≤64 项 |
| `canvasNodes` | 否 | ≤32 项，见下。**写了它就必须同时写 `minHostVersion` 并申请 `canvas`** |
| `modelProviders` | 否 | ≤8 项，见下。**写了它就必须同时写 `minHostVersion` 并申请 `modelProvider`** |
| `agentPresets` | 否 | 见 [预设与斜杠命令](agent-extensions.md) |
| `slashCommands` | 否 | 同上 |
| `contributes` | 否 | 上下文贡献（状态 / 规则）/ 工具尾注，见下 |
| `assets` | 否 | ⚠️ **惰性字段**：宿主既不分发资产也不再校验它，写了不会有任何效果。包内文件本来就随安装目录整树落地，插件自行读取即可。保留它只是为了让存量清单仍能解析；装载时会有一条日志明说它不做事 |
| `sharing` | 否 | 跨机共享声明，见下。**写了它就必须同时写 `minHostVersion`** |
| `events` | 否 | 订阅的宿主事件名（0.23.20 之后的版本，只限 `js`）：目前有 `run.started`、`run.finished`、`file.changed`、`config.changed`、`plugin.enabled`（载荷见 JS API 的 `vantaloom.on`）。每一项都要有 `vantaloom.on(name, …)`，并且 `permissions.hostEvents` 必须为 `true`。**写了它就必须同时写 `minHostVersion`** |
| `commands` | 否 | 界面命令（0.23.20 之后的版本，只限 `js`）：`[{id, title, icon?, keybinding?, menus?}]`，≤64 项。`id` 字母开头 ≤64（字母数字 `_` `.` `-`）且不重复；`title` 非空 ≤240 字节；`icon` 是 lucide 图标名；`keybinding` 写成 `Ctrl/Alt/Meta + KeyboardEvent.code`（如 `Ctrl+Alt+KeyU`，必须含 Ctrl、Alt 或 Meta）；`menus` ⊆ `palette` / `fileTree` / `message` / `composer`，不写 = 只进命令面板。每一项都要有 `vantaloom.command(id, …)`。不需要额外权限。**写了它就必须同时写 `minHostVersion`** |
| `statusItems` | 否 | 状态标（只限 `js`）：`[{id, title}]`，≤8 项。`id` 字母开头 ≤64（字母数字 `_` `.` `-`）且不重复；`title` 非空 ≤240 字节，是悬停时的默认说明。用 `vantaloom.status.set(id, …)` 显示。不需要额外权限。**写了它就必须同时写 `minHostVersion`** |
| `timers` | 否 | 后台定时（0.23.0，只限 `js`）：`[{id, everySec, title?}]`，≤4 项，`id` 小写字母开头 ≤32，`everySec` 60–86400。每一项都要有 `vantaloom.timer(id, …)`。**写了它就必须同时写 `minHostVersion`** |
| `panels` | 否 | 工程面板（0.23.10）：工程侧栏图标行里的一个按钮 + 一个 iframe 页面，逐工程启用。≤4 项，详见[工程面板与托管进程](panels.md)。**写了它就必须同时写 `minHostVersion`（至少 0.23.10）** |
| `botEvents` | 否 | 能发给 QQ 机器人的事件（0.23.0）：`[{name, title, description?}]`，≤16 项，`name` 字母开头 ≤48，`title` ≤40 字（主人选触发方式时看到的就是它）。**写了它就必须同时写 `minHostVersion`** |

**净相对路径**的含义：不能是绝对路径、不能带盘符、不能有 `..`。

## `sidecar`（边车运行时）

```jsonc
"sidecar": {
  "command": "node",           // 必填。裸命令名走 PATH；带分隔符的相对路径按插件目录解析
  "args": ["sidecar.mjs"],     // ≤32 项，每项 ≤1024 字符
  "cwd": "",                   // 相对**插件安装目录**，不许穿越；空 = 安装目录本身
  "env": {"MY_FLAG": "1"},     // ≤32 项静态键值；键名须是合法环境变量名
  "health": "/info"            // 仅 sidecar-http；默认 "/info"；净路径，无 query/通配
}
```

三条硬规则：

- **必须同时声明 `permissions.process: true`。** 边车的插件本体就是一个子进程，装载期硬校验。
- `env` **不许出现 `VANTALOOM_SIDECAR_` 前缀的键**。那是宿主注入的握手信息（插件 id、宿主版本、数据目录、端口文件、一次性 token），让插件自己填等于取消鉴权。
- `health` 只对 `sidecar-http` 有意义；`sidecar-stdio` 写了它 = 拒装（stdio 的健康探测就是进程存活本身，协议里没有 ping）。

宿主注入的环境变量（两种传输共有）：

| 变量 | 含义 |
|---|---|
| `VANTALOOM_SIDECAR_PLUGIN_ID` | 插件 id |
| `VANTALOOM_SIDECAR_HOST_VERSION` | 宿主版本 |
| `VANTALOOM_SIDECAR_DATA_DIR` | 这个插件私有的数据目录（随卸载一起清掉） |

### `sidecar-stdio` 的线

stdin/stdout 上的**换行分隔 JSON**。**stdout 是协议线，stderr 是日志线**——往 stdout 写非协议内容会被宿主记一条 warn 并忽略（这是真实世界里最常见的边车故障：某个库不打招呼就 `console.log` 了一句）。

```
宿主 → 子进程  {"id":1,"method":"initialize","params":{…}}
               {"id":2,"method":"invokeTool","params":{"tool":"…","args":{…},"conversationId":"…","runId":"…","callId":"…"}}
               {"id":3,"method":"invokeCanvasNode","params":{"node":"…","phase":"run|start|poll|cancel",
                                                             "params":{…},"inputs":[{"port","kind","mimeType","base64"}],
                                                             "job":"…","conversationId":"…","runId":"…","callId":"…"}}
               {"id":4,"method":"invokeModelProvider","params":{"provider":"…","phase":"availability|catalog",
                                                             "config":{…},"endpointUrl":"…","apiKey":"…"}}
               {"id":5,"method":"invokeView","params":{"view":"…","instance":"…","action":"$init","payload":{…}}}
               {"id":6,"method":"shutdown"}
子进程 → 宿主  {"id":1,"result":{…}} ｜ {"id":1,"error":{"message":"…"}}
               {"method":"log","params":{"level":"info","message":"…"}}   ← 通知，无 id
```

`initialize` 的结果必须是 `{"tools":["…"]}`；`invokeTool` 的结果必须是 `{"content":"…"}`（正文是交给模型的文本）。

声明了 `canvasNodes` / `modelProviders` / `views` 时，`initialize`（以及 `sidecar-http` 的健康探测）
的结果必须**同时**带上对应的数组：`{"tools":[…],"canvasNodes":[…],"modelProviders":[…],"views":[…]}`
——**清单声明了哪些，进程就要报哪些**，少报一个**装载期就失败**，而不是等用户在画布上点一个永远不
响应的节点、或者对着一块永远停在「正在向插件请求视图…」的渠道卡发呆。反过来不对称是刻意的：进程多
报几个清单没声明的名字不算错，那些名字压根不会被注册。

`invokeCanvasNode` 的四个阶段共用这一个方法（子进程侧就是一个 `switch`），应答按阶段分别是
`run`/`poll` 的产物、`start` 的作业句柄、`cancel` 的确认；应答解码开了 `DisallowUnknownFields`，
把 `outputs` 拼成 `output` 会响亮报错而不是静默丢产物。`invokeModelProvider` 同样一个方法承载两个
阶段（`availability` / `catalog`）。

**`invokeView` 是 0.16.63 新加的——视图不再是 js 运行时独有的面。** 它返回子进程画的那一帧：
`{"vtl":"[card tt:…]…[/card]", "title":"…", "instance":"…"}`（`title` / `instance` 可省，
`instance` 空 = 沿用本次调用的实例）。与 js 侧的差别只在方向：js 的处理函数调 `vantaloom.view()`
把帧推进事件通道，子进程没有那条反向通道，所以它用**返回值**交帧。`$init` / `$refresh` 两个约定动作
逐字同义。

⚠️ **stdio 的单行上限是 8MB**，一行装不下一张像样的图。**回图片的画布节点请用
`sidecar-http`**（32MB）。

### `sidecar-http` 的线

子进程自己在**回环**上起 HTTP 服务（端口交给内核分配），把真实端口写进 `VANTALOOM_SIDECAR_PORT_FILE`（先写 `.tmp` 再 rename——宿主正在轮询它），宿主经 `Authorization: Bearer $VANTALOOM_SIDECAR_TOKEN` 调用：

```
GET  <health>       → {"tools":[…],"canvasNodes":[…],"modelProviders":[…],"views":[…]}  ← 同时是就绪探测与周期健康探测
POST /invoke        → {"content":"…"}   ← 入参同 stdio 的 invokeTool params
POST /canvas-node   → 同 stdio 的 invokeCanvasNode（同一份载荷、同一份应答形状）
POST /model-provider → 同 stdio 的 invokeModelProvider（同一份载荷、同一份应答形状）
POST /view          → {"vtl":"…","title":"…","instance":"…"}   ← 入参同 stdio 的 invokeView params
```

**必须绑 127.0.0.1，必须校验 token。** 回环端口对本机任何进程（以及任何网页）都可达，一个不校验来源的本机 HTTP 服务等于把插件能力开放给整台机器。宿主只连回环——端口文件里出现非回环地址会被当场拒绝。

### 就绪、重启与放弃

`initialize` 应答（stdio）／端口文件 + 健康探测（http）必须落在**就绪窗口**内，否则算启动失败。子进程自报的工具集必须**覆盖清单声明的每一个工具**（`canvasNodes` / `modelProviders` / `views` 同一条规则），否则装载失败——清单是「有哪些」的唯一真源，运行时只负责「它们怎么行为」。

之后子进程异常退出 → 记退出码 → 指数退避 → 重启；**连续**失败超上限 → 停止重试，插件被打成错误态并写明原因（不会安静地不再工作）。健康跑满一段时间后连续计数归零。就绪窗口、退避、探测间隔、最大重启次数、健康重置期五个值都在工作台的**配置**面板里可调，逐插件可覆盖。

## `tools[]`

| 字段 | 必填 | 规则 |
|---|---|---|
| `name` | 是 | `^[a-z][a-z0-9_]*$`，≤64 字符。这是**模型看到的名字**，不加插件前缀 |
| `description` | 强烈建议 | 给模型读的。什么时候用、参数怎么填、失败什么样 |
| `parametersSchema` | 否 | 原始 JSON Schema 对象，与原生工具同形 |
| `risk` | 否 | `safe` ｜ `normal`（默认）｜ `risky`。**`dangerous` 不可声明** |

工具名在**启用时**做冲突校验：与原生工具重名、或与另一个已启用插件的工具重名 → 拒绝启用并明示。MCP 运行时的动态工具不受此限，它们会被命名空间化成 `<插件id>__<工具名>`。

## `views[]`

| 字段 | 必填 | 规则 |
|---|---|---|
| `id` | 是 | 小写 slug，≤48 字符（要塞进事件 id 的长度上限） |
| `title` | 否 | 视图标题 |
| `surfaces` | 是 | `conversation` / `pane` / `channel` 的非空子集（含义见下） |
| `actions` | 否 | 该视图允许的动作名，≤32 个。`clk:`/`sub:` 里的名字必须在这张表里，否则按钮禁用、服务端也拒绝派发。`$` 前缀保留给宿主动作 |
| `refresh` | 否 | `{intervalSec, signals}`：`intervalSec` = 0 或 5..3600；`signals` ⊆ `{tasks,plan,run,events}` 且 ≤4 |

三个 surface 的含义：

- `conversation` —— 渲染在对话流里。
- `pane` —— 可以被钉到工作区面板上。
- `channel` —— 渲染在**模型渠道卡**上（设置 → 模型和路由）。需要它的渠道在 `modelProviders[].view` 里点名这个视图。

**没有 `spec` 字段**——DSL 不再随包发布，而是插件在运行期产出：js 运行时调 `vantaloom.view()` 把帧推进事件通道，**0.16.63 起 sidecar 也能提供视图**，用 `invokeView` 的返回值交帧。

**声明了 `views` 就必须申请 `permissions.emitEvents`。** 装载期硬校验，缺了直接拒装并指名要加什么——因为视图帧的唯一下发通道就是事件管线，缺这项授权会导致每次渲染都被拒，而作者根本不知道该去哪儿加。

> 旧字段 `cards` 已废弃。带它的清单**仍能装载**（否则存量插件会集体拒装），但那些卡片不再渲染，插件日志里会留一条废弃提示。迁移见 [插件视图（VTL）](views.md)。

## `canvasNodes[]`（设计画布节点）

往**设计画布**的节点面板里加节点：声明输入/输出端口与参数表，宿主渲染节点卡与参数面板，用户点运行时把参数与上游产物交给你，产物回到画布上。

```jsonc
{
  "minHostVersion": "0.16.2",              // ⚠️ 带 canvasNodes 就必须写，见下
  "permissions": { "canvas": true },       // ⚠️ 必须申请，见下
  "canvasNodes": [
    {
      "id": "sdxl",
      "title": "扩散生图",
      "doc": "本机 SDXL，参数与 A1111 一致",
      "accent": "#7C5CFF",                 // 节点卡强调色，非法值忽略
      "longRunning": true,                 // 走 start/poll/cancel 三段式
      "inputs":  [{ "name": "ref", "kind": "image", "max": 4 }],
      "outputs": [{ "name": "out", "kind": "image" }],
      "params": [
        { "name": "prompt", "type": "string", "required": true, "label": "提示词" },
        { "name": "cfg", "type": "number", "min": 1, "max": 20, "step": 0.5, "default": 7 },
        { "name": "sampler", "type": "enum", "enum": ["euler", "dpmpp"] }
      ]
    }
  ]
}
```

| 字段 | 必填 | 规则 |
|---|---|---|
| `id` | 是 | 小写 slug，≤48 字符，插件内唯一 |
| `title` | 是 | ≤64 字 |
| `doc` | 否 | ≤800 字 |
| `accent` | 否 | `#RRGGBB`。非法值前端忽略回落默认，不会导致拒装 |
| `longRunning` | 否 | 真 = 三段式（见下）。默认假 = 一次调用出结果 |
| `inputs` / `outputs` | `outputs` **至少一个** | 各 ≤8 个。`name` 是小写标识符，`kind` ∈ `image` / `text` / `json`，输入口的 `max` 是入边上限（0 = 1 条，≤32），`required` 的输入口没连线就拒跑 |
| `params` | 否 | ≤32 个。`type` ∈ `string` / `number` / `boolean` / `json` / `enum`；`enum` 必须给非空 `enum[]`（≤64）；`number` 可给 `min`/`max`/`step`；`default` 会按同一把尺校验 |

**`number` 参数给了 `min` 与 `max` 就渲染成滑块**，否则是输入框。扩散模型的 CFG / 步数 / 去噪强度在全世界都是滑块，只给文本框等于把实现细节推给用户。

### 三条装载期硬校验

- **只有 `runtime: "js"` 与 `sidecar-stdio` / `sidecar-http` 能声明 `canvasNodes`。** MCP 协议只有工具这一个面——让它声明了却静默不注册，作者只会一直等一个永远不出现的节点。重型模型正适合走边车：常驻进程 + 健康探测 + 崩溃重启，正是「加载一次模型、之后一直服务」该走的路。
- **带 `canvasNodes` 就必须写 `minHostVersion`。** 不写的话，老版本运行时读到这份清单报的是「未知字段 canvasNodes」，用户完全无从下手；写了才会报出真正该报的「请先更新 Vantaloom」。
- **必须申请 `permissions.canvas`。** 没有这项授权节点根本不注册，用户在节点面板里一个都看不到——症状离病因很远。反过来，申请了 `canvas` 却一个节点都没声明同样拒装（那是一个什么也做不了的开关）。

清单声明与脚本注册是**双向 + 形态**三重对齐：声明了没注册、注册了没声明、以及 `longRunning` 与脚本注册的形态对不上，三种都是拒装。

### 长任务（`longRunning: true`）

长任务拆成三段：`start` 把活派出去并返回一个作业句柄，`poll` 问一句进度，`cancel` 收尾。**每一次进你插件的调用都必须在毫秒级返回，等待由宿主负责。**

这不是风格问题：JS 引擎是单线程的，一次调用独占你这个插件的实例锁，把二十分钟的采样整段写在处理函数里，会把这个插件的工具、视图、斜杠命令一起卡住二十分钟，而且它还会被单次调用的时间预算直接打断。所以真正在跑的东西住在插件外面——一个本机推理服务、一个边车子进程、或者一个远端任务队列。

处理函数的形状与运行/取消的语义见 [JS API](js-api.md)。

## `modelProviders[]`（模型渠道）

往**设置 → 模型和路由**里加一条渠道：插件回答「这台机器上能不能用」「有哪些模型」「每个模型的请求发到哪个地址、带什么头」，而**真正的 HTTP 请求与流式解析由宿主完成**。完整形态（两个阶段的返回、投影表、请求头优先级、sidecar 自己当上游）见[模型渠道](model-providers.md)。

```jsonc
{
  "minHostVersion": "0.16.61",                  // ⚠️ 带 modelProviders 就必须写，见下
  "permissions": { "modelProvider": true },     // ⚠️ 必须申请，见下
  "modelProviders": [
    {
      "id": "main",
      "title": "Acme 网关",
      "doc": "按模型自动分线：claude-* 走 Anthropic，gpt-* 走 Responses。",
      "needsEndpoint": true,                    // 卡上出现通用的「服务地址」输入框
      "view": "login",                          // 可选：渠道卡上挂一块自己的界面
      "config": [
        { "name": "token", "label": "访问令牌", "type": "string", "required": true, "secret": true }
      ],
      "seedModels": [
        { "id": "acme-claude", "displayName": "Acme Claude", "contextLength": 200,
          "projection": { "base": "anthropic", "path": "anthropic/messages" } }
      ]
    }
  ]
}
```

| 字段 | 必填 | 规则 |
|---|---|---|
| `id` | 是 | 小写字母/数字/连字符，≤48 字符，插件内唯一 |
| `title` | 是 | 渠道卡上的名字 |
| `doc` | 否 | 渠道卡上的一段说明 |
| `accent` | 否 | `#RRGGBB` 强调色。非法值前端忽略回落默认，不会导致拒装 |
| `needsEndpoint` / `needsApiKey` | 否 | 卡上出不出现通用的「服务地址」/「API Key」输入框。地址是你在 `catalog` 里现算出来的，就别让它出现 |
| `view` | 否 | 这条渠道要在自己的卡上渲染的视图 id。那个视图必须在本清单的 `views[]` 里，并且声明了 `channel` surface（两条都在装载期校验，报错会说清缺哪一条） |
| `config` | 否 | ≤16 项声明式配置字段，宿主渲染表单（见下表） |
| `seedModels` | 否 | ≤64 个种子模型，让渠道**一出现就有东西可看**。运行时目录回来之后按 id 合并，**同 id 以运行时为准**；只在种子里有的模型会保留。种子模型不会被自动勾选 |

`config[]` 的字段：

| 字段 | 必填 | 规则 |
|---|---|---|
| `name` | 是 | 键名。用户填的值经 `input.config` 原样交给你的 `catalog` / `availability` |
| `label` | 否 | 表单上的标签 |
| `type` | 是 | **只有** `string` / `boolean` / `enum`（`enum` 必须给非空 `enum[]`）。刻意不支持数字与 JSON——一条渠道的配置是「地址、令牌、账号、要不要开某个开关」，没有连续量 |
| `required` | 否 | 真 = 不填不让保存 |
| `default` / `doc` | 否 | 默认值 / 字段说明 |
| `secret` | 否 | 真 = 值**永远不回浏览器**（重开设置页时框是空的，占位符写「已设置（留空 = 不改）」）。⚠️ 但你在 `catalog` 里拿到的是**真值**——这是一次凭据授予，`modelProvider` 的授权卡上写着这件事 |

`seedModels[]` 与运行时 `catalog` 返回的模型同形：`id` / `displayName` / `contextLength`（单位 k）/ `available` / `note` / `projection`。`projection.base` **只能是** `anthropic` / `openai-v1` / `openai-responses` / `codex` 四个之一，`path` 相对服务地址、不以 `/` 开头、不含 `..`。**没有投影的模型跑不了**——它会留在列表里但一发消息就报错并让用户去重新拉取目录，这比静默走一条猜出来的线好得多。

### 三条装载期硬校验

- **只有 `runtime: "js"` 与 `sidecar-stdio` / `sidecar-http` 能声明 `modelProviders`。** 与 `canvasNodes` 同一条理由：MCP 协议只有工具这一个面，把渠道伪装成工具会让一份标准 MCP server 变成只有 Vantaloom 能用的东西。
- **带 `modelProviders` 就必须写 `minHostVersion`。** 不写的话，老版本运行时读到这份清单报的是「未知字段 modelProviders」，用户完全无从下手；写了才会报出真正该报的「请先更新 Vantaloom」。
- **必须申请 `permissions.modelProvider`。** 没有这项授权，你的渠道**一条都不会注册**，用户在模型和路由里什么都看不到——而症状发生在「面板里怎么没有」，是最难查的一类，所以它是装载期硬失败而不是静默跳过。反过来，申请了 `modelProvider` 却一条渠道都没声明同样拒装（那是一个什么也做不了的开关）。


## `contributes`（上下文贡献 / 工具尾注）

这是插件唯一能**不被调用也说话**的两条缝：往模型的上下文里放一段文本（状态或规则，以信送达），以及在别人的工具结果末尾追加一行。

```jsonc
{
  "contributes": {
    // 上下文贡献：脚本里必须有对应的 vantaloom.contextBlock(handler)
    // mode 缺省 "state"（会变的状态，提醒信）；长期规则写 "rule"（系统信，需 minHostVersion ≥ 0.23.9）
    "contextBlock": { "title": "LSP 诊断" },
    // 工具尾注：脚本里必须有对应的 vantaloom.toolNote(handler)
    "toolNote": { "tools": ["vantaloom_edit", "vantaloom_file"] }
  }
}
```

| 字段 | 必填 | 规则 |
|---|---|---|
| `contextBlock.title` | 否 | ≤40 字，也是那封信的标题；用在设置里的上下文预览与工作台的影响面上。留空取插件名 |
| `contextBlock.mode` | 否 | `"state"`（缺省）或 `"rule"`，决定以提醒信还是系统信送达，见 [JS API](js-api.md) 的 `vantaloom.contextBlock`。写了它要同时写 `minHostVersion: "0.23.9"` |
| `toolNote.tools` | **是** | 要挂在哪些工具后面，**逐个列出**，1..16 个、不得重复。**没有「全部工具」这个选项** |

**这两项没有对应的 `permissions` 开关，清单声明就是用户唯一的知情点**，所以对齐是**双向硬校验**：

- 脚本注册了却没在清单里声明 → **拒装**。否则就会有一个用户在安装界面上看不到、却一直在对模型说话的贡献。
- 清单声明了却没注册处理函数 → **拒装**。否则就是「装上了但功能没了」，最难排查的那一类。

**`toolNote.tools` 里写内联工具是没用的**（`vantaloom_plan`/`skill`/`memory`/`task`/`code`/`hook`/`mail`/`agent`/`subagent`/`search` 等）：它们到不了尾注挂载的那个汇合点。插件仍然能装上，但装载时会在插件日志里点名这些工具「声明了也永远不响」。覆盖范围与预算见 [能力边界](capabilities.md)。

回调的形状、以及**为什么绝不能按时间刷新**，见 [JS API](js-api.md) 与 [能力边界](capabilities.md)。

## `sharing`（跨机共享）

让**别的机器**能调用装在这台机器上的这个插件。算力、依赖、授权全都留在属主机器上；
来电机器只是发起调用。

```jsonc
"sharing": {
  "shareable": true,          // 允许被**已勾选**的其它机器调用
  "exports": ["tools"],       // 允许导出的贡献类型。本期只允许 "tools"
  "localOnly": ["files", "api"] // 纯描述性：哪些能力只在属主机器上有意义（喂给能力边界表）
}
```

| 字段 | 必填 | 规则 |
|---|---|---|
| `shareable` | 否 | 缺失或为假 = 这个插件不可共享，属主的「跨机」面板上**根本不给勾选项**（不是给一个点不动的勾选框） |
| `exports` | `shareable` 为真时必填 | **本期只允许 `["tools"]`**。写 `"views"` / `"serve"` / 其它值一律**拒装**，见下 |
| `localOnly` | 否 | ≤16 项，取值是权限名（`files`/`api`/`network`/`model`/`process`/`commands`/`hooks`/`serve`/`mail`/`emitEvents`/`storage`/`views`）。写别的值拒装——这张表会原样显示给用户看，拼错一个词就是一句错话 |

四条硬规则：

- **带 `sharing` 就必须写 `minHostVersion`。** 清单解析开着 `DisallowUnknownFields`，
  所以老运行时读到 `sharing` 报的是「未知字段 sharing」——用户看到这句话完全无从下手。
  有 `minHostVersion` 时宿主会先宽松预扫它，报出真正该报的「请先更新 Vantaloom」。
- **`exports: ["views"]` 拒装。** 跨机视图/事件回流**尚未交付**：反向通道整条不存在。
  声明一个不会发生的事情，比不声明更糟。
- **`exports: ["serve"]` 永远拒装。** 入站路由是属主机器的**本地信任面**（同机任何进程
  可调），跨机导出等于把这台机器的信任面接到别人机器上。这一条不会随版本放开。
- **`shareable: true` 却不写 `exports` 拒装。** 属主勾上之后对方一个工具都看不到，
  那是一个假的开关。

导出时宿主会把清单**裁剪**成副本交给消费侧：`entry` / `mcp` / `sidecar` 全部删掉
（里面直接就有你的命令行、URL 与凭据），`serve` / `views` / `cards` / `canvasNodes` /
`agentPresets` / `slashCommands` / `assets` 删掉（本期不导出），`runtime` 改写成
`remote`，`permissions` 挪到只读的展示位。
工具名不符合 `^[a-z][a-z0-9_]*$` 的（MCP 服务器报上来的名字常带大写/连字符）**不会
被静默丢掉**，而是逐条带原因出现在消费侧的可采用列表里。

属主侧的允许列表是**逐台勾选**的（工作台「跨机」面板），存在属主机器上、不随机器同步。
**刻意没有「我的全部机器」开关**：共享意味着别人的对话内容会流到你这台机器上，这个决定
必须逐台做一次；新机器上线不会自动继承任何共享。

消费侧采用一个远程插件时必须**显式确认一次「调用参数会离开本机」**——那是这套设计里
唯一新增的信息外流。消费侧**不**走权限授权流程：插件用的是属主的授权，让来电方去
「授予网络权限」对属主机器上的执行没有任何约束力，那会是一句谎话。

属主离线时调用**响亮失败并指名机器**，绝不排队、绝不重试兜底。

## `permissions`

```jsonc
{
  "model": ["summary"],                                  // 可调用的模型 ref，≤32
  "network": ["wttr.in", "*.example.com"],               // 出网主机白名单，≤64
  "api": [{ "method": "GET", "path": "/v1/usage/**" }],  // 本机 REST scope，≤32
  "serve": [{ "method": "POST", "path": "/send" }],      // 对外 HTTP 路由，≤32
  "files": [{ "scheme": "machine", "path": "D:/Projects/x", "write": false }], // machine 的 path 不能为空
  "emitEvents": true,                                    // 发会话事件与视图
  "canvas": false,                                       // 往设计画布加节点（声明了 canvasNodes 就必须要）
  "modelProvider": false,                                // 往「模型和路由」加渠道（声明了 modelProviders 就必须要）⚠️ 高危
  "commands": false,                                     // 每次执行都要过人工审批卡
  "hooks": false,                                        // 还需要 mail 授权才能生效
  "process": false,                                      // 启动本机子进程（MCP stdio）
  "notify": false,                                       // 通知：vantaloom.notify 弹应用内提示 / 系统通知，限频并记账本
  "hostEvents": false,                                   // 宿主事件：后台收到清单 events 里声明的宿主事件（运行起止、文件改动、自己的配置变更、插件启用），只带 id 与路径
  "managedProcesses": false                              // 托管进程：启动 / 管理长期进程（工程面板用）⚠️ 等同执行任意命令
}
```

逐项含义、执法点与硬禁区见 [权限模型](permissions.md)。

## 校验时机

| 时机 | 校验内容 |
|---|---|
| 安装 | 清单全量校验 + 包解压安全（拒绝 zip-slip、符号链接、超限条目） |
| 授权 | 逐项勾选，**可以只授一部分**；被摘掉的能力在调用点被拒。少数结构性组合不允许摘（见[权限模型](permissions.md)） |
| 启用/加载 | 用户必须已就**当前**这份申请做过一次授权决定；清单声明的每个工具必须有注册的 handler；注册的每个视图动作/斜杠命令/路由必须在清单里声明；**工具名 / 斜杠命令名 / 预设 id 三张全局命名空间的冲突检查**（撞到宿主内置或别的已启用插件 = 硬失败，带明确错误） |
| 更新 | 新版本若申请了用户**没见过**的权限 → 掉回 `installed` 等待重新授权；申请面没变的升级不打扰用户，也不会把用户摘掉的项补回来 |

**双向对齐**是这里最容易踩的：清单声明工具 → JS 里必须 `vantaloom.tool(同名, ...)`；JS 里 `vantaloom.viewAction(id, ...)` → 清单里必须有这个视图。反过来，**清单声明的视图没有 handler 是合法的**（纯展示）。

## 版本与更新语义

- 重装同一个 id = 更新记录（`Upsert`），保留用户配置。
- 用户上次看到的申请面若仍**覆盖**新清单的申请，上次的决定（含被摘掉的项）原样带过来，插件保持启用。
- 新清单申请了用户没见过的权限 → 掉回 `installed`，UI 提示重新授权。
- 内置系统插件例外：每次启动按清单**重钉**授权（首方信任），版本升级新增的权限自动生效。
