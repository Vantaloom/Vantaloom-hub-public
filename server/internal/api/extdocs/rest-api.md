---
title: 宿主 REST API
slug: rest-api
description: 用开放 API 管理插件——安装、授权、启停、配置、日志、跨机
category: 参考
order: 120
---

# 宿主 REST API

整个插件系统对外是一组普通 REST 端点。UI 上能做的每一件事都能用 HTTP 做，脚本、CI、另一个 agent 都可以驱动它。

**基址**：本机运行时默认 `http://127.0.0.1:8780`。

**鉴权**：桌面回环默认无鉴权（信任来自回环绑定）。移动端外壳会注入 bearer token；跨机调用走 loomnet 的 mTLS。

所有端点在插件子系统不可用（没有数据目录）时返回 `503`。

## 宿主信息

```
GET /v1/plugins/host
```

0.23.20 之后的版本。返回 `{version, platform, arch, features}`，与插件里的 `vantaloom.host` 是同一份数据——给外部脚本和已经跑起来的 sidecar 做特性探测用。两处例外：**工程面板页面**是沙箱（`Origin: null`），读不了这个端点，改用面板 SDK 的 `api("host")`（见[工程面板](panels.md)）；**sidecar 握手期间**本机 HTTP 还没开始服务，握手参数里已经带了 `hostVersion` 与 `hostFeatures`。插件子系统不可用时同样返回 `503`。

## 列表

```
GET /v1/plugins
```

返回 `{"plugins": [...]}`，每一项是存储记录加几个实时投影：

| 字段 | 含义 |
|---|---|
| `manifest` | 完整清单 |
| `source` / `sourceRef` | `local` / `url` / `registry` / `builtin` / `remote` 与来源引用 |
| `installDir` | 安装目录绝对路径 |
| `state` | `installed` / `enabled` / `disabled` / `error` |
| `error` | `error` 态的原因 |
| `grantedPermissions` | **用户批准的权限快照**（执法只看它） |
| `config` | 用户填的配置对象 |
| `toolNames` | 当前工具名。已启用的动态运行时（MCP）返回**实际绑定**的命名空间化名字 |
| `views` | `[{id, title, surfaces, actions, refresh}]` |
| `needsGrant` | 授权是否已不覆盖清单申请（true = 待重新授权） |
| `runtimeAlive` | 实例是否真的加载着 |
| `system` | 是否是内置系统插件 |
| `remote` | 只在**跨机采用**的记录上出现：`{ownerMachineId, ownerMachineName?, aliases?, adoptedAt, manifestSyncedAt, argsEgressAckAt?, ownerPermissions?}`。`argsEgressAckAt` **缺失 = 没确认过参数外流 ⇒ 启用会被拒绝**；`ownerPermissions` 是属主的权限申请，**仅供展示**，不参与本机任何执法 |

## 安装

```
POST /v1/plugins/install
```

四选一：

```jsonc
{ "path": "D:/code/my-plugin", "devMode": true }  // 目录（devMode = 原地引用，热迭代）
{ "path": "D:/pkgs/foo.vtlx" }                     // .vtlx / .zip / .tgz / .tar.gz
{ "url": "https://example.com/foo.vtlx" }          // 远程包
{ "npm": "@scope/plugin-name" }                    // npm 包（按本机平台取）
```

返回安装后的插件项（`state` 通常是 `installed`，等待授权）。

**解包安全**：拒绝 zip-slip、符号链接、超限条目与超限总量。npm tgz 会剥掉 `package/` 前缀并**保留可执行位**（否则打包进来的引擎二进制就是砖）。

## 导入 MCP 配置

```
POST /v1/plugins/import-mcp
{ "config": "<粘贴的 JSON 字符串>" }
```

返回 `{"results":[{name, pluginId, ok, error?, plugin?}]}`，逐 server 独立，一个坏条目不阻塞其余。详见 [MCP 运行时](mcp.md)。

## 授权

```
POST /v1/plugins/{pluginID}/grant
{ "permissions": { "network": ["wttr.in"], "emitEvents": true } }
```

写入 `grantedPermissions`。必须**覆盖**清单申请，插件才能启用。

系统插件返回 `400`「系统插件自动授权，无需手动授权」——它们每次启动按清单重钉（首方信任）。

## 生命周期

```
POST /v1/plugins/{pluginID}/enable
POST /v1/plugins/{pluginID}/disable
POST /v1/plugins/{pluginID}/reload
DELETE /v1/plugins/{pluginID}
```

- `enable` 会构建实例并做**工具名冲突校验**；冲突则 `400` 并明示是谁。
- `disable` 销毁实例，工具立刻从模型工具表摘掉。系统插件返回 `400`「系统常驻功能不可停用」。
- `reload` 是开发者模式的热迭代出口（也用于外部改动了载荷之后）。
- `DELETE` = 卸载实例 + 删注册表记录 + 删载荷，返回 `{"removed": true}`。**开发者模式不会删你的源码目录。** 系统插件拒绝卸载。

