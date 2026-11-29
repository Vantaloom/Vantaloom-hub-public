---
title: JS 运行时 API
slug: js-api
description: vantaloom 全局对象的完整参考，以及引擎的语法/语义约定
category: 参考
order: 60
---

# JS 运行时 API

插件代码里有且只有两个全局：`vantaloom`（宿主能力面）和 `console`（转进插件日志）。引擎（goja）本身**零 I/O**——没有 `fs`、没有 `net`、没有 `process`。插件能做的，就是下面列出来的这些，一条不多。

## 引擎约定（先看这三条）

**1. 宿主 API 同步返回。** `vantaloom.fetch(...)` 直接给你响应对象，不是 Promise。`async` handler 完全可用，`await` 同步值合法，但**调用返回时 Promise 必须已 settle**——返回一个未完成的 Promise 会报错。

**2. 没有事件循环。** 没有 `setTimeout`、`setInterval`、`queueMicrotask` 之外的任何调度。需要周期性工作就用视图的 `refresh.intervalSec`，或让用户/agent 触发。

**3. 没有模块系统。** 没有 `require`、没有 `import`。`entry` 是一个 bundle 后的单文件——需要依赖就用 esbuild 之类自己打包。

**语法面**：ES2017 级别。`async`/`class`/生成器/解构/模板字符串都可用；**可选链 `?.` 与空值合并 `??` 不可用**——写了会在加载时语法错误，插件直接进 `error` 态。保守起见，内置插件的写法是 ES5 风格的 `var`/`function` + 显式判空。

**实例模型**：每个插件一个长驻实例，模块级 `let cache = {}` 跨调用有效（贴近 Node 心智）。实例内调用**串行**（引擎单线程）。`disable`/`enable`/`reload` = 销毁重建，实例内状态随之清空。

## 注册（只能在脚本顶层调用）

下面六个注册函数**只能在加载阶段**（脚本顶层执行期间）调用。加载完成后再注册会抛错。重复注册同一个名字也会抛错。

### `vantaloom.tool(name, handler)`

注册一个清单里声明过的工具的行为。

```js
vantaloom.tool("weather_lookup", async (args) => {
  return `${args.city} 现在 21°C`;
});
```

- `handler(args)` 只收一个参数：模型给的参数对象（已 `JSON.parse`，无参数时是 `{}`）。
- 返回值 → 模型看到的工具结果：
  - 字符串 → 原样。
  - `{content: "..."}`（**只有这一个键时**）→ 取 `content`。
  - 其他对象 → 整体 JSON 序列化（结构化返回无损）。
  - `undefined`/`null` → 空字符串。
- 抛错 → 一条工具**错误**结果，模型能看到并据此调整。**不会炸掉 run。**

### `vantaloom.viewAction(viewId, handler)`

接卡面按钮动作。

```js
vantaloom.viewAction("weather", async (action, payload, ctx) => {
  if (action === "refresh" || action === "$init") {
    vantaloom.view("weather", renderVTL(await query(payload.city)), { instance: ctx.instance });
  }
});
```

- `handler(action, payload, ctx)`，`ctx = {instance, conversationId}`。渲染模式下**不能假设 `ctx.conversationId` 在场**（设置面/全局面板没有会话）。
- **返回值没有意义**——刷新视图一律经 `vantaloom.view()`，不经返回值。
- 抛错 → 动作端点错误，前端弹提示。

### `vantaloom.route(pattern, handler)`

注册一条清单 `permissions.serve` 里声明过的入站路由。`pattern` 形如 `"POST /send"`。见 [对外接口](serve.md)。

### `vantaloom.slashCommand(name, handler)`

注册一条清单 `slashCommands` 里声明过的斜杠命令。见 [预设与斜杠命令](agent-extensions.md)。

### `vantaloom.canvasNode(id, handler | {start, poll, cancel?})`

注册一个清单 `canvasNodes` 里声明过的**设计画布节点**的执行入口。见 [清单参考](manifest.md)。

