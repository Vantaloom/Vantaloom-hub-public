---
title: 工程面板与托管进程
slug: panels
description: 在工程侧栏加一个按钮、里面放你自己的网页；宿主桥、设计风格、托管进程与 agent 交接
category: 贡献面
order: 85
---

# 工程面板与托管进程

Vantaloom 0.23.10 起，插件可以在**工程侧栏的图标行**（「概览」「信箱」那一排）里加一个按钮。点进去是你自己的网页，嵌在 iframe 里：可以是包里的一个静态目录，也可以是你 sidecar 起的 web 服务。

典型用途：一个「MC 开服」插件。agent 在工程里帮用户把 Minecraft 服务器跑起来，然后把服务器进程**交给你的面板**；之后用户在面板里看日志、敲控制台命令、启停服务器，agent 也照样能用工具控制它。服务器长期开着，Vantaloom 重启后自动拉起。

## 三条定调

1. **逐工程启用。** 装了插件不等于每个工程都多一个按钮。用户要在「工程设置 → 扩展 → 插件面板」里给某个工程打开，那个工程里才出现。面板拿到的上下文（工程、工作区文件夹、用户填的面板参数）也只属于那个工程。
2. **iframe 不同源。** 页面跑在**无同源沙箱**里（opaque origin），因此：
   - 读不到 Vantaloom 的 cookie、localStorage 和 IndexedDB；
   - 调不动 Vantaloom 的本地 API；
   - 开不了新窗口，也带不走顶层页面。

   你需要的东西全部经宿主桥拿（见下文 SDK）。凭据是 iframe 地址里的一次性**面板令牌**，它只放行这一个插件在这一个工程里的面板。
3. **页面里的链接只在面板内部跳转。** `<a target="_blank">`、`window.open`、`target` 不是 `_self` 的表单，都会被改成在面板里打开。真要在系统浏览器里打开时用 `vantaloom.openExternal(url)`。

## 清单

```json
{
  "id": "dev.acme.mc-server",
  "version": "1.0.0",
  "name": "MC 开服",
  "minHostVersion": "0.23.10",
  "runtime": "js",
  "entry": "index.js",
  "permissions": { "managedProcesses": true },
  "panels": [
    {
      "id": "server",
      "title": "MC 开服",
      "icon": "icon.svg",
      "description": "管理本工程的 Minecraft 服务器",
      "source": { "static": "web" },
      "config": [
        { "key": "serverDir", "label": "服务器目录", "type": "folder" },
        { "key": "memory", "label": "内存", "type": "select", "options": ["2G", "4G", "8G"], "default": "4G" }
      ]
    }
  ]
}
```

| 字段 | 必填 | 约束 |
|---|---|---|
| `panels[].id` | 是 | 插件内唯一；小写字母、数字、`-`、`_`，≤32 字 |
| `panels[].title` | 是 | ≤20 字；按钮的悬停提示与页面标题 |
| `panels[].icon` | 是 | 包内一个 `.svg` 的相对路径。按钮里用 CSS mask 画成**单色**（取侧栏当前文字色），所以只有形状有意义，颜色会被忽略 |
| `panels[].description` | 否 | 工程设置里那一行的说明 |
| `panels[].source.static` | 二选一 | 包内目录，入口是 `index.html`。没有扩展名的路径回 `index.html`（单页应用的前端路由可用） |
| `panels[].source.sidecar` | 二选一 | 以 `/` 开头的路径前缀，只能用于 `runtime: "sidecar-http"`。宿主把面板请求反向代理到你子进程的端口上 |
| `panels[].config[]` | 否 | ≤16 个参数，类型为 `string`、`number`、`boolean`、`select`（必须有 `options`）、`folder`（工作区里的目录）。用户在工程设置里填写，值随上下文交给页面 |

- 每个插件最多 4 个面板。
- **声明了 `panels` 就必须写 `minHostVersion`**（至少 `0.23.10`），否则拒装。老版本运行时会报「未知字段 panels」，用户无从下手。

## 页面怎么写

宿主会往你返回的**每个 HTML 文档**的 `<head>` 最前面注入两行：

```html
<link rel="stylesheet" href="__vantaloom/theme.css">
<script src="__vantaloom/sdk.js"></script>
```

路径是相对的，所以子目录里的页面同样可用。如果你的 HTML 里已经自己引用了 `__vantaloom/` 下的东西，宿主就不再注入。