## 配置

```
PATCH /v1/plugins/{pluginID}/config
{ "config": { "apiKey": "…", "region": "cn" } }
```

**整体替换**配置对象。插件处于启用态时会自动 reload，所以配置**热生效**。插件里用 `vantaloom.config()` 读。

清单声明了 `configSchema` 时（0.23.20 之后的版本）：

- 声明过的键按类型校验（字符串 / 数字 / 布尔；`select` 必须是 `options` 之一；`number` 守 `min` / `max`），`required` 且没有 `default` 的项必须非空。不合法返回 `400`，错误里点名是哪一项。
- 已填的 `secret` 项在所有读接口里返回占位值 `"********"`；写回这个占位值 = 保留原值，不带这个键或写 `null` = 清空。
- schema 之外的键原样保存。没有 schema 的插件不做任何校验。
- 密钥只是不出 API 响应；它在本机的插件注册表文件里仍是明文。

## 界面命令

```
GET  /v1/plugins/commands
POST /v1/plugins/{pluginID}/commands/{commandID}/invoke
{ "source": "fileTree", "path": "src/main.go" }
```

- `GET` 列出所有已启用插件声明的界面命令（`{commands: [{pluginId, pluginName, id, title, icon?, keybinding?, menus?}]}`），停用的插件不出现。
- `invoke` 的 `source` 必须是该命令声明过的挂载点（`keybinding` 要求声明了快捷键；没写 `menus` 时只认 `palette`），否则 `400`。返回 `{message?}`。
- 请求里的 `conversationId` / `projectId` 只原样转给插件，不授予任何访问范围。

## 日志

```
GET /v1/plugins/{pluginID}/logs
```

返回 `{"logs":[{time, level, message}]}`。插件里的 `console.*` 与 `vantaloom.log()` 都进这里。

日志**落盘**（`<数据目录>/plugin-logs/<插件 id>.log`，按大小/天数轮转），重启不丢。
过滤与分页**在服务端**做：`level` / `minLevel` / `since` / `until` / `q` / `limit` / `before`。

```
GET /v1/plugins/{pluginID}/logs/stream
```

SSE 实时尾随。

⚠️ `debug` 级默认被丢弃（旋钮 `diagnostics.verbose` 缺省 `false`），两个端点都看不到。

> 这一节此前写着「内存环形缓冲：不落盘、不可检索、进程重启即失」——那是日志落盘
> 交付**之前**的形状，已经不成立了。

## 审计与可观测性

```
GET /v1/plugins/ledger
```

**调用账本**（跨全部插件的一条时间轴）。返回
`{entries, nextCursor, scanned, truncated, available, kinds, dir}`。
`kinds` 是**后端下发的**种类全表，筛选器直接渲染它——不要在客户端另抄一份，那必然漂移。
每条记录带：时间 / 插件 / 种类 / 目标 / 耗时 / 结果 / 发起方，**被能力边界拒绝的调用同样在列并单独标记**。
落盘在 `<数据目录>/plugin-ledger/`，单文件 8MB / 目录 256MB / 保留 30 天轮转（均可配）。

```
GET /v1/plugins/{pluginID}/impact
```

**影响面**：经 `api` 做过的写类调用、写进 KV 的键、归因确凿的文件改动。响应里逐条
说明覆盖范围与可退性——见[能力边界](capabilities.md)。

```
GET /v1/plugins/{pluginID}/storage
GET /v1/plugins/{pluginID}/storage/entry?key=<键>
```

**只读**浏览插件的私有 KV（快照 / 单值）。没有任何写入面向插件或 REST 开放。

```
GET  /v1/plugins/processes
POST /v1/plugins/{pluginID}/process/restart
```

**进程面**：MCP stdio 与边车子进程的实时表（状态、重启次数、退出码、放弃重启的墓碑）。
`processes` 在这台机器没有插件系统时回 `200 {available:false, notes, processes:[]}`
而**不是**错误页——「一个进程都没有」和「这个能力不在」是两件事。
手动重启有 90 秒预算，且**不继承请求的 ctx**：用户点完按钮切走页面不该把重启拦腰截断。

```
GET /v1/plugins/permission-meta
```

权限元数据表（每一项的标题、说明、危险度、授权弹窗文案）。**授权语由后端给**，
前端不各写一份——那些句子是安全承诺的一部分，得随执法一起演进。

## 运行期配置（三层旋钮）

```
GET   /v1/plugins/runtime-config[?pluginId=<id>]
PATCH /v1/plugins/runtime-config/global              {"values": {"<knobId>": <值>|null}}
PATCH /v1/plugins/runtime-config/plugins/{pluginID}  {"values": {...}}
POST  /v1/plugins/runtime-config/reset               {"scope":"global|plugin|all", "pluginId":"…", "group":"…", "knobId":"…"}
```

