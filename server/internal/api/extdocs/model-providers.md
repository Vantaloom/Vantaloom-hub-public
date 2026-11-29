---
title: 模型渠道
slug: model-providers
description: 贡献一条模型渠道：插件决定走哪条线，Vantaloom 负责发请求与解析流式
category: 贡献面
order: 95
---

# 模型渠道

一个插件可以往**设置 → 模型和路由**里加一条渠道：它自己回答「这台机器上能不能用」
「有哪些模型」「每个模型的请求发到哪个地址、带什么头」，而**真正的 HTTP 请求与
流式解析由 Vantaloom 完成**。

这条分工不是折中。它换来的东西是整套的、而且自动跟着宿主升级：审批与用量统计、
输出上限、4xx 自愈（思考强度不被接受时自动降档、模型吃不下图片时自动剥图、上游
拒收思维链时自动剥字段）、prefill 改写、相邻同角色消息合并、诊断记录、代理与
TLS 指纹伪装——你一行代码都不写就全有了。Vantaloom 修一个流式解析 bug，你的渠道
同时受益。

代价只有一条，写在能力边界表里：**你不能发明新的线上格式**。你的渠道只能是现有
四条协议族（Anthropic Messages / OpenAI Chat Completions / OpenAI Responses /
Codex）的变体。

> 这个形状是从三条真实渠道里提炼出来的：它们**没有一条**自己实现流式，全都是
> 「按模型投影到现成的协议 + 一套身份头 + 一份目录」。

## 一、最小可用的一条渠道

```jsonc
// plugin.json
{
  "id": "com.acme.gateway",
  "version": "1.0.0",
  "name": "Acme 网关",
  "runtime": "js",
  "entry": "index.js",
  "minHostVersion": "0.16.61",          // 带 modelProviders 必填，见下
  "permissions": {
    "modelProvider": true,              // 声明了渠道就必须申请，见下
    "network": ["gateway.acme.com"]     // 你自己要发请求拉目录的话
  },
  "modelProviders": [{
    "id": "main",
    "title": "Acme 网关",
    "doc": "按模型自动分线：claude-* 走 Anthropic，gpt-* 走 Responses。",
    "needsEndpoint": true,              // 渠道卡上出现「服务地址」输入框
    "config": [
      { "name": "token", "label": "访问令牌", "type": "string", "required": true, "secret": true }
    ]
  }]
}
```

```js
// index.js
vantaloom.modelProvider("main", {
  // 必填：连上去 + 有哪些模型 + 每个模型走哪条线。
  async catalog(input, ctx) {
    const list = await vantaloom.fetch("https://gateway.acme.com/v1/models", {
      headers: { Authorization: `Bearer ${input.config.token}` },
    }).then((r) => r.json())

    return {
      // 渠道级：所有模型共用的端点、凭据、契约头。
      connection: {
        headers: { "X-Acme-Client": "vantaloom" },
        forceBearer: true,
        ttlSeconds: 600,
      },
      // 每个模型的投影：走哪条线、什么路径。
      models: list.models.map((m) => ({
        id: m.id,
        displayName: m.name,
        contextLength: m.contextWindow / 1000,
        projection: m.id.startsWith("claude")
          ? { base: "anthropic", path: "anthropic/messages" }
          : { base: "openai-responses", path: "responses" },
      })),
    }
  },
})
```

装上、授权、在渠道卡上填好令牌、点「拉取模型」——这条渠道就能在对话里选了。

## 二、两个阶段

你的渠道最多被问两个问题。**只有两个**，而且它们都必须**很快返回**。

### `catalog`（必填）

「连上去，告诉我有哪些模型、每个模型走哪条线。」

它同时回答两件事是刻意的：对那种要先在本机拉起一个伴随进程才知道地址的渠道，
「连上去」与「问它有什么模型」本来就是同一次握手。

返回：

```jsonc
{
  "connection": {
    "endpointUrl": "http://127.0.0.1:1234/v1",  // 省略 = 用用户在卡上填的
    "apiKey": "…",                               // 省略 = 用用户在卡上填的
    "headers": { "X-Acme-Client": "vantaloom" }, // 渠道契约头，见 §四
    "forceBearer": true,                         // 给 Anthropic 线补 Authorization: Bearer
    "systemPrefix": "…",                         // 强制塞到 system 最前，见 §五
    "disableResponsesWebSocket": true,           // 网关没有 WS 入口时给 true
    "ttlSeconds": 600                            // 这份连接的有效期（上限 900）
  },
  "models": [{
    "id": "acme-claude",
    "displayName": "Acme Claude",
    "contextLength": 200,          // 单位 k
    "vision": true,                // 能不能读图（省略 = 由宿主自动判定）
    "available": false,            // 这**一个**模型不可用
    "note": "上游未接入",           // available:false 时必须给：用户要知道为什么
    "projection": {
      "base": "anthropic",         // anthropic | openai-v1 | openai-responses | codex
      "path": "anthropic/messages",// 相对服务地址。省略 = 该协议的标准路径
      "headers": { "X-Line": "claude" },  // 这个模型专属的额外头
      "forceBearer": true,
      "systemPrefix": "…"
    }
  }]
}
```