- 你自己的样式写在后面，覆盖默认值即可。
- sidecar 来源的 HTML 响应同样会被注入，前提是没有被压缩：宿主转发时已经去掉了 `Accept-Encoding`。

最小的面板：

```html
<!doctype html>
<html><head><meta charset="utf-8"><title>MC</title></head>
<body class="vtl-page">
  <h1 class="vtl-title">服务器</h1>
  <button class="vtl-btn vtl-btn-primary" id="start">启动</button>
  <script>
    vantaloom.context().then(ctx => console.log(ctx.project.title, ctx.config));
  </script>
</body></html>
```

### 沙箱里不能用的东西

| 不能用 | 改用 |
|---|---|
| `localStorage` / `sessionStorage` / IndexedDB / cookie | `vantaloom.storage`（这个面板在这个工程里的键值存储，≤256KB），或者你 sidecar 自己存 |
| `fetch` Vantaloom 的 `/v1/...` | `vantaloom.api()` 与 `vantaloom.processes.*`（宿主桥）；别的需求放到你的 sidecar 里做 |
| `window.open` / 新标签页 | 面板内跳转（默认行为）；明确要外部浏览器时用 `vantaloom.openExternal` |
| WebSocket 连 sidecar | 宿主的面板代理不升级 WebSocket。实时数据请用 **SSE**（`text/event-stream`，宿主逐块转发不缓冲）或轮询 |

页面对**自己面板根下**的请求（静态资源、你 sidecar 的接口、宿主桥）都可以用相对地址，它们从无同源沙箱发出，会带 `Origin: null`。宿主对令牌路径回 `Access-Control-Allow-Origin: *`，所以你什么都不用做。sidecar 自己设的 CORS 头和 `Set-Cookie` 会被宿主去掉。

## 宿主桥 SDK（`window.vantaloom`）

| API | 说明 |
|---|---|
| `context(): Promise<Context>` | 当前上下文（见下）。iframe 载入时宿主就会推过来 |
| `on(event, fn)` | `"context"`：任何字段变化都触发。`"theme"`：明暗或主题名变化。`"resize"`：面板尺寸变化。返回取消函数 |
| `api(path, init?)` | 调宿主桥接口（相对 `__vantaloom/api/`），JSON 进出，失败抛带 `status` 的 Error。`api("host")` 返回宿主信息 `{version, platform, arch, features}`，用来做特性探测（0.23.20 之后的版本） |
| `processes.list()` | 本工程里**归这个插件**的托管进程 |
| `processes.create(spec)` | 新建并启动。`spec`：`name`、`command`、`cwd`、`stopInput`、`keepAlive`（默认 true）、`autoRestart`、`env` |
| `processes.get(id)` / `update(id, patch)` / `remove(id)` | 查 / 改（改命令要重启才生效）/ 停止并删除（日志一并删） |
| `processes.start(id)` / `stop(id)` / `restart(id)` | `stop` 有 `stopInput` 时先把它写进控制台，等进程自己退出，超时才杀整棵进程树 |
| `processes.input(id, text)` | 往控制台写一行 |
| `processes.logs(id, {after, tail, limit})` | 读日志行 `{seq, stream, text, at}`，`stream` 为 `stdout`、`stderr`、`input` 或 `system` |
| `processes.stream(id, onLine, onStatus?, after?)` | 实时订阅（SSE）：先补 `after` 之后的行，再推新行，状态变化推 `onStatus`。返回关闭函数 |
| `storage.get(key)` / `set(key, value)` / `remove(key)` | 这个面板在这个工程里的小存储 |
| `navigate(url)` | 在面板内部跳转 |
| `openExternal(url)` | 在系统浏览器里打开（只放 http/https） |
| `toast(message, kind?)` | 在 Vantaloom 里弹提示，`kind` 为 `info`、`success`、`warning` 或 `error` |

`Context` 的形状：

```ts
{
  project: { id, title, summary, folders: [{ uri, path }], hosts: string[] },
  panel:   { pluginId, pluginName, panelId, title },
  config:  { [key]: string },          // 用户在工程设置里填的面板参数（缺省值已补齐）
  machine: { id, hostname, os, arch }, // 面板所在（工程所在）的机器，不一定是正在看的这台
  capabilities: { managedProcesses: boolean },
  theme: "light" | "dark",
  themeName: string,                   // "default" | "jelly" | …
  tokens: { [name]: string },          // 当前主题的设计令牌实际值（见下）
  size: { width, height },             // 面板可用尺寸（CSS 像素）
  viewer: { mobile: boolean, remote: boolean, locale: "zh-CN" }
}
```