```js
// 同步节点（清单里没写 longRunning）
vantaloom.canvasNode("cutout", (input, ctx) => {
  // input = {params, inputs[]}；inputs[i] = {port, kind, mimeType?, base64?, text?, json?}
  const src = input.inputs.find((v) => v.port === "src");
  return {
    outputs: [{ port: "out", kind: "image", mimeType: "image/png", base64: cutout(src.base64) }],
  };
});

// 长任务节点（清单里 "longRunning": true）
vantaloom.canvasNode("sdxl", {
  start: (input) => {
    const r = vantaloom.fetch("http://127.0.0.1:7860/queue", { method: "POST", body: JSON.stringify(input.params) });
    return { job: JSON.parse(r.body).id };          // 必须回一个作业句柄
  },
  poll: (job) => {
    const s = JSON.parse(vantaloom.fetch(`http://127.0.0.1:7860/job/${job}`).body);
    if (!s.done) return { status: "running", progress: s.step / s.total, note: `正在采样 ${s.step}/${s.total}` };
    return { status: "done", outputs: [{ port: "out", kind: "image", mimeType: "image/png", base64: s.image }] };
  },
  cancel: (job) => { vantaloom.fetch(`http://127.0.0.1:7860/job/${job}/cancel`, { method: "POST" }) },
});
```

**每一次调用都必须在毫秒级返回，等待由宿主负责。** 引擎是单线程的，一次调用独占你这个插件的实例锁——把二十分钟的采样整段写在处理函数里，会把这个插件的工具、视图、斜杠命令一起卡住二十分钟，而且它还会被单次调用的时间预算打断。所以真正在跑的东西住在插件外面（本机推理服务、边车子进程、远端队列），`start` 派活、`poll` 问进度。这与 serve 路由那条规矩同源：handler 只负责回答，等待归宿主。

几条具体的：

- **图片进出都是 base64，你不碰画布的文件。** 输入里的图已经由宿主从画布资产库解好；输出的字节由宿主替你落盘，画布文档里只留一个资产 id。这也是为什么这条能力不需要 `files` 或 `api` 授权。
- **产物的 `port` 必须是清单声明过的输出口**，`kind` 必须与声明一致；写了没声明的口 = 响亮失败（不会被静默丢掉）。
- **图片输出只接受图片 mime**（png/jpeg/webp/gif/svg/avif/bmp）。蒙版、张量、权重这类东西请走 `json` / `text` 输出口，或者插件自己存——让任意 mime 落进画布资产库等于开了个任意文件托管。
- `text` 输出 ≤64KB、`json` 输出 ≤256KB（它们内联在运行快照里，而前端在轮询它）。
- `poll` 的 `progress` 是 0..1，**拿不到就别给**——一个编出来的进度条比没有进度条更糟。`note` 是一行人话（「正在采样 12/30」），会显示在节点上。
- `cancel` 是**可选**的，且它拿到的是一个全新的调用环境（不是那个已经被取消的）——否则你在第一行就会被中断，显存永远没人释放。
- 参数在到你手上之前已经按清单的 `params` 校验并补齐默认值：必填缺失、超出 min/max、不在 `enum` 里、以及**拼错的参数名**，都在这之前就被拒了。
- **`required: true` 的输入口没连上，整个运行在调用你之前就被拒**（错误里点名是哪个口）——你不会收到一个悄悄缺席的字段。⚠️ 但要小心 `json` 输入口：画布上**没有任何原生节点产出 JSON**（只有图片与便签），一个 `required` 的 `json` 口只能由另一个插件节点的 `json` 输出口喂，否则这个节点在画布上永远跑不起来。
- 用户可以取消，宿主也可能因为内存里同时保留的运行数超限而挤掉一次运行——那时它会被取消，节点上显示「运行已丢失」。所以 `start` 派出去的活最好自己也有超时。

### `vantaloom.on(name, handler)`

订阅一个宿主事件（0.23.20 之后的版本）。只能在脚本顶层调用；事件名必须在清单 `events` 里声明，并需要 `hostEvents` 权限。

| 事件 | 载荷 | 什么时候发 |
|---|---|---|
| `run.started` | `{ conversationId, runId }` | 一个会话开始一轮运行（含子代理会话） |
| `run.finished` | `{ conversationId, runId }` | 一轮运行结束，会话回到空闲（成功、失败、被停止都算） |
| `file.changed` | `{ conversationId, runId, tool, files: [{ path, machineId, kind }], truncated }` | agent 的一次工具调用改了文件（编辑、写入、shell 等记进改动账本的）。每次调用一条，最多 100 个文件，超出时 `truncated` 为 `true` |
| `config.changed` | `{ pluginId, keys }` | **你自己**的配置被用户改了（只发给被改的插件），在按新配置重载后的实例上触发；`keys` 是取值变了的键名 |
| `plugin.enabled` | `{ pluginId }` | 用户启用了某个插件（包括你自己刚被启用）；宿主启动时恢复已启用的插件不算 |

```js
vantaloom.on("run.finished", async (ev) => {
  await vantaloom.storage.set("lastRun", ev.conversationId);
});
```

- 事件**只带 id 与路径**，不带对话正文、文件内容和配置值。要读内容得另外申请 `api` / `files` 权限。
- `file.changed` 不覆盖用户在文件面板里手改的、以及插件经 API 改的文件。
- `file.changed`、`config.changed`、`plugin.enabled` 需要更新的宿主（0.23.20 之后、包含界面命令的版本）；旧宿主装载时会因不认识事件名而拒装，所以把 `minHostVersion` 写到对应版本。
- 派发是异步的，不会拖慢会话。每个插件一条 64 个事件的队列，按到达顺序逐个处理；处理不过来时**新事件被丢弃**，丢弃次数写进插件日志。别把它当成可靠的账本。
- 每次处理有 10 秒预算，并记入调用账本（种类 `hostEvent`）。
- 插件停用、重载期间的事件不会补发。
- 特性探测：`vantaloom.host.has("hostEvents")`。

### `vantaloom.command(id, handler)`

注册一条界面命令（0.23.20 之后的版本）。只能在脚本顶层调用；`id` 必须在清单 `commands[]` 里声明（双向对齐：声明了没注册、注册了没声明都拒装）。用户从命令面板、快捷键或声明的右键菜单执行它，`handler(context)` 的返回值 `{ message? }` 会以提示显示给用户（最多 8192 字节）。

| `context` 字段 | 说明 |
|---|---|
| `source` | `palette` / `keybinding` / `fileTree` / `message` / `composer` |
| `path` | 文件菜单里点的文件路径（≤8192 字节） |
| `text` | 消息正文或输入框里的文字（≤64 KiB） |
| `conversationId` / `projectId` / `messageId` | 用户当时所在的位置，**只作展示参考** |

```js
vantaloom.command("greet", (ctx) => {
  const cfg = vantaloom.config();
  return { message: `${cfg.greeting} · ${ctx.source}` };
});
```

- `context` 里的 id 来自界面，**不会**变成访问那个会话或工程的授权；要读写内容仍要走 `api` / `files` 等权限。
- 命令只在用户主动触发时运行，记入调用账本（种类 `uiCommand`，发起方 `user`）；它和工具调用共用实例锁与单次预算。
- 宿主自己的快捷键优先；两个插件声明了同一个快捷键时，快捷键对两者都不生效（命令面板里仍可执行）。焦点在输入框里、有弹窗打开或输入法组字时，快捷键不触发，不会吞掉你的输入。
- 插件停用后命令立即从面板和菜单消失，调用返回「插件命令不可用」。
- 特性探测：`vantaloom.host.has("uiCommands")`。

### `vantaloom.timer(id, handler)`

后台定时（0.23.0）：宿主按清单 `timers[]` 里这个 id 的 `everySec`（≥60）定期调 `handler()`，从插件启用那一刻起、停用 / 重载 / 卸载就停。**必须在清单里声明**（双向对齐：声明了没注册、注册了没声明都拒装）——这是用户在安装界面上看得见「这个插件会在后台自己跑」的唯一地方。它和工具调用共用实例锁与单次预算，所以要快：做一次 `fetch`、比一比、该发事件就发，别在里面等。失败记进插件日志（连着失败只记第 1、5、20… 次），下一轮照常。典型用法见下面的 `vantaloom.botEvent`。

### `vantaloom.botEvent(name, data)`

给 QQ 机器人发一个事件（0.23.0）。`name` 必须在清单 `botEvents[]` 里声明过；`data` 是一段字符串（就是正文），或 `{text, ...}`（`text` 是正文，其余字段——也可以放在 `data:{…}` 里——都转成字符串）。事件本身什么都不做：只有主人把某个机器人定时任务的触发方式设成「这个事件」，事件来了才在主人选的聊天里跑那份脚本，正文是脚本变量 `{{事件}}`、字段是 `{{事件.字段名}}`。所以它不需要权限；每个插件每小时最多 30 个，正文 ≤2000 字。**正文最好就是一段能直接发到群里的话**，并且不带网址（QQ 消息里有没报备的网址整条发不出去）。

```js
vantaloom.timer("poll", () => {
  const latest = JSON.parse(vantaloom.fetch("https://example.com/api/latest").body)
  const seen = vantaloom.storage.get("seen")
  vantaloom.storage.set("seen", latest.id)
  if (seen && seen !== latest.id) vantaloom.botEvent("update", { text: "有新动静：" + latest.title, head: latest.title })
})
```

第一次跑时只记下现状、不发（否则一启用就把旧闻当新闻播一遍）。

### `vantaloom.contextBlock(handler)`

注册**上下文贡献**：把一段文本送到 agent 面前，作为它在这个会话里的参考状态或要遵守的规则。清单必须声明 `contributes.contextBlock`（[清单参考](manifest.md)）。

怎么送到模型面前（Vantaloom 0.19 起上下文统一以「信」送达，0.23.9 起由清单的 `contributes.contextBlock.mode` 决定送哪一种）：

| `mode` | 适合 | 送达方式 |
|---|---|---|
| `"state"`（缺省） | 会变的状态：诊断表、当前目标服务器、正在跟踪的任务 | **提醒信**：第一次出现与内容变化时投一封；没变也按退避节奏定期重申；插件停用时告诉模型「已不再适用」。提醒信默认只给模型看**标题 + 正文前两行**，正文要它自己点开读——所以**最要紧的一句放第一行** |
| `"rule"` | 长期有效的行为规则：守则、约定、风格要求 | **系统信、完整送达**，系统提示词重建时并进系统提示词，整个会话持续有效；内容变了再送一次；停用时告诉模型「已不再适用」。分量比 `state` 重，只给真的是规则的内容用 |

**不是每一轮都重新贴一遍**：内容没变就不再发（`state` 只按退避节奏重申），所以 handler 返回的东西变一次，模型就收到一封信——这正是它必须幂等的原因。用 `rule` 的插件要在清单里写 `minHostVersion: "0.23.9"`（旧宿主不认这个字段，会提示用户先更新）。

```js
vantaloom.contextBlock((req) => {
  // req = {conversationId, reason}；reason 是 "run-start" | "tool"
  if (!diagnostics.length) return "";           // 空串 = 这一轮不注入
  return diagnostics.map((d) => `${d.file}:${d.line} ${d.message}`).join("\n");
});
```

- **返回值必须是字符串**（或解析成字符串的 Promise）。返回对象会 loud 报错——这段文本一字不差地进模型的上下文，塞一坨 JSON 进去只会让模型去猜它是什么。
- `handler` **不在模型调用的路径上被调**。宿主缓存你上一次的返回值，重算发生在**轮外**：一轮开始时、以及编辑/文件/命令类工具跑完之后。所以刚启用时通常**下一轮**才看得到内容。
- **handler 必须幂等**：同样的状态返回**同样的字符串**。塞时间戳/随机 id/耗时统计 = 每轮内容都不同 = 每轮给模型投一封信、`rule` 模式还会让系统提示词反复重建（原因见 [能力边界](capabilities.md)「为什么不能按时间刷新」）。
- 抛错 / 超时（默认 10 秒）→ 记一条插件日志，并**沿用上一次成功的内容**（突然闭嘴本身就是一次上下文变化）。
- `req` 里**只有** `conversationId` 与 `reason`：这是一次「把你自己的状态渲染出来」的回调，不是一条读取会话内容的通道。

### `vantaloom.toolNote(handler)`

注册**工具尾注**：在别的工具的结果末尾追加一行。清单必须声明 `contributes.toolNote` 并逐个列出要挂在哪些工具后面。

```js
vantaloom.toolNote((req) => {
  // req = {conversationId, runId, tool, paths, ok}
  if (!req.ok) return "";
  const n = countDiagnostics(req.paths);
  return n ? `刚改的文件有 ${n} 条诊断，完整列表见「LSP 诊断」那封信。` : "";
});
```

- **同步**调用：工具刚跑完，尾注跟着那条结果一起发给模型，所以它直接加在那次工具调用的耗时上（默认 3 秒预算）。
- 返回值同样**只接受字符串**；空串 = 不追加。
- `req.paths` 是这次调用碰到的本机路径。**没有调用参数、没有结果正文**——给了正文就等于把每一次读文件的内容都送给插件。
- ⚠️ **尾注会随工具结果永久落盘**（上下文贡献不会）。所以它有单条 512 字节、每次运行 40 条的硬顶，超出响亮截断/停止追加。**会自我替换的内容（诊断全表这类）请走 `contextBlock`，尾注只放一行指针。**
- 覆盖范围只有走常规工具结果汇合点的那些工具，见 [能力边界](capabilities.md)。

## 网络

### `vantaloom.fetch(url, opts?)` → `{status, headers, body}`

```js
const res = vantaloom.fetch("https://wttr.in/beijing?format=j1", {
  method: "GET",
  headers: { "User-Agent": "vantaloom-plugin" },
  body: "",
});
```

- `opts`：`{method?, headers?, body?}`。`method` 省略时有 body 就是 POST，否则 GET。
- 主机必须在授予的 `network` 白名单内，否则抛可 `catch` 的错误。
- 响应体 >32MB → 报错（**不静默截断**）。上限可在插件工作台的配置面板按机器/按插件调整。
- 走宿主既有的出网栈（含代理与 TLS 指纹伪装）。

## 本机 REST

### `vantaloom.api(path, opts?)` → `{status, ok, text, json?}`

进程内直调本机 API，零 TCP、零凭据。

```js
const res = vantaloom.api("/v1/agent/conversations/" + id + "/tasks");
if (res.ok) {
  const tasks = res.json.tasks;
}