**什么时候被调**：用户点「拉取模型」时；以及聊天时那份连接缓存过期了
（默认 5 分钟，你可以用 `ttlSeconds` 报更短的）。

⚠️ 所以它**可能落在一次聊天请求的热路径上**——你挂多久，用户就觉得模型慢多久。
要等本机进程起来就做**有界**等待（固定上限 + 轮询），不要无限期挂着。

### `availability`（可选）

「这台机器上能不能用？」不写 = 就是能用（纯网关型渠道通常不需要它）。

```jsonc
{
  "available": false,
  "reason": "没找到本机的 Acme 安装（~/.acme 不存在）",  // 不可用**必须**给
  "hint": "装完之后重新打开一次设置页",                  // 可选，下一步
  "hidden": false
}
```

**`hidden` 这个位由你来选，而不是由我们替你选**，因为两种场合适用的呈现完全不同：

| 情况 | `hidden` | 界面表现 |
|---|---|---|
| 这台机器压根不该有它（只支持 Windows、只支持有独显的机器） | `true` | 整张渠道卡不渲染 |
| 装一下 / 配一下就能用 | `false` | 卡片照常在，灰态 + 你的理由 + 你的下一步 |

**不可用不给理由是不行的**：你不给，Vantaloom 会替你写一句「插件没说明原因」——
那至少是句真话，但对用户毫无用处。一个说不出所以然的灰块，他既不知道该做什么，
也不知道该找谁。

它必须**便宜**，而且必须在渠道**还没配置**时也能回答（渠道卡要靠它决定怎么渲染）。
它不缓存——用户装完东西回来刷新一下就该看到变化。

## 三、投影表：模型 → 走哪条线

`projection.base` **只能是这四个**：

| `base` | 委托给 | 标准路径 |
|---|---|---|
| `anthropic` | Anthropic Messages | `messages` |
| `openai-v1` | OpenAI Chat Completions | `chat/completions` |
| `openai-responses` | OpenAI Responses | `responses` |
| `codex` | 同 Responses，但带 Codex 特有的头与体 | `responses` |

不接受 `nug`（它自己也是分发器，委托会绕圈）与 `image-*`（那不是聊天）。

`path` 是**相对服务地址**拼上去的：不能以 `/` 开头，不能含 `..`。

**没有投影的模型跑不了**。如果你的 `catalog` 给某个模型漏了 `projection`，或者
`base` 写错了，那个模型会留在列表里但一发消息就报错并让用户去重新拉取目录——
这比静默走一条猜出来的线要好得多。

## 四、请求头的优先级

```
认证头  →  用户的伪装设置（渠道高级配置）  →  你的渠道契约头（最后落，不许被盖）
```

**你的契约头赢。** 理由：网关的 router 按客户端身份头分线，那是渠道契约而不是
用户偏好——让高级配置里的一个 User-Agent 把它盖掉，渠道当场不可用而用户看到的
只是一个莫名其妙的 4xx。

这也意味着：用户在「渠道高级配置 → 请求头伪装」里设的东西，**对你声明的那几个
同名头不生效**。这是明确的设计，不是 bug。

模型级 `projection.headers` 覆盖渠道级 `connection.headers` 的同名键。

**头名与头值都不能含换行**（头名还不能含冒号）：那是请求头注入，清单校验与运行期
各拒一次。

## 五、系统提示前缀

`systemPrefix` 会被**强制塞到每一次请求的 system 最前面**。有的网关按契约要求
system 首块是某个固定前缀，不满足直接 400。

三条协议线都支持它（形状各自正确：Anthropic 是 system 块数组的第一块，Chat
Completions 是 `messages[0]`，Responses 是 `input[0]`）。

⚠️ **这件事会写在授权卡上告诉用户**：「插件还能在每次请求的系统提示最前面插入
一段固定文本，那会影响模型的行为」。它是渠道契约，但它同样是一次对模型说话的
机会，不能静默下发。

## 六、渠道卡与凭据

渠道卡是**声明式**的：你在 `config[]` 里声明字段，Vantaloom 渲染表单。

```jsonc
{ "name": "token", "label": "访问令牌", "type": "string", "required": true, "secret": true, "doc": "在控制台的「API 密钥」页生成" }
```