- `folders[].path` 是这台机器上的本地路径；不在这台机器上的文件夹 `path` 为空。
- `viewer.remote = true` 表示用户是从另一台机器（控制端）看这个面板，同一个面板此时经跨机代理显示。

## 设计风格体系

想让面板看起来像 Vantaloom 本体的一部分，就**只用变量，不写死颜色**。

### 设计令牌

`theme.css` 定义了与本体同名的变量（加前缀 `--vtl-`）。宿主会把**当前主题实际在用的值**推过来覆盖它们：用户切明暗、换果冻主题时，面板跟着变，不用重载。

| 用途 | 变量 |
|---|---|
| 底色 / 正文 | `--vtl-background`、`--vtl-foreground` |
| 卡片 / 浮层 | `--vtl-card`、`--vtl-card-foreground`、`--vtl-popover`、`--vtl-popover-foreground` |
| 主按钮 | `--vtl-primary`、`--vtl-primary-foreground` |
| 次要 / 弱化 | `--vtl-secondary`、`--vtl-muted`、`--vtl-muted-foreground`、`--vtl-accent`、`--vtl-accent-foreground` |
| 状态色（底 / 字） | `--vtl-success` + `--vtl-success-ink`、`--vtl-warning` + `--vtl-warning-ink`、`--vtl-info` + `--vtl-info-ink`、`--vtl-destructive` |
| 线 / 输入框 / 焦点环 | `--vtl-border`、`--vtl-input`、`--vtl-ring` |
| 圆角 | `--vtl-radius`（控件）；卡片用 `calc(var(--vtl-radius) + 4px)` |
| 字体 | `--vtl-font-family-sans`、`--vtl-font-family-mono` |
| 字号阶梯 | `--vtl-font-size-caption`（11px）、`-body`（13px，正文）、`-body-lg`、`-title`（16px）、`-display`、`-code` |
| 控件高度 | `--vtl-density-control-height`（32px） |
| 动效 | `--vtl-motion-duration-quick`（150ms）、`--vtl-motion-ease-standard` |
| 投影 | `--vtl-elevation-raised` |

明暗由 `<html data-theme="light|dark">` 表达（SDK 自动设置），暗色细节写在 `:root[data-theme="dark"]` 下。首屏不闪：iframe 地址里带着 `vtl-theme=dark|light`，SDK 一加载就先按它设置。

### 现成的类

不想自己写样式时可以直接用：

- 布局：`.vtl-page`（16px 内边距的纵向页面）、`.vtl-row`（横排，间距 8px）、`.vtl-grow`
- 文字：`.vtl-title`、`.vtl-caption`、`.vtl-muted`
- 容器：`.vtl-card`、`.vtl-console`（等宽的日志框）
- 按钮：`.vtl-btn`、`.vtl-btn-primary`、`.vtl-btn-danger`
- 表单：`.vtl-input`、`.vtl-select`、`.vtl-textarea`
- 徽标：`.vtl-badge`，以及 `-success`、`-warning`、`-danger`、`-info` 四种状态

### 写法约定（本体自己也遵守）

- **正文 13px，标题 16px，说明 11px**，不要另起一套字号。
- 状态只用 success / warning / destructive / info 四种语义色，不直接写红绿色值。
- **一个页面最多一个主按钮**（`.vtl-btn-primary`），其余用普通按钮。危险操作（删除）用 `.vtl-btn-danger` 并二次确认。
- 动效只用 150ms 一档，别做弹跳。
- 中文界面，按钮写动词（「启动」「停止」），不写「确定」。
- **窄屏要能用**：面板会出现在手机上和分屏的窄栏里。监听 `vantaloom.on("resize")` 或写 `@media (max-width: 640px)`，把侧栏叠到上方。

## 托管进程

托管进程是宿主替工程看管的**长期进程**，与 agent 的后台命令不同：

