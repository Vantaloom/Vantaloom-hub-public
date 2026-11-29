---
title: 快速上手
slug: quickstart
description: 十分钟写出第一个给 agent 用的工具插件
category: 入门
order: 20
---

# 快速上手

写一个插件只需要两个文件。全程零构建工具链——JS 运行时吃的是一个普通 `.js` 文件。

## 1. 建目录

```
my-plugin/
  plugin.json
  index.js
```

## 2. 写清单

`plugin.json` 声明这个插件**是什么**：

```json
{
  "id": "com.example.weather",
  "version": "1.0.0",
  "name": "天气查询",
  "description": "查询一个城市的实时天气",
  "author": "you",
  "runtime": "js",
  "entry": "index.js",
  "permissions": {
    "network": ["wttr.in"]
  },
  "tools": [
    {
      "name": "weather_lookup",
      "description": "查询指定城市的实时天气。city 用英文或拼音，如 beijing、tokyo。",
      "risk": "safe",
      "parametersSchema": {
        "type": "object",
        "properties": {
          "city": { "type": "string", "description": "城市名（英文/拼音）" }
        },
        "required": ["city"]
      }
    }
  ]
}
```

几个必须知道的点：

- `id` 是反域名风格的小写标识，**同时是安装目录名**，全局唯一。
- `tools[].name` 是**模型看到的名字**，不加插件前缀。它必须匹配 `^[a-z][a-z0-9_]*$`。
- `description` 是给模型读的，不是给人读的——写清楚**什么时候该用**、参数怎么填、失败会怎样。这是插件质量差距最大的地方。
- `risk` 决定审批门待遇：`safe` 免批、`normal` 走常规、`risky` 必审。默认 `normal`。
- `permissions.network` 里的每个主机是出网白名单。不写 = 完全无法出网。

## 3. 写行为

`index.js` 声明这个插件**怎么做**：

```js
vantaloom.tool("weather_lookup", async ({ city }) => {
  const res = vantaloom.fetch(
    `https://wttr.in/${encodeURIComponent(city)}?format=j1`
  );
  if (res.status !== 200) {
    return `查询失败（HTTP ${res.status}）`;
  }
  const now = JSON.parse(res.body).current_condition[0];
  return `${city}：${now.temp_C}°C，体感 ${now.FeelsLikeC}°C，湿度 ${now.humidity}%`;
});
```

三条容易踩的约定：

- **`vantaloom.tool` 只能在脚本顶层调用**（加载阶段）。加载完成后再注册会报错。
- **宿主 API 同步返回**。`vantaloom.fetch(...)` 直接给你响应对象，不是 Promise。`async` handler 完全可用，但调用返回时 Promise 必须已经 settle——引擎里**没有 `setTimeout`**，也没有事件循环。
- **返回值就是给模型的文本**。返回对象会被字符串化；要给结构化数据就自己 `JSON.stringify`。

## 4. 装上它

设置 → 智能体 → 插件 → 安装插件 → 填本地路径，勾上**开发者模式**。

开发者模式是**原地引用**你的目录，不复制。改完代码点「重载」就生效，卸载也不会删你的源码。

或者走 REST：

```bash
curl -X POST http://127.0.0.1:8780/v1/plugins/install \
  -H 'Content-Type: application/json' \
  -d '{"path":"D:/code/my-plugin","devMode":true}'
```

## 5. 授权并启用

刚装好的插件处于 `installed` 状态，工具还没进模型工具表。授权弹窗会逐项列出清单申请的权限，批准后即可启用：

```bash
curl -X POST http://127.0.0.1:8780/v1/plugins/com.example.weather/grant \
  -H 'Content-Type: application/json' \
  -d '{"permissions":{"network":["wttr.in"]}}'
curl -X POST http://127.0.0.1:8780/v1/plugins/com.example.weather/enable
```

## 6. 用起来

在对话里让 agent 查天气就行。工具调用会正常走审批门、进命令调用表账本、在对话流里显示为一条工具事件。

## 排错

**插件进了 `error` 状态**：`GET /v1/plugins/{id}` 的 `error` 字段有原因。最常见的两条：

- 「清单声明的工具 X 没有注册处理函数」——清单里写了 `tools[].name`，JS 里没有对应的 `vantaloom.tool(name, ...)`。这两边**必须双向对齐**。
- 「工具名冲突」——和原生工具或另一个已启用插件的工具重名。改名或停用对方。

**运行期出错**：`GET /v1/plugins/{id}/logs` 取日志（落盘、可按级别/时间/全文在服务端过滤，`/logs/stream` 是 SSE 实时尾随）。插件里的 `console.log` / `vantaloom.log(level, msg)` 都进这里，UI 上是插件行的「日志」按钮。

⚠️ **`debug` 级默认被丢掉**（配置面板里的 `diagnostics.verbose` 缺省关）。排障前先打开它，或者干脆别把关键信息只写在 `debug` 里。

**能力被拒**：未授权的能力调用会抛一个可 `try/catch` 的异常，消息直说缺哪一项（例如「插件未被授予网络访问权限」）。宿主不会静默降级。

## 接下来

- 想推一个原生外观的交互视图：[插件视图（VTL）](views.md)
- 想调用本机 REST（读会话、读用量、改设置）：[权限模型](permissions.md) 的 `api` 一节
- 想直接接一个现成 MCP server：[MCP 运行时](mcp.md)
- 想知道边界在哪：[能力边界](capabilities.md)

仓库里有七个可直接安装的示例插件（`examples/plugins/`），每个都盯着一条具体的能力线：

| 示例 | 运行时 | 演示什么 |
|---|---|---|
| `hello-weather` | `js` | `fetch` + `storage` + `vantaloom.view`；stat / badge / chart / table / form 与动作回路（含 `$init` 自举）|
| `todo-demo` | `js` | 私有 KV（零文件权限）；表单多字段与按钮 `arg` 两条参数通道；工具与视图原位联动 |
| `translate-demo` | `js` | `model` 权限（越出授权集会被宿主拒绝）；`ta`+`sel` 表单、`tabs`、`md` 原始块；同一逻辑同时是工具和视图动作 |
| `vtl-gallery` | `js` | 全标签画廊，分五页；同时是「每个标签都真的渲染得出来」的人肉验收样本。写视图时照着它抄语法 |
| `echo-sidecar` | `sidecar-stdio` | 常驻 Node 子进程 + JSON-lines RPC；`sidecar_crash` 故意以退出码 7 崩掉，用来验收「崩溃 → 退避 → 重启」与进程面板 |
| `clock-sidecar` | `sidecar-http` | 子进程自起回环 HTTP + 端口文件 + 一次性 token；`clock_crash` 验收崩溃重启与端口回收 |

两个 sidecar 示例需要机器上有 `node`。