vantaloom.api("/v1/docformats/read", {
  method: "POST",
  body: { path: "D:/doc.docx", metaOnly: true },
});
```

- `opts`：`{method?, query?, body?}`。`query` 是对象（值转字符串），与 `path` 自带的 `?query` 合并、`opts.query` 优先。`body` 是任意值，自动 JSON 序列化。
- 返回 `json` 字段只在响应体可解析为 JSON 时存在。
- 授权按 `method + path`（不含 query）。硬禁区 `/v1/plugins`、`/v1/hub`、`/v1/plugin-serve` 无视授权一律拒绝。
- 请求体 ≤8MB，响应体 >32MB 报错，单次 60 秒超时（三者均可在配置面板调整）——**不要调流式端点**。
- 宿主会自动注入当前调用的会话身份头，插件面无法设置或伪造。

#### 宿主替你内化好的能力（拿 `api` scope 就能用）

这些端点**不是为某个插件特制的**，任何插件申请到对应 scope 都能调。它们的共同点是
「重活在宿主、插件只写薄壳」——引擎的生命周期与运行时同寿，不随插件停用被杀。

| 能力 | 端点 | 拿它做什么 |
|---|---|---|
| 办公文档读写 | `POST /v1/docformats/{read,edit,create,validate}` | docx / xlsx / pptx / pdf 与旧格式 .xls/.doc，读出 LLM 友好的 Markdown；编辑整批原子、落盘自动校验、记进会话账本**可回退** |
| 语言服务（LSP） | `POST /v1/lsp/{diagnostics,definition,typeDefinition,implementation,references,hover,symbols,warm}`、`GET /v1/lsp/servers`、`GET|PUT /v1/lsp/config`、`POST /v1/lsp/restart` | 拿编译器级语义而不是文本搜索。**用户自己装的语言服务器**，宿主不下载任何东西；返回里 `status` 把「真的干净」「还没算完」「没装」「装了起不来」分得清清楚楚，**别把它们压成一个空数组** |
| 改本机不敏感设置 | `GET /v1/agent-settings`、`GET /v1/agent-settings/{key}`、`POST /v1/agent-settings/set` | 字段级白名单，**默认拒绝**：权限模式、审批安全阀、渠道凭据、插件授权、Hub 账号、路径这些一律改不动，未知字段响亮报错而不是静默忽略。列表端点同时返回被硬排除的项与「用户该去哪儿改」，照实转述即可 |

```js
// 例：编辑完一个文件后看看有没有改坏
const res = vantaloom.api("/v1/lsp/diagnostics", {
  method: "POST",
  body: { path: "src/main.go" },
});
// status === "no-report" 不等于没问题——它是「窗口内服务器还没推过来」。
```

## 模型

### `vantaloom.model.complete(promptOrOptions)` → `string`

```js
const text = vantaloom.model.complete("用一句话概括：" + input);