| | 后台命令（`vantaloom_shell` background） | 托管进程 |
|---|---|---|
| 属于 | 派它的会话 | 工程（以及管理它的插件面板） |
| 控制台输入 | 没有 | 有（`input`） |
| 日志 | 那次命令的输出 | 环形缓冲（4000 行）+ 落盘日志文件，随时回看、实时订阅 |
| 会话 / run 结束 | 照跑，但只有那个会话管得了 | 不受影响 |
| Vantaloom 重启 | 没了 | `keepAlive` 的自动拉起（并回收上次没退干净的孤儿进程） |
| 停止 | 杀进程 | 先写 `stopInput`（例如 `stop`）等它自己退出，超时才杀整棵进程树 |
| 意外退出 | — | `autoRestart` 时自动重启，10 分钟内最多 5 次 |

面板管托管进程要申请 **`managedProcesses`** 权限（授权弹窗里是醒目的一项：进程以用户身份运行，等同于执行任意命令）。约束如下：

- 面板**只看得见、管得了本工程里归自己的进程**（`pluginId` 是自己）。看不到别的插件的进程，也看不到别的工程的进程。
- 工作目录限制在工程的工作区文件夹里。相对路径按第一个本机工作区文件夹解析，工作区之外的绝对路径一律拒绝。
- 命令用的是与 agent 的 `vantaloom_shell` 同一种 shell（Windows 上是 PowerShell，其他平台是 `sh`），每次启动都重新取 PATH。

### agent 怎么把进程交给你的面板

agent 有一个内置工具 `vantaloom_process`。工程里启用了你的面板，agent 每轮都会看到一段「本工程启用了这些插件面板 / 有这些托管进程」的说明，所以它知道可以交接：

- `start`：新建并启动，带上 `plugin: "<你的插件 id>"` 就直接交给你。
- `adopt`：把一条正在跑的**后台命令**迁成托管进程。后台命令没有控制台输入，进程句柄也转不了手，所以这是一次**重启**：先停掉原命令，再以同样的命令行和目录托管启动。agent 会如实告诉用户。
- `assign`：把已有的托管进程交给你的面板。**不重启**。
- 交接之后 agent 照样能用 `input`、`logs`、`stop`、`restart` 控制它。你的面板和 agent 管的是同一个进程，两边都是一等公民。

跑在 Vantaloom 之外的进程（用户自己在终端里起的）没有控制台管道，接管不了。agent 会先停掉它，再以托管方式启动。

agent 起的托管进程在审批上与直接执行命令同级：`start` 的命令和 `input` 写进控制台的那一行，都按「跑这条命令」分级、过会话禁止命令清单，并进命令调用表。

## sidecar 来源

`runtime: "sidecar-http"` 的插件可以把面板指向自己子进程上的一个路径前缀：

```json
{ "id": "dash", "title": "看板", "icon": "icon.svg", "source": { "sidecar": "/ui" } }
```

面板地址下的一切请求，宿主都原样（方法、query、请求体）转给 `http://127.0.0.1:<端口>/ui/<剩余路径>`。转发时：

- 去掉 `Cookie`、`Authorization`，加上 `X-Vantaloom-Project: <工程 id>` 与 `X-Vantaloom-Panel: <面板 id>`；
- 去掉响应里的 `X-Frame-Options`、`Set-Cookie` 与 CORS 头；
- 逐块转发，不缓冲（SSE 可用）；
- 后台进程还没就绪时，面板显示「插件的后台进程还没就绪」，按钮置灰。

你的 sidecar 要访问 Vantaloom 本身（读会话、管托管进程）时，走的是插件已有的通道（`api` 授权 + `/v1/managed-processes`），不是面板令牌。

## 跨机器

**面板跟着工程走**：工程建在哪台机器上，面板就由那台机器上安装的插件提供，托管进程也跑在那台机器上。

- 用户从另一台机器（或手机控制端）打开这个工程时，侧栏按钮、工程设置里的开关、面板页面都经跨机代理连到工程所在的机器。
- 面板令牌在那台机器上签发、在那台机器上校验，控制端只负责转发。
- `context.machine` 是面板所在的机器，`context.viewer.remote` 表示用户是不是从别处在看。

所以一个「开服」插件只需要装在跑服务器的那台机器上，在哪里看都一样。

## 参考实现

[示例插件](examples.md)里的**服务器控制台**（`dev.vantaloom.server-console`）是一个完整可用的纯静态面板，可以照着写：

- 托管进程的新建、启动、停止、重启和删除；
- 实时日志流；
- 带历史的控制台输入；
- 用面板参数预填启动命令、目录和停止命令；
- 窄屏布局。