`type` 只有 **`string` / `boolean` / `enum`**（`enum` 必须给 `enum: [...]`）。
刻意不支持数字与 JSON：一条渠道的配置是「地址、令牌、账号、要不要开某个开关」，
没有连续量。

### 凭据

用户填的值**由 Vantaloom 保存**（和这条渠道的其他设置存在一起），每次调用你的
`catalog` / `availability` 时经 `input.config` 原样交给你。

- 标了 `secret: true` 的字段**永远不会回到浏览器**。用户重新打开设置页时那个框是空的，
  占位符写着「已设置（留空 = 不改）」。
- 你在 `catalog` 里拿到的是**真值**。
- **这是一次凭据授予**，所以它写在 `modelProvider` 权限的授权卡上：
  「你在这条渠道卡上填的令牌、账号等配置会**原样交给这个插件**」。

`needsEndpoint` / `needsApiKey` 控制卡上出不出现通用的「服务地址」/「API Key」
输入框——如果地址是你在 `catalog` 里现算出来的，就别让它出现。

### 种子目录

`seedModels[]` 让渠道**一出现就有东西可看**，而不是转圈。运行时目录回来之后按
id 合并，**同 id 以运行时为准**；只在种子里有的模型会保留（一次网络抖动不该让
用户勾选过的模型凭空消失）。

种子模型**不会被自动勾选**——勾选是「我要在对话里用它」的表态，那是用户的决定。

### 六之二、渠道卡里的交互界面

`config[]` 之外，渠道卡上还能挂**一块你完全说了算的界面**——一个 VTL 视图，住在渠道卡
上、声明式字段之前。典型用途是**托管一条登录流**（设备码 OAuth、账号绑定），那是
`config[]` 这张字段表表达不了的形态。

接法三步：

1. `views[]` 里声明一个视图，`surfaces` 含 **`channel`**；
2. `modelProviders[].view` 指向它的 id；
3. 在 sidecar 的 `invokeView`（或 js 的 `vantaloom.viewAction()`）里按 action 返回一帧 VTL。

`$init` / `$refresh` 与普通视图**逐字同义**。上面两条声明都在装载期校验：视图不在本清单
的 `views[]` 里、或者那个视图没声明 `channel` surface，都会拒装并说清缺的是哪一条。

**自动刷新在渠道卡上同样生效**（`views[].refresh.intervalSec`）。**设备码登录要靠它**把
「待授权 → 已登录」自己刷出来——没有它，用户在浏览器里授权完之后回到设置页，看到的还是
那串已经用掉的码。

⚠️ **渠道卡是一张窄卡。** 为工作区 pane 写的、假定自己有整行宽/整页高的视图别直接挂上来；
`surfaces` 里那个 `channel` 就是你在说「这一处我想过」。

⚠️ **代持了用户的账号令牌就要如实说。** `modelProvider` 的授权卡已经写明「你在这条渠道上
和模型说的每一句话都经过它」，但**代持一份账号令牌是它之外的另一件事**——请把它写进你自己
的 `description`：存在哪、什么时候刷新、退出登录会不会删掉。并且**端点不要做成可配的**：
端点可编辑 = 用户的账号令牌可以被送到任意主机去。

## 七、两条必须遵守的清单规则

1. **带 `modelProviders` 就必须写 `minHostVersion`。** 不写的话，老版本的
   Vantaloom 读到你的清单报的是「未知字段 modelProviders」——用户完全无从下手；
   写了才会报出真正该报的「这个插件需要运行时 ≥ x.y.z，请先更新」。
2. **声明了渠道就必须申请 `modelProvider` 权限。** 没有这项授权，你的渠道
   **一条都不会注册**，用户在模型和路由里什么都看不到，而症状发生在「面板里怎么
   没有」——最难查的一类。所以它是装载期硬失败，不是静默跳过。

## 八、sidecar 运行时

sidecar 的线上多一个方法，**方法名与 HTTP 路径同名**：

- stdio：`{"id":N,"method":"invokeModelProvider","params":{…}}`
- http：`POST /model-provider`

`params` 的形状：

```jsonc
{ "provider": "main", "phase": "catalog", "config": {…}, "endpointUrl": "…", "apiKey": "…",
  "conversationId": "", "runId": "", "callId": "" }
```

握手结果里要多报一个数组，否则装载期硬失败：

```jsonc
{ "tools": [...], "modelProviders": ["main"] }
```

（缺席这个字段的老 sidecar 完全不受影响——只要清单里没声明模型渠道，这项覆盖
校验一条都不查。）

### 八之二、让你的 sidecar **自己当上游**

上面那种用法里，`connection.endpointUrl` 指向真正的远端网关。它还可以指向**你自己
在本机起的那个服务**：

