---
title: 写 QQ 机器人插件
slug: bot-plugins
description: 给机器人服务写插件的完整路线：命令与定时任务调你的工具、_bot 上下文、按群隔离数据、后台定时 + 机器人事件、知识库、QQ 的发送限制、试运行与排错
category: 贡献面
order: 75
---

# 写 QQ 机器人插件

Vantaloom 的机器人服务把 agent 做成 QQ 群里的一个群友。插件给它加本事：一条新命令、一份定时播报、
一个它答问题时能查的知识库、一个群里玩的小游戏。**机器人没有专门的插件类型**——你写的是普通插件，
机器人通过下面三条路用到它：

| 路 | 谁触发 | 你的插件提供什么 |
|---|---|---|
| **命令** | 群友发 `/某命令`，机器人服务按主人写好的脚本跑 | 一个工具（`tools[]` + `vantaloom.tool()`），脚本里「调用插件工具」那一步调它 |
| **定时任务** | 到点（每天 / 每隔几小时几分钟 / 每周），或你的插件发来一个事件 | 同上；想「有新动静才播报」再加后台定时 + 机器人事件 |
| **AI 借用** | 群友聊天叫醒机器人，它的 AI 自己决定调你的工具 | 同一个工具；主人在机器人的「工具」页把它借给机器人 |

能力边界（权限、哪些工具不能给机器人）以[能力边界](capabilities.md)为准，本页讲怎么写。

## 1. 最小的命令插件

```json
{
  "id": "dev.example.bot-dice",
  "version": "1.0.0",
  "name": "掷骰子",
  "minHostVersion": "0.22.0",
  "runtime": "js",
  "entry": "index.js",
  "tools": [
    {
      "name": "dice_roll",
      "description": "掷骰子。群友写 /骰子 2d6 这种时用。返回一句能直接发到群里的话。",
      "risk": "safe",
      "parametersSchema": { "type": "object", "properties": { "expr": { "type": "string" } } }
    }
  ]
}
```

```js
vantaloom.tool("dice_roll", (args) => {
  const bot = args._bot || {}
  const expr = String(args.expr || bot.args || "1d6")
  const m = /^(\d{1,2})d(\d{1,3})$/i.exec(expr.trim())
  if (!m) return "格式是 2d6 这样的：几个骰子 d 几面"
  const rolls = Array.from({ length: Number(m[1]) }, () => 1 + Math.floor(Math.random() * Number(m[2])))
  const who = bot.sender?.name ? `${bot.sender.name} ` : ""
  return `${who}掷出 ${rolls.join(" + ")} = ${rolls.reduce((a, b) => a + b, 0)}`
})
```

主人在机器人窗口「命令」页新建 `/骰子`，脚本里放一步「调用插件工具」选 `dice_roll`、参数写 `{"expr": "{{参数}}"}`，
再接一步「回复」`{{上一步}}`。群友发 `/骰子 2d6` 就会看到结果。

**`risk` 写 `safe` 才能一点就借给机器人**：机器人没人值守，群里任何人一句话就会触发调用、不经过审批门。
`normal` 的工具主人选用时要确认一次，`risky` 的一律不能给机器人。会写文件、碰本机接口、起子进程的插件，
它的工具同样要确认。

## 2. `_bot`：这次是谁、在哪个群、为什么

被机器人调用时，参数里自动多一个 `_bot`（JS 插件一律收到；MCP 工具只有在 `parametersSchema.properties`
里声明了 `_bot` 才给）。模型自己编的 `_bot` 一律被宿主覆盖，可以放心当身份用。

| 字段 | 什么时候有 | 说明 |
|---|---|---|
| `botId` / `botName` | 总有 | 哪个机器人（一台机器上可以有多个） |
| `trigger` | 总有 | `command` 命令 · `schedule` 定时任务 · `test` 主人在窗口里点「试运行」· `chat` AI 聊天时借用 |
| `chat.key` | 总有 | `group:<群>` 或 `c2c:<用户>`——**按它分开存数据** |
| `chat.name` / `chat.scope` | 总有 | 主人给这个聊天起的名字；`group` / `c2c` |
| `chat.knowledge` | 总有（可能是空数组） | 主人给这个群勾的知识库名（0.23.0 分群配置） |
| `name` | 命令 / 定时任务 | 命令名或定时任务名 |
| `sender.openid` / `sender.name` | 命令 | 谁发的命令——**按 `chat.key` + `sender.openid` 存个人进度** |
| `args` | 命令 | 命令后面那串原文 |
| `mentions` | 命令 | 命令里 @ 到的人：`[{openid, name}]` |
| `event` | 插件事件触发的定时任务 | `{name, text, data}`，见第 4 节 |
| `dryRun` | 试运行 | 为真时别做有外部副作用的事（发邮件、下单）；存储照写也行 |

同一个人在不同群里通常应该是两份进度；`openid` 是平台按机器人给的，换一个机器人就是另一串。

## 3. 存数据

两种存法，按需要选：

- **插件自己的存储**（`vantaloom.storage`，见 [JS API](js-api.md)）：键自己拼，例如
  `pet:${bot.chat.key}:${bot.sender.openid}`。不需要额外权限。
- **机器人脚本存储**（三层：机器人 / 群 / 群友）：主人的脚本也读写同一份，适合「插件写、脚本读」的配合。
  经 `vantaloom.api()` 调 `GET /v1/bots/{id}/kv?chat=` 与 `PUT /v1/bots/{id}/kv`（`{scope, chat, member, key, value}`，
  空值 = 删）。要申请 `api` 授权 `/v1/bots/**`——**只申请你要的方法与路径**。

参考示例插件 `bot-pet`（养成：按群、按群友存，命令触发）。

