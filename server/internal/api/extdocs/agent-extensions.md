---
title: 预设与斜杠命令
slug: agent-extensions
description: 贡献专家智能体预设与 / 命令
category: 贡献面
order: 110
---

# 专家智能体预设与斜杠命令

除了工具和视图，插件还能贡献两种「用户面」扩展：**创建智能体时可选的专家预设**，以及对话输入框里的 **`/` 命令**。

## 智能体预设

预设是**纯声明**——没有处理函数、没有运行时注册。宿主直接从**已启用**插件的清单里聚合，不需要加载插件代码就能列出来。

```json
"agentPresets": [
  {
    "id": "mc-plugin-dev",
    "name": "Minecraft 插件开发",
    "tagline": "Spigot/Paper 插件与模组开发助手",
    "description": "熟悉事件 API、配置序列化、版本兼容与常见性能陷阱。",
    "badgeText": "MC",
    "badgeColor": "#5b8c3a",
    "rolePrompt": "你是一名资深 Minecraft 服务端插件开发者……",
    "capabilities": {
      "rolePrompt": true,
      "guidance": "改动前先确认目标服务端版本与 API 分支。",
      "skills": ["spigot-api"],
      "mcp": [],
      "plugins": [],
      "memory": [],
      "hooks": [],
      "slashCommands": ["mc-scaffold"]
    },
    "config": [
      { "key": "serverApi", "label": "服务端 API", "type": "select",
        "options": ["Paper", "Spigot", "Fabric"], "default": "Paper" }
    ]
  }
]
```

| 字段 | 说明 |
|---|---|
| `id` | 与**内置预设和其他插件预设共用一个命名空间**，不得冲突 |
| `name` / `tagline` / `description` | 选择弹窗里的展示文案 |
| `badgeText` / `badgeColor` | 徽章 |
| `rolePrompt` | 专家人格。作为**追加的**人格指导块并入正常主 run 的系统消息 |
| `capabilities` | 用户在创建时可**逐项勾选**的能力包（默认全开） |
| `config` | 创建时的输入项（`select` / `text`），值合并进该会话的插件配置 |

`capabilities` 的每一项对应一条会话设置轴：`rolePrompt`（是否应用人格）、`guidance`（可与人格分离的额外指导）、`skills`、`mcp`、`plugins`、`memory`、`hooks`、`slashCommands`。用户取消勾选某项，创建流程就不组装它。

**一个重要的实现约定**：`rolePrompt` 是**追加**的人格块，不是替换主角色提示。替换会触发派发器的硬裁剪路径，把正常主 run 的语义整个换掉——那不是预设想要的。

## 斜杠命令

斜杠命令骑在现有的本地命令轨道上（和 `/compact`、`/model` 同一条）。它**不是**一个阻塞工作的入口——它返回的是一条**编排指令**。

清单声明：

```json
"slashCommands": [
  { "name": "mc-scaffold", "description": "按当前工程生成插件骨架", "preset": "mc-plugin-dev" }
]
```

| 字段 | 说明 |
|---|---|
| `name` | 命令名 |
| `description` | 命令面板里的说明 |
| `preset` | 把命令**限定**在该预设创建的会话里。省略 = 插件启用时随处可用 |

⚠️ **命令名是全局唯一的。** 它与宿主内置命令（`/compact`、`/model`、`/plan`）以及其他已启用插件的命令共用一张表，撞名会让插件**启用失败**并给出占用者。预设 `id` 同理（与内置预设 id 共用命名空间）。给命令名加上你自己的前缀（例如 `mc-scaffold` 而不是 `scaffold`）是最稳妥的做法。

代码注册（顶层，与 `vantaloom.tool` 同约束，且与清单双向对齐）：

```js
vantaloom.slashCommand("mc-scaffold", (req) => {
  // req = {args, presetId, conversationId}
  const api = (vantaloom.config().serverApi) || "Paper";
  return {
    skills: ["spigot-api"],
    note: "已按 " + api + " 分支准备骨架流程。",
    prompt:
      "请按以下步骤生成插件骨架：\n" +
      "1. 读取工程结构确认构建系统；\n" +
      "2. 生成 plugin.yml 与主类；\n" +
      "3. 补一个最小事件监听示例。\n" +
      "目标 API：" + api,
  };
});
```

handler 收**一个对象** `{args, presetId, conversationId}`，返回：

| 返回 | 含义 |
|---|---|
| `{prompt}` | 注入为续跑指令——这就是「连招工作流」的正文 |
| `{skills}` | agent 应先读的技能名（字符串数组）|
| `{note}` | 一条系统提醒文案 |
| **纯字符串** | 等价于 `{prompt: 那个字符串}` |
| `undefined` / `null` / 其他类型 | 什么也不做（空结果，不报错）|

`prompt` / `skills` / `note` 之外的键会被忽略——**拼错键名不会报错**，症状是命令跑了但什么都没发生。

**不要在 handler 里做重活或等待**（引擎里没有定时器，串行锁会堵住整个插件）。命令的职责是**编排**：告诉 agent 接下来按什么步骤做、先读哪些技能。真正的执行由 agent 用工具完成。

崩溃有保护：handler 抛错 → 一条命令错误，不炸 run。

## 组合起来

预设 + 斜杠命令 + 工具是一套完整的领域打包方式：

- **预设**给 agent 一个领域人格和一组默认能力；
- **斜杠命令**给用户一个一键触发的标准流程；
- **工具**给 agent 这个领域的具体动作。

三者都在同一个插件里声明，一起装、一起启停、一起卸载。