const text2 = vantaloom.model.complete({
  modelRef: "summary",
  system: "你是一个翻译器，只输出译文。",
  messages: [{ role: "user", content: input }],
  effort: "low",
});
```

- 参数是字符串（当作 `prompt`）或选项对象 `{modelRef?, system?, prompt?, messages?, effort?}`。`messages` 与 `prompt` 同时存在时 `messages` 胜出。
- `modelRef` 必须在授予集内；省略 = 授予集第一个。
- **非流式**，返回完整文本。用量计入用量统计。

## 私有存储

### `vantaloom.storage.get(key)` / `.set(key, value)` / `.delete(key)` / `.keys()`

```js
vantaloom.storage.set("lastCity", { name: "beijing", at: 1 });
const last = vantaloom.storage.get("lastCity");  // 对象，或 null（不存在）
const all = vantaloom.storage.keys();            // string[]
```

- **恒可用，不需要授权**（按构造就是插件私有）。
- 值必须可 JSON 序列化；`undefined`、函数会被拒绝。
- 落盘在 `<dataDir>/plugin-data/<插件id>/`，原子写。
- 卸载插件会清掉它（开发者模式的源码目录不受影响）。

### `vantaloom.secrets.get(key)` / `.set(key, value)` / `.delete(key)`

```js
vantaloom.secrets.set("token", "sk-...");
const token = vantaloom.secrets.get("token");   // 字符串，或 null（不存在）
vantaloom.secrets.delete("token");
```

- 放令牌、密码这类东西用它，不要放进 `storage`。**不需要授权**，按构造只有插件自己能读。
- 值只能是字符串，≤16 KB；键名 ≤128 字节；每个插件最多 64 个。
- 在本机加密落盘（`<dataDir>/plugin-secrets/`），不进日志、调用账本只记键名，不随导出、跨机共享带走；换一台机器要重新设置。
- 卸载插件时立即删除（不进回收站）。

## 通知与状态标

### `vantaloom.notify({level?, title, body?, conversationId?})`

```js
vantaloom.notify({ level: "success", title: "同步完成", body: "更新了 3 个文件" });
```

- 需要 `permissions.notify`。`level` 是 `info`（默认）/ `success` / `warning` / `error`；`title` 非空 ≤120 字，`body` ≤1000 字。
- 应用里弹一条提示（标明来自哪个插件）；窗口不在前台时按用户的通知设置弹系统通知，带 `conversationId` 时点击打开那个会话。
- 限频：每个插件连发 5 条后每 12 秒 1 条，超出抛错。每条都记进调用账本（只记级别与标题）。

### `vantaloom.status.set(id, {text, tooltip?, tone?})` / `vantaloom.status.clear(id)`

```js
vantaloom.status.set("sync", { text: "3 待同步", tone: "warning", tooltip: "点同步命令上传" });
vantaloom.status.clear("sync");
```

- `id` 必须在清单 `statusItems` 里声明。显示在桌面顶栏的状态区，悬停看 `tooltip`（不写时显示清单里的 `title`）。
- `text` 非空 ≤40 字；`tone` 是 `neutral` / `info` / `success` / `warning` / `error`。
- 不需要授权。状态只在内存里：插件停用、卸载或宿主重启后都会消失，需要的话在启动时重新 set。

## 文件

需要 `files` 权限。地址是 **`{scheme, path}` 两个字段**，与授权行上写的逐字一致——
刻意不收 `"machine://local/D:/x"` 这种 URI 串（收了就得在插件系统里再抄一份 scheme
解析器，那份拷贝迟早会漂）。传裸字符串会 loud 报错并指路。

三个方法都**需要属主会话**（工作区根与文件锁都是会话的属性），恒指本机。

### `vantaloom.files.read(ref)` → `{path, content, size, sha256}`

```js
const f = vantaloom.files.read({ scheme: "draft", path: "notes/a.md" });
console.log(f.content.length, f.sha256);
```

只读 UTF-8 文本；二进制、超过读取上限（默认 16MB）都是 loud 报错，**不静默截断**——
半截文件比没有文件更坏，你会把它当完整内容然后写回去。

### `vantaloom.files.write(ref, content, opts?)` → `{path, mutationId, created, bytes}`

```js
const r = vantaloom.files.write({ scheme: "draft", path: "notes/b.md" }, "新内容", { mode: "append" });
```

`opts.mode` ∈ `create`（已存在则失败）/ `overwrite`（默认）/ `append`。

写走的是 agent 自己的编辑路径，所以你会免费拿到：diff、改前快照、**可回退**、以及在
插件影响面里按你的插件 id 查得到的一条记录。`mutationId` 为空 = 内容与原文完全一致，
宿主没有产生改动（不是失败）。

### `vantaloom.files.list(ref)` → `{path, entries, truncated}`

`entries` 是 `{name, path, isDir, size}`。被文件锁挡住的条目**不出现在列表里**。

## 命令

需要 `commands` 权限。

### `vantaloom.commands.run(commandOrOptions)` → `{exitCode, output, truncated, durationMs, timedOut, gate}`

```js
const r = vantaloom.commands.run({ command: "npm test", cwd: "packages/ui", timeoutMs: 60000 });
if (r.gate === "rejected") {
  // 用户在审批卡上拒绝了。这**不是**命令写错了——不要重试。
}
```

参数也可以直接是命令字符串。同步阻塞直到命令结束或撞到预算。

调用**可能**停在一张人工审批卡上等用户点头——但**不是每次都会**：免批的阈值是
`risky`，`ls` 与 `npm run build` 都直接跑。`gate` 告诉你这次实际走的是哪道门：

| `gate` | 含义 |
|---|---|
| `none` | 未触发审查门（只读安全命令），直接跑了 |
| `human` | 弹了审批卡，用户批准后跑的 |
| `rejected` | 用户拒绝了 |
| `blocklist` | 命中用户的「禁止命令」清单，直接拒（不经审批）|
| `hardRefuse` | 系统级破坏性命令，硬拒 |

后三种的 `exitCode` 是 `-1`、`output` 是一行说明。**把它们与「命令跑了但失败」分开处理**：
用户的拒绝不是一个可以重试的错误，**也没有申诉通道**（这条路上没有 AI 判官，所以也没有
可以复议的对象；入参里没有 `justification` 这样的字段）。

超过频率上限（默认每分钟 20 条）**抛异常**，不是回一个 `gate`——那是「你还没被审」，
与「你被拒了」是两件事。输出超上限则是**截断并置 `truncated`**：命令已经跑完了，
副作用已经发生，这时候报错只会让你以为没跑过然后再跑一次。

它没有后台形态：一条能脱离调用继续跑的命令，其审批语义（谁收尾、谁停止）要另外设计。

## 自动化 Hook

需要 `hooks` **和** `mail`（投信）两项权限（唤醒一个会话与往它投一封信是同一件事）。

### `vantaloom.hooks.register(decl)` → `{pluginId, engineId, targetConversation, ...}`

```js
vantaloom.hooks.register({
  id: "nightly",
  name: "夜间复查",
  trigger: { source: "timer", cron: "0 3 * * *" },
  action: { type: "resume_conversation", prompt: "看一下昨晚的构建结果" },
});
```

同一个 `id` 再登记一次 = 原地替换。触发器限 `timer`（`delaySec` **或** `cron`）/
`file`（`path` + `event`）/ `webhook`（`token` ≥16 字符）；动作**只有**
`resume_conversation`（`run_command` 与 `shell_poll` 一律拒——那是无人值守的任意命令
执行）。`action.conversationId` 留空 = 登记时所在的那个会话，而且**必须**落在你已获授权
的 `mail` 目标里。

可选字段：`name`（≤100 字）、`once`、`maxFires`、**`disabled`**。
⚠️ 是 `disabled` 不是 `enabled`——用否定形是刻意的：JSON 里最常见的写法是这个字段
根本不写，而 `enabled` 的零值 `false` 会造成「登记成功但一次都不响」。

⚠️ `file` 触发器**没有可调的轮询间隔**：它跟着引擎自己的心跳（约 30 秒）。
`intervalSec` 只对 `timer` 有意义。

登记是**纯内存**的：停用 / 重载 / 卸载 / 撤销授权，下一次 reconcile（≤30 秒）就全没了。
所以在脚本顶层登记是最常见的写法——重载即冷启动，你会重新登记一遍。

### `vantaloom.hooks.unregister(id)` → `boolean`

### `vantaloom.hooks.list()` → `array`

只看得到**你自己**登记的那些。

## 宿主信息与特性探测

### `vantaloom.host`

0.23.20 之后的版本。一个只读对象，装载时就可用（顶层代码里也能读）：

| 字段 | 说明 |
|---|---|
| `version` | 宿主运行时版本，如 `"0.24.0"`；从源码跑的开发构建是 `"dev"` |
| `platform` | `windows` / `darwin` / `linux` / `android` |
| `arch` | `amd64` / `arm64` |
| `features` | 宿主支持的**能力名**数组，见[能力现状](capabilities.md)的能力名表 |

### `vantaloom.host.has(name)` → `boolean`

宿主支不支持某个能力名。用它做渐进增强，而不是比版本号：

```js
if (vantaloom.host && vantaloom.host.has("canvasNodes.jobs")) {
  // 走长任务路径
}
```

更老的宿主上 `vantaloom.host` 是 `undefined`，所以先判它存在。必须有某个能力才能工作的插件，改在清单里写 `requires`，装的时候就会被点名拒绝。

## 配置

### `vantaloom.config()` → `object`

返回用户在插件页为这个插件填的 JSON 配置的**副本**——改它不会持久化。用户改完配置是热生效的。

清单写了 `configSchema`（0.23.20 之后的版本）时，没填的项会补上声明的 `default`，`secret` 项拿到的是真实值。

```js
const cfg = vantaloom.config();
const apiKey = cfg.apiKey || "";
```

## 日志

### `vantaloom.log(level, message)`

`level` ∈ `debug` / `info` / `warn` / `error`（其他值当 `info`）。`message` 是字符串或任意值（对象会 JSON 化）。

`console.log` / `.info` / `.debug` / `.warn` / `.error` 都路由到同一条日志线。

⚠️ **`debug` 级默认被丢掉**：旋钮 `diagnostics.verbose` 缺省是 `false`，此时 debug 既不进内存环也不落盘。排障时让用户在插件工作台的**配置面板**打开它（可逐插件开）——**不要把重要信息只写在 `debug` 里**，否则用户按默认配置跑起来时那些行根本不存在。

单条 ≤2048 字（可配）。日志**同时**进内存环（每插件 500 条，可配）与 `<数据目录>/plugin-logs/<插件 id>.log`——**落盘，重启不丢**，按单文件 4MB / 目录 128MB / 保留 7 天轮转清理（三项均可配）。

- `GET /v1/plugins/{id}/logs` 读取，级别 / 时间范围 / 全文搜索**在服务端**过滤并分页。
- `GET /v1/plugins/{id}/logs/stream` 是 SSE 实时尾随。
- UI 上是插件行的「日志」按钮，以及插件工作台的日志面板。

> 这一段此前写着「内存环形缓冲——不落盘，进程重启即失」，那是日志落盘交付**之前**
> 的形状，已经不成立了。

## 事件与视图

### `vantaloom.emit(kind, opts?)`

发一条会话事件。

```js
vantaloom.emit("progress", {
  title: "正在同步",
  payload: { done: 3, total: 10 },
  eventId: "sync-1",
});
```

- `kind` 会被改写为 `plugin:<插件id>:<kind>`。子 kind 必须匹配 `^[a-z0-9][a-z0-9-]{0,63}$`。
- `eventId` 让你**按同一 id 反复重发**做实时进度（同 id = 替换，不是追加）。
- 需要 `emitEvents` 授权；需要当前调用有归属会话。
- 载荷 ≤1MB，标题 ≤512 字（均可在配置面板调整）。

### `vantaloom.view(viewId, dsl, opts?)`

推一帧 VTL 视图。`dsl` 是一段 VTL 文本，不是对象。

```js
vantaloom.view("weather", "[card tt:北京]
[stat l:气温 tx:21°C]
[/card]", {
  title: "北京天气",
  instance: "beijing",
});
```

- `viewId` 必须是清单里声明过的视图；`dsl` 必须是**字符串**（传对象会抛异常——旧的 `card(id, data)` 那条路没有了），且不能是空白。
- `opts`：`{title?, instance?}`。`instance` 区分同一个视图的多个实例（北京 + 上海），只收字母/数字/`_`/`-`（≤64），省略 = `default`；同 `(viewId, instance)` 重推 = **原位刷新**（同 EventID upsert）。
- `title` 省略时回落清单里的 `views[].title`，再省略回落 viewId。
- 单段 DSL ≤256KB（可配），超了**抛异常**而不是截断——截断点可能落在 `[code]` 这类原始块或半个标签里，补在末尾的说明会被吞掉，那是一次静默毁形。视图太大就拆小。
- 详见 [插件视图（VTL）](views.md)。

## 错误语义

所有能力调用在被拒绝时抛**可 `catch` 的异常**，消息直说原因：

```js
try {
  vantaloom.fetch("https://not-allowed.example.com/");
} catch (e) {
  vantaloom.log("warn", "出网被拒: " + e.message);
}
```

宿主不做静默降级。看到「插件未被授予 X 权限」就是清单少写了或用户没批。