- **读永远可用**：没有数据目录时照样下发元数据与内置默认值（面板显示「当前跑在内置默认值上」而不是一整页错误）。写类端点此时回 `503`。
- 响应是 `{groups, knobs, global, plugins, effective, pluginId, path}`。`effective[知钮id] = {value, layer}`，`layer ∈ default | global | plugin`。
- `null` = 删除该层的这一项，回落上一层。
- **全或无**：任何一项非法整次 `400`，不留半改状态。越界是 **loud 拒绝，从不 clamp**。
- **安全边界项（`boundary.*`）一律拒绝写入**，只读展示；部分旋钮只有全局一层，往单插件层写会 loud 拒绝。
- 改完**立即生效**，每个消费点在用到的那一刻现读——不需要重启、也不需要重装插件。

```
GET /v1/plugins/runtime-config/view-limits[?pluginId=<id>]
```

VTL 渲染器的窄下发口：`{maxBytes, maxNodes, maxDepth, maxAttrLength}`。字段名逐字对齐
解析器的参数结构，可以直接展开使用——渲染器在每条对话流里都要用，不该为四个数字去拉整份旋钮元数据。

## 设计画布：插件节点

```
GET  /v1/canvas/design/node-types
POST /v1/canvas/{canvasID}/plugin-nodes/runs                 {pluginId, nodeId, params, inputs} → {run}
GET  /v1/canvas/{canvasID}/plugin-nodes/runs/{runID}         → {run}
POST /v1/canvas/{canvasID}/plugin-nodes/runs/{runID}/cancel  → {run}
```

- 目录**不带画布 id** 是刻意的：能提供哪些节点是**这台机器**的事（谁装了插件、授了权），与打开的是哪个画布无关。
- 三个 run 端点回**同一个** `{run}` 形状，`run.status ∈ running|done|failed|canceled|lost`。**每一条应答上 `status` 都在场**，校验失败/画布不存在/插件系统没起来这些路径也各带一条合成的 `failed` 记录——让调用方为「有 run」和「只有 error」写两套解析，就是在每一处错误路径上留一个转圈转到天荒地老的机会。
- **未知 runId 回 `200` + `lost`，不是 `404`**：运行表是纯内存的（保留最近 32 次，进程重启即空），节点必须知道「这次运行没了」，而不是永远转圈等一个不会来的结果。`404` 只留给「runId 认得，但它属于别的画布」。

## 视图端点

```
POST /v1/agent/conversations/{conversationID}/plugin-view-action
{ "pluginId": "…", "viewId": "…", "instance": "…", "action": "refresh", "payload": {} }
```

派发一次视图动作。`payload` 是表单收集到的 `n:` 命名值（`Record<string,string>`），`clk:` 按钮触发时省略或传 `{}`；`instance` 省略即 `default`。成功返回 `200 {"ok": true}`。

三道校验，任一不过都以 `400` 返回原文：插件必须**已启用**；插件必须**拥有该视图**（不能替兄弟插件发动作）；动作名必须在清单 `views[].actions` 里——**前端把注册表外的动作渲染成禁用态只是外观，服务端拒绝才是边界**。宿主约定动作 `$init` / `$refresh` 豁免最后一条。

```
POST /v1/agent/conversations/{conversationID}/plugin-views/render
POST /v1/plugins/render
```

**渲染模式**：请求体同上，跑一次动作（通常是 `$init` / `$refresh`）并把插件产出的那一帧视图**直接返回**，`200 {"payload": {vtl, source, viewId, instance, actions}, "title": "…"}`——**不写入事件流**。第二个端点用于没有会话上下文的场合（设置面/全局面板），此时插件不得假设 `ctx.conversationId` 在场。动作跑完一帧视图都没产出 = `400`「插件动作未产出视图」，不静默返回空。

## 插件对外路由

```
GET|POST|PUT|DELETE /v1/plugin-serve/{pluginID}/{路径}
```

见 [对外接口](serve.md)。请求体 ≤8MB，响应 ≤32MB（均可配），非法 UTF-8 直接 400。

## 跨机器：管理别的机器上的插件

所有 `/v1/plugins/*` 端点经通用远程代理天然跨机。**代理本身已经补上了 `/v1`
前缀，所以路径里只写它后面的部分**：

```
/v1/remote/{机器id}/plugins
/v1/remote/{机器id}/plugins/{pluginID}/enable
```

> ⚠️ 写成 `/v1/remote/{机器id}/v1/plugins`（多一个 `v1`）会 404 —— 对端收到的
> 是 `/v1/v1/plugins`。这份文档此前给的正是那个错例。

