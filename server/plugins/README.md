# 官方插件托管目录

这里放的是**构建产物**：每个 `.vtlx` 是一个 zip，根部一个 `plugin.json`——
正是本机运行时 `InstallFromURL` 下载后直接打开的那个形状。

Hub 把这个目录原样对外提供：

| 路由 | 内容 |
|---|---|
| `GET /api/plugins` | JSON 索引（免鉴权） |
| `GET /api/plugins/<id>.vtlx` | 那个包的原始字节（免鉴权，就是可粘贴的安装地址） |

网页在 `/plugins`。实现见 `../internal/api/plugins.go`。

## 加一个插件

只需要一步：**把一个 `.vtlx` 放进这个目录**。索引里的每一条（id、名称、版本、
作者、`minHostVersion`、权限、工具、视图、画布节点……）都是从包**自己内部**的
`plugin.json` 读出来的，体积与 sha256 是从文件本身算出来的。没有第二份清单要
同步，因此也没有第二处可以漂移。

打包用仓里的工具（源码在主仓 `examples/plugins/` 或任何插件源目录）：

```bash
cd server
go run ./cmd/vtlxpack -out ./plugins <插件源目录>...
go run ./cmd/vtlxpack -check ./plugins    # 逐个打印 id/版本/体积/sha256
```

输出文件名取自清单里的 `id`，不是源目录名——安装地址里那一段就是 id，两者
必须一致（`-check` 会把不一致报出来）。

打包是**可复现**的：条目按路径排序、时间戳钉死在 zip 纪元。所以内容没变时
重新打包得到的是字节完全相同的文件，`git status` 保持干净，「这个包到底改了
没有」一眼就能看出来。

## 示例插件（examples/）

给写插件的人参考的示例（待办清单、天气查询、VTL 标签画廊、本地生图）放在 **`examples/` 子目录**，
**不进** `/api/plugins`（插件市场与官网插件页都读它，那里只放有实际用途的插件），改由
`GET /api/plugin-examples` 与 `GET /api/plugin-examples/<id>.vtlx` 托管，扩展开发文档最后一节「示例插件」
（`extdocs/examples.md`）指过来。加示例 = 往 `examples/` 放一个 `.vtlx` 并在那一节表格里补一行。

## 市场元数据（market.json，可选）

本体的「插件市场」要分类、标签、适用平台与更新说明。这些**不能**写进 `plugin.json`：
宿主对清单严格解码，多一个键旧版本运行时就拒装。所以它们放在包根部单独的
`market.json` 里（对宿主只是包里的一个普通文件）：

```json
{
  "category": "自动化",
  "tags": ["桌面"],
  "platforms": ["windows"],
  "summary": "一句话介绍",
  "homepage": "https://…",
  "changelog": [{ "version": "1.0.0", "notes": "…" }]
}
```

没有它的包照样上架：分类按清单内容推（模型渠道 / 专家智能体 / 设计画布 / 视图与面板 /
工具 / 其他），其余留空。`market.json` 坏了包照样能装，问题写进索引条目的 `warning`。
按 id 查单条：`GET /api/plugins/by-id/<id>`（本体检查更新用）。

## 校验和

索引里每个包都带 `sha256`，是 Hub 从文件内容当场算出来的。

⚠️ **本机运行时今天并不校验它。** 插件安装没有签名、没有校验和比对、没有来源
白名单（对外文档 `../internal/api/extdocs/capabilities.md` 的「包签名验证」一行
逐字写着这一点）。这里发布 sha256 是为了让人能在装之前手工核一遍，以及为将来
接上校验留好位置——**别把「索引里有 sha256」读成「宿主验了签」**。

## 部署

这个目录**不随代码发布上传**（`deploy-hub.ps1` 的 payload 只有 `hub.exe` 和
`web/`），与 `../skills` 同性质：盒子上的 `C:/Vantaloom-hub/hub/plugins` 是独立
状态目录，需要更新时显式 `scp` 上去。步骤见私有运维手册（不随公开仓分发）。

## 当前托管的包

分两类。

### 一、示例插件（主仓 `examples/plugins/`）

挑的是能把扩展系统**不同的能力面**各演示一遍的那几个，且都不依赖本机预装任何
东西就能跑起来：

| 包 | 演示什么 |
|---|---|
| `dev.vantaloom.todo-demo.vtlx` | 插件私有存储 + VTL 表单/逐行动作 + 工具与视图联动 |
| `dev.vantaloom.hello-weather.vtlx` | `network` 出网（按主机白名单）+ VTL 图表/表格/表单 |
| `dev.vantaloom.vtl-gallery.vtlx` | VTL 全部标签的活样本（写视图时照着抄语法） |
| `lean-mode.vtlx` | `contributes`（每轮上下文块 / 工具尾注）+ 斜杠命令 + 专家预设，**零权限** |
| `dev.vantaloom.local-imagegen.vtlx` | 画布自定义节点：longRunning 三段式、四类参数、图片进出口 |

### 二、模型渠道插件（主仓 `plugins/`，第一方可选插件**不是示例**）

0.16.63 起宿主里**不再内置任何一条模型渠道**。原来内置的 NUG 与 Codex 各自变成
一个插件，托管在这里——**用户就是从这里拿更新的**，不放上来等于这两条渠道在
下线之后没有后续。

| 包 | 是什么 |
|---|---|
| `nug-channel.vtlx` | NUG 网关渠道。sidecar 起一个本机服务**自己当上游**，私有协议与按请求现算的头都在插件进程里 |
| `codex-channel.vtlx` | Codex（ChatGPT）官方渠道。在上面再演示一件事：**渠道卡里的登录流**（设备码 OAuth 走 `channel` surface 的 VTL 视图） |

⚠️ 这两个都申请 `modelProvider` 权限，那是 **critical** 等级：**这条渠道上每一次
请求的完整内容都经过插件**。授权卡上写着这件事，托管它们不改变这一点——
它们是第一方的，但用户装的时候仍然要读那张卡。
`codex-channel` 还**代持一份 ChatGPT 的 access + refresh token**，那是
`modelProvider` 之外的另一件事，写在它自己的 `description` 里。