## 4. 有新动静才播报：后台定时 + 机器人事件（0.23.0）

以前做「有新动静就发群」只能让主人建一个每小时跑的定时任务，脚本自己判断有没有新东西——空跑多、不及时。
现在插件自己在后台查，查到新东西再叫机器人：

```json
{
  "minHostVersion": "0.23.0",
  "permissions": { "network": ["example.com"] },
  "timers": [{ "id": "poll", "everySec": 600, "title": "每 10 分钟查一次" }],
  "botEvents": [
    { "name": "update", "title": "有新动静", "description": "{{事件}} 是一段能直接发的播报文字，{{事件.head}} 是标题" }
  ]
}
```

```js
vantaloom.timer("poll", () => {
  const latest = JSON.parse(vantaloom.fetch("https://example.com/api/latest").body)  // 同步调用
  const seen = vantaloom.storage.get("seen")
  vantaloom.storage.set("seen", latest.id)
  if (!seen || seen === latest.id) return       // 第一次只记基线，不发
  vantaloom.botEvent("update", { text: `有新动静：${latest.title}`, head: latest.title })
})
```

- `everySec` 60–86400，≤4 个 timer；启用即开始、停用 / 重载 / 卸载就停；失败只进插件日志。
- 主人在「定时」页建任务，**触发方式选「插件事件」→ 你的 `title`**，选好发到哪些群，脚本里用 `{{事件}}`、
  `{{事件.字段名}}`。事件来了才在那些群里跑——**你的插件决定什么时候，主人决定发到哪、怎么发**。
- 事件不需要权限（它能触发的只有主人写好的脚本）；每个插件每小时最多 30 个，正文 ≤2000 字。
- **第一次运行只记基线、不发**，否则一装上就把历史全播一遍。
- 一个数据源可以发几种事件（例如「有新动静」与「确认重置了」），让主人选播哪种。

参考第一方插件 `bot-codex-resets`、`bot-reclaude-refill`、`bot-ai-news`（数据 + 报告图 + 事件）。

## 5. 按群可见的数据：知识库（0.23.0）

主人可以给每个群单独配置（点机器人头像选群）：停用哪些命令、哪些借用工具、勾哪些知识库、额外设定、发言频率。
对插件可见的是 `_bot.chat.knowledge`。做「按群可见」的数据时只认它：

- 带 `_bot` 的调用：只给这个群勾了的；
- 不带 `_bot` 的调用（主应用里的 agent 直接调）：按普通调用处理。

被主人在某个群里停用的借用工具，机器人在那个群里根本不会调到你；停用的命令在那个群里回一句「这个群没开」。
分群配置里还有发言频率（只在被 @ 时醒来 / 响应档位 / 随机忽略 / 参与度，0.23.1）：它们只决定机器人自己什么时候醒、醒了爱不爱说话，**不影响命令与定时任务调你的工具**。
参考第一方插件 `bot-knowledge`（分层 Markdown：每层一篇 `index.md` 当目录，`kb_index` → `kb_read` → `kb_search`，
它还有一个 `serve` 页供机器人窗口的「知识库」页编辑）。

## 6. 返回什么、发得出去吗

- **返回一段能直接发到群里的话**：脚本「回复」那一步原样发出（可选按 Markdown 发）。
- **不要带网址**：QQ 消息里有没报备的网址，整条消息会被平台拒发。要注明来源就写站名。
- **要发图**：两条路。① 返回一段类 Markdown 的报告正文，主人在脚本里接「生成图片」，机器人用系统字体画成 PNG
  （第一方数据插件都这么做）。② MCP 工具直接返回图片（JS 运行时只能返回文字）。
- **主动发言**（定时任务、事件播报）要群主在 QQ 里打开「主动在群聊内发言」；被动回复（命令）只能在群友发言后
  的几分钟内。
- 想自己发消息：`POST /v1/bots/{id}/chats/{chat}/send`（`{text}` 或 `{markdown}`，可带 `image`、`file` + `fileName`、
  `buttons`），与机器人自己说话走同一个出口（限速、禁言、「不在群里」照判）。**能发消息就能以机器人的名义说话**，
  授权弹窗会把这一项标得很显眼，非必要别申请。
  - `image` / `file`：base64 或 data URL；超过 5MB 的自动走 QQ 的分片上传（图 ≤20MB、文件 ≤64MB），每天有平台上传额度。
  - `buttons`：`[{label, kind, value}]`，挂在文字那条下面（会按 Markdown 发；平台不收 Markdown 时退回纯文本、按钮丢掉）。
    `kind`：`send` 点了替点的人直接发出 `value`（群里自带 @ 机器人，命令就这么做成一键触发）、`fill` 填进输入框、
    `link` 打开网址（只收 http / https）。每行两个、最多 5 行。
- 机器人的记忆：`GET /v1/bots/{id}/chats/{chat}/memories`（人物档案：印象、关系小传、事实、挂心的事）、
  `GET /v1/bots/{id}/chats/{chat}/memory`（群里的事、本群的梗、日记，以及机器人自己的事）。只读就够用；
  写记忆是机器人自己和主人的事。

## 7. 试与排错

- 机器人窗口的「命令」「定时」页都有**试运行**：真的调你的工具、不发到群里、`_bot.dryRun` 为真。
- 「运行」页的每一轮能点「完整过程」，看 AI 借用你的工具时传了什么、拿到了什么。
- 插件工作台（设置 → 插件 → 工作台）看插件日志、调用账本、后台定时有没有在跑。
- 每次脚本运行最多调 5 次插件、单次 60 秒超时；后台定时与工具调用共用实例锁，`timer` 里只做一次查询就返回。