- 插件的**安装态每台机器独立**（与挂载盘、凭据同语义，不随机器同步）。
- MCP 的 stdio 子进程始终在**目标机器**上启动，凭据不离开那台机器。
- 对端运行时版本过旧时会给出明确的版本提示，而不是一个说不清的 404。

## 跨机共享：把插件借给别的机器用

上一节是「远程操作**那台机器上的**插件」；这一节是「让**本机**的模型直接用到
装在别的机器上的插件」。算力仍在属主机器上，见[能力边界](capabilities.md)。

**属主侧**（把插件共享出去）：

```
GET /v1/plugins/sharing
```

返回 `{available, selfMachineId, plugins[], boundary[], notes}`。`plugins` 只含
**清单声明了 `sharing.shareable`** 的本机插件（没声明的不给勾选项）；`boundary`
是那张**九行**的能力边界表全文，界面原样呈现。

```
PUT /v1/plugins/{pluginID}/sharing     {"machines": ["mac-1", "win-2"]}
```

逐台勾选。**通配一律 400**（`"*"`、`"all"`、含 `*` 的任何值），插件未声明可共享也 400。

```
GET /v1/plugins/shared
```

**发现端点**：返回本机共享给**来电者**的插件，清单已裁剪。来电者身份只取自
`X-Loom-From`（接收方按 mTLS 验过的对端证书盖章，客户端自带的会先被剥掉）。
识别不出身份时返回**空列表 + 一条说明**，不会退化成「返回全部」。

```
POST /v1/plugins/{pluginID}/invoke
{ "tool": "probe", "arguments": {...}, "alias": "…", "conversationId": "…", "runId": "…", "callId": "…" }
```

执行一个工具，返回 `{content, images?}`。本机也可以调（此时跳过共享检查）。
执法顺序与状态码：插件未启用 `409`、未声明可共享 `403`、来电机器不在允许列表 `403`、
工具未导出 `404`。`alias` 只进属主的账本（两侧同时记真名与别名），**绝不参与派发**。
`conversationId` / `runId` 只进账本归因，**不会**成为属主那边的会话上下文——
来电者的会话不在那台机器上。

**消费侧**（用别的机器的插件）：

```
GET  /v1/plugins/remote/available?machine={机器id}
POST /v1/plugins/remote/adopt      {"ownerMachineId": "…", "pluginId": "…", "acknowledgeArgsEgress": true}
PUT  /v1/plugins/{pluginID}/aliases {"aliases": {"属主真名": "本机别名"}}
```

- `available` 恒回 `200`：取不到时把原因写进 `error` 字段（离线 / 版本过旧 /
  没共享给我），**绝不静默回一个空列表**。
- `adopt` 的 `acknowledgeArgsEgress` 不为真直接 `400` —— 那是「调用参数会离开本机」
  的确认，是这套设计里唯一新增的信息外流。本机已有同 id 的插件时采用被响亮拒绝
  （不自动改名）。
- 采用后的记录是一条**真的**插件记录，带 `remote` 块（属主机器、别名表、采用时间、
  清单同步时间、参数外流确认时间、属主权限的只读展示）。它的 `grantedPermissions`
  恒为空、`needsGrant` 恒为 `false`：消费侧不走、也不该走权限授权流程。
- 别名只作用在**本机的模型工具表**上；派发仍按属主真名。
- 卸载走既有的 `DELETE /v1/plugins/{pluginID}`，顺带忘掉远程绑定。

## 一个完整的脚本示例

```bash
BASE=http://127.0.0.1:8780
ID=com.example.weather

# 装（开发者模式，原地引用）
curl -sX POST $BASE/v1/plugins/install -H 'Content-Type: application/json' \
  -d '{"path":"D:/code/my-plugin","devMode":true}'

# 授权（照抄清单里的 permissions）
curl -sX POST $BASE/v1/plugins/$ID/grant -H 'Content-Type: application/json' \
  -d '{"permissions":{"network":["wttr.in"]}}'

# 启用
curl -sX POST $BASE/v1/plugins/$ID/enable

# 改完代码热重载
curl -sX POST $BASE/v1/plugins/$ID/reload

# 看日志
curl -s $BASE/v1/plugins/$ID/logs
```

## 本文档自己的 API

这套开发文档也是端点，方便 agent 直接读：

| 端点 | 返回 |
|---|---|
| `GET /api/extension-docs` | JSON 索引（含每篇的 slug/标题/描述/分类） |
| `GET /api/extension-docs/{slug}` | 单篇原始 markdown（`.md` 后缀可省） |
| `GET /api/extension-docs/all.md` | 全部文档拼接成一篇，一次取回 |
| `GET /api/extension-docs/llms.txt` | llms.txt 约定的纯文本索引 |

基址是 Hub：`https://vanta.timefiles.online`。
