---
title: 示例插件
slug: examples
description: 用来照着写的参考插件：每个演示一组能力，源码就在包里
category: 示例
order: 200
---

# 示例插件

这几个插件是**写给开发者看的参考实现**，不是给用户装来用的，所以它们**不在插件市场里**
（插件市场只放有实际用途的官方插件）。每一个都只演示一组能力，代码短、注释写清了「为什么这么写」，
遇到同类需求时照着抄最快。

**怎么看源码**：`.vtlx` 就是一个 zip，根部是 `plugin.json` 与入口脚本。下载后改后缀为 `.zip` 解压即可阅读。

**怎么装来试**：把下表里的下载地址粘进 Vantaloom 的「设置 → 插件 → 安装插件 → URL」。
也可以先解压、改几行，再用「本地路径」以开发者模式装上（原地引用目录，改完点「重新加载」即生效）。

完整列表（含体积与 sha256）：`GET /api/plugin-examples`。

| 插件 | 演示什么 | 权限 | 下载 |
|---|---|---|---|
| 待办清单 `dev.vantaloom.todo-demo` | 插件私有存储（`storage`，不需要任何文件权限）；VTL 表单（多字段）与按钮 `arg`（单参数）两条参数通道；逐行动作按钮与无参按钮；工具与视图联动——agent 调 `todo_add` / `todo_list` 后同一个视图原位刷新 | `emitEvents` | [todo-demo](/api/plugin-examples/dev.vantaloom.todo-demo.vtlx) |
| 天气查询 `dev.vantaloom.hello-weather` | `fetch` 出网（只放行 wttr.in）+ VTL 视图的 stat / badge / chart / table / form；动作回路（refresh、query、`$init` 自举）；视图模型全部在 JS 里算好，DSL 只是一段拼好的字符串 | `network`、`emitEvents` | [hello-weather](/api/plugin-examples/dev.vantaloom.hello-weather.vtlx) |
| VTL 标签画廊 `dev.vantaloom.vtl-gallery` | 一个视图分五页展示 VTL 的全部标签（结构 / 文本 / 数据 / 反馈折叠 / 媒体图标 / 交互）；三组数据集轮换（同 EventID 原位刷新）；把提交内容原样回显的表单。**写视图时照着它的 `index.js` 抄 DSL 语法** | `emitEvents` | [vtl-gallery](/api/plugin-examples/dev.vantaloom.vtl-gallery.vtlx) |
| 服务器控制台 `dev.vantaloom.server-console` | 工程面板 + 托管进程：纯静态页面（`panels[].source.static`）经宿主桥管理本工程里归它的长期进程——新建 / 启停 / 重启 / 删除、SSE 实时日志、带历史的控制台输入；面板参数（`config`）预填启动命令与停止命令；只用宿主注入的设计令牌与 `.vtl-*` 类，明暗 / 果冻主题自动跟随；窄屏布局。「MC 开服」这类插件照它写 | `managedProcesses` | [server-console](/api/plugin-examples/dev.vantaloom.server-console.vtlx) |
| 本地生图 `dev.vantaloom.local-imagegen` | 设计画布节点的全部契约面：`longRunning` 的 start / poll / cancel 三段式（含进度与取消）、四类参数（string / number 滑块 / enum / boolean）、image 多入口与 image + json 双出口、「没有服务时给出一句能照着办的错误」。默认走 demo 后端，不装任何推理服务就能跑通整条链路 | `canvas`、`network` | [local-imagegen](/api/plugin-examples/dev.vantaloom.local-imagegen.vtlx) |

## 对照着读

- 第一次写插件：先读[快速上手](quickstart.md)，再看**待办清单**——它是最小的「工具 + 视图 + 存储」闭环。
- 要出网：**天气查询**演示了 `network` 白名单只写一个主机名的写法，以及出网失败时视图怎么说清楚。
- 要画视图：**VTL 标签画廊**覆盖了每一个标签，配合 [插件视图（VTL）](views.md) 看。
- 要自己的管理页面 / 要长期开着的服务：**服务器控制台**是工程面板 + 托管进程的完整样板，契约见[工程面板与托管进程](panels.md)。
- 要接本地模型 / 推理服务：**本地生图**是画布节点的完整样板，节点契约见[清单参考](manifest.md)的 `canvasNodes`。
- 想往模型上下文里放东西（守则、诊断表）：看插件市场里的「节制模式」（`contributes.contextBlock` 的 `rule` 模式 + 工具尾注），
  机制见 [JS 运行时 API](js-api.md) 的 `vantaloom.contextBlock`。