```jsonc
// catalog 阶段的返回
{
  "connection": {
    "endpointUrl": "http://127.0.0.1:38412/up",   // ← 你的 sidecar 自己
    "apiKey": "<你这次启动铸的一把随机 secret>",
    "ttlSeconds": 60,                              // 端口随进程重启而变，缓存要短
    "disableResponsesWebSocket": true
  },
  "models": [ { "id": "…", "projection": { "base": "anthropic", "path": "chat/messages" } } ]
}
```

Vantaloom 会用它现成的 streamer 把请求打到那个地址，由你转发到任何地方。于是**你不
需要任何额外能力点**就能做到：

- 按每次请求现算的头（会话粘性、签名）——在你的进程里它只是一个局部变量
- 私有的请求体协议（自家网关发明的字段、图片去重之类）
- 托管一条登录流（设备码 OAuth、令牌刷新）并自己持有凭据
- 让某个头**只出现在拉目录的请求上、绝不进聊天流**

⚠️ **两条必须做到的事**：

1. **校验来源。** 回环端口对本机任何进程（以及任何网页）都可达。不校验的话，你就
   把「代打模型请求」开放给了整台机器——而用户的网关额度记在他头上。做法就是上面那
   把 `connection.apiKey`：Vantaloom 会把它发在 `Authorization: Bearer` 上，你只认它，
   而且**每次进程启动重新铸、不写进任何文件**。
2. **如实告诉用户。** 这么做意味着这条渠道上每一次请求的完整内容（系统提示、全部
   历史消息、工具的参数与结果）都经过你的进程。`modelProvider` 权限的授权卡已经把
   这件事写死了（它是**高危**等级），你的插件描述里也该说清楚你拿这些内容做什么。

## 九、做不到的事

⚠️ 这张表约束的是 **Vantaloom 发给你的那一跳**。走「sidecar 自己当上游」（§八之二）
时，你和你真正的上游之间怎么说话不受这里任何一行约束。

| 能力 | 状态 | 为什么 / 改怎么做 |
|---|---|---|
| 自己实现流式 / 发明新的线上格式 | ⛔ 刻意不做 | 需要一整套流式回调契约、背压与取消传播，工作量与风险都大一个量级；而实际存在的渠道**没有一条需要它**。Vantaloom 发给你的那一跳只能是四条现有协议族的变体 |
| MCP 运行时提供渠道 | ⛔ 刻意不做 | MCP 协议只有工具这一个面。把渠道伪装成工具会让一份标准 MCP server 变成只有 Vantaloom 能用的东西 |
| 跨机共享渠道 | ⛔ 刻意不做 | 渠道的地址与凭据是属主机器上的东西；导出等于把属主的网关令牌接到别人机器上，而且用量记在属主头上 |
| 提供图片生成渠道 | ⛔ 本期不做 | 图片生成是另一条管线，投影模型对它不成立 |
| 改写请求体的任意字段 | ⛔（对 Vantaloom 那一跳） | 投影表里那几样之外改不了——任意改写等于绕过 4xx 自愈与输出上限。**要改就让 sidecar 自己当上游**，那时改的是你自己发出去的那份 |
| 按每次请求现算的头 | ⛔（声明式） / ✅（sidecar 当上游） | `headers` 是按 TTL 缓存的静态值，**刻意不做**「每次请求回调问一次插件」——那会把一次插件调用放进聊天热路径。需要它就走 §八之二 |

## 十、上限

| 项 | 上限 |
|---|---|
| 每插件渠道数 | 8 |
| 渠道 id | 48 字符（小写字母/数字/连字符） |
| `config[]` | 16 项 |
| `seedModels[]` | 64 项 |
| 投影 `path` | 200 字符，相对、不含 `..` |
| 投影 / 渠道 `headers` | 各 16 条，名 ≤64 / 值 ≤4096 字节 |
| `systemPrefix` | 8000 字节 |
| 连接缓存 TTL | 默认 300 秒，上限 900 秒 |
| 一次 `availability` / `catalog` 调用 | 45 秒（宿主侧护栏，你自己的运行时还有一层单次调用预算） |

## 十一、账本

每一次 `catalog` 都留一条记录（时间 / 插件 / 渠道 / 阶段 / 耗时 / 结果）。
**成功的 `availability` 不记**——渠道卡每次打开都会问一次，全记下来只会把这条轨
淹掉；失败的照记。

查询：`GET /v1/plugins/ledger`，种类 `modelProvider`。

## 十二、参考实现

两个第一方插件是公开的，形态互补，照着抄比干讲有用：

- **`plugins/nug-channel`** —— 声明式的那一半：一份 `config[]`、按模型投影到几条协议线、
  一套渠道契约头。
- **`plugins/codex-channel`** —— sidecar 的那一半：它同时演示了**自己当上游**（§八之二）
  与**渠道卡里的登录流**（§六之二），并且代持一份会自动刷新的账号令牌。
