---
title: MCP 运行时
slug: mcp
description: 接入 MCP 服务器：两种传输、动态工具、风险映射、配置导入
category: 贡献面
order: 90
---

# MCP 运行时

一个 MCP（Model Context Protocol）server 本质上就是「一个 stdio 或 HTTP 工具服务」。Vantaloom 把它做成插件契约的**第二个实现**——不动 JS 运行时的任何契约面，产品因此直接获得整个 MCP 生态。

## 最小清单

**stdio（启动本机子进程）：**

```json
{
  "id": "mcp-filesystem",
  "version": "1.0.0",
  "name": "Filesystem MCP",
  "runtime": "mcp",
  "mcp": {
    "transport": "stdio",
    "command": "npx",
    "args": ["-y", "@modelcontextprotocol/server-filesystem", "D:/work"],
    "env": { "SOME_TOKEN": "…" },
    "cwd": ""
  },
  "permissions": { "process": true }
}
```

**http（Streamable HTTP）：**

```json
{
  "id": "mcp-remote-tools",
  "version": "1.0.0",
  "name": "Remote MCP",
  "runtime": "mcp",
  "mcp": {
    "transport": "http",
    "url": "https://mcp.example.com/v1",
    "headers": { "Authorization": "Bearer …" }
  },
  "permissions": { "network": ["mcp.example.com"] }
}
```

字段名刻意与 Claude Desktop 的 `mcpServers` 条目一致，粘贴过来就能用。`transport` 省略时按字段推断：有 `command` = stdio，有 `url` = http。

**清单校验期就强制声明对应权限**：stdio 必须 `"process": true`，http 必须把服务器主机写进 `network`。少一项直接拒装。

## 权限 = 自然边界

| 传输 | 需要 | 说明 |
|---|---|---|
| stdio | `process: true` | 子进程以运行时用户身份运行、**拥有完整系统访问权限**——没有 JS 那样的能力沙箱。授权弹窗对它用警示色。只对信任来源授权 |
| http | `network` 覆盖服务器主机 | 与 `vantaloom.fetch` 复用同一套主机白名单规则 |

两者都对**授予快照**执法，不是对清单申请执法。

> ⚠️ **诚实说明：`mcp.cwd` 与 `mcp.env` 今天没有校验。** 边车运行时的同名字段有一整套
> 约束（工作目录必须相对插件安装目录、不许穿越、`env` 键名校验、禁 `VANTALOOM_SIDECAR_`
> 前缀），**MCP 这一侧没有跟上**：一份 mcp 清单可以指定任意绝对工作目录、设置任意环境变量。
> 这不会带来「比 `process` 权限更多」的能力（那个子进程本来就有完整系统权限），但它意味着
> **看清单时不能只看 `command`**——`env` 与 `cwd` 同样是这份清单要你信任的东西。

> ⚠️ **MCP 子进程没有 PID 文件。** 优雅关机（含运行时自更新）会回收它们；**硬杀 API 进程
> 会把它们永久孤儿化**。边车有状态文件 + 启动期孤儿回收，MCP 没有。如果你的服务器持有
> 端口或锁，自己处理好被孤儿化后的重入。

## 动态工具

MCP 的工具是**运行时发现**的（`tools/list` over the wire），不像 JS 在清单里静态声明。所以：

- 宿主优先用服务器报告的工具集；清单里的 `tools[]` 退化为**按工具名的覆盖表**（可覆盖 `risk` / `description` / schema，键 = 服务器侧的工具名）。
- 服务器发 `notifications/tools/list_changed`、或崩溃重连后重新发现，工具集变化**即时**反映到模型工具表。
- 模型面工具名被命名空间化成 `<插件id>__<工具名>`（消毒到 `[A-Za-z0-9_-]`、64 字符上限、超长截断带 hash 尾）。动态工具因此**绝无法冒充**原生工具或兄弟插件的工具。

## 风险映射

MCP 的工具注解自动映射到审批门：

| 注解 | 映射 |
|---|---|
| `readOnlyHint: true` | `safe`（免批） |
| `destructiveHint: true` | `risky`（走审批门） |
| 其余 | `normal` |

注意 `destructiveHint` 在 MCP 规范里**默认是 true**，所以宿主只认**显式**给出的值——否则会把所有工具误伤成高风险。清单的覆盖表可以再上下调。

## 稳定性

姿态与 JS 运行时一致：

- 服务器死掉 = 一条工具错误结果，**绝不炸 run**。
- 下次调用惰性重连，带退避。**不做不透明重试**——服务器可能已经部分执行了。
- 崩溃触发重新发现工具。
- 停用会毒化实例并回收整个进程树（Windows 下走进程树 kill）。

stdio 的 stderr 进日志环并保留短尾供退出诊断——「缺 Node」这类失败一眼可见。缺 `npx`/`uvx`/`python`/`docker` 时会给出按启动器的安装提示。

## 两处宿主增强

- **相对命令按插件目录解析**：`"command": "bin/my-server"` 会先 join 插件安装目录再查找。（系统的 `LookPath` 对含分隔符的相对路径是相对**宿主 cwd** 解析的——不 join 的话打包进来的二进制永远找不到。）
- **注入标准环境**：`VANTALOOM_PLUGIN_ID`、`VANTALOOM_PLUGIN_DIR`（清单里的 `env` 覆盖优先）。

## 从现成配置导入

不想手写清单就直接粘贴：

```bash
curl -X POST http://127.0.0.1:8780/v1/plugins/import-mcp \
  -H 'Content-Type: application/json' \
  -d '{"config":"{\"mcpServers\":{\"filesystem\":{\"command\":\"npx\",\"args\":[]}}}"}'
```

接受三种形状：Claude Desktop 的 `{"mcpServers": {...}}`、VSCode 的 `{"servers": {...}}`、或裸的「名称 → 配置」映射。

每个 server 合成一份清单（id 为 `mcp-<消毒后的名称>`，stdio 自动带 `process` 权限、http 自动把服务器主机写进白名单），逐个安装等待授权。**一个坏条目不阻塞其余**——结果按 server 逐条返回。

UI 上是插件安装弹窗的第三段「MCP 导入」，直接粘贴配置即可。

## 不在 MCP 面上的东西

MCP 运行时**故意不实现**视图动作与 serve 路由：

- 事件发射本来就不在 MCP 的能力面上（它没有会话上下文概念）。
- 因此 MCP 插件不能推视图、不能提供入站路由。要这些就写 JS 插件。

## 跨机器

MCP 的 stdio 子进程始终在**目标机器**上启动，凭据不离开那台机器。插件页可以切换目标机器，所有端点经通用远程代理跨机。对端运行时版本过旧时会给出明确的版本提示，而不是一个说不清的 404。
