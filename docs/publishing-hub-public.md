# Hub 公开仓同步

公开仓 `Vantaloom/Vantaloom-hub-public` 是本仓的**只读镜像**：内容是私有仓 `main` 的
单次提交快照，不携带任何私有仓历史。它存在的意义是对外公开 Hub 源码（服务端 +
Web + 脚本），不是协作入口——issue/PR 仍在私有仓处理。

## 节奏

按 owner 裁定：**没有固定同步频率，有大更新就同步一次。** 每次同步把公开仓 main
整体替换为当时私有仓 main 的一份快照（单条「sync: … @sha」提交，`--force`）。

## 怎么同步

在私有仓根目录、工作区干净时：

```powershell
pwsh ./scripts/publish-hub-public.ps1
# 或指定别的 ref / 提交说明：
pwsh ./scripts/publish-hub-public.ps1 -Ref main -CommitMessage "sync: v0.9 大更新"
```

脚本流程：`git archive` 出工作树 → 推前闸门 → 临时仓单条提交 → `--force` 推
`Vantaloom/Vantaloom-hub-public` 的 `main`。只写公开仓，不部署、不触达生产机。

## 推前闸门（命中即中止，逐项处理后重跑）

- 密钥形态：`.jwt-secret`、`*.pem`、`*.key`、`id_rsa/id_ed25519`、`.env*`、
  `credentials*` 文件名；内容里的私钥块、JWT、常见 token 前缀（`sk-`、`ghp_`、
  `xox*`）。
- 私有主机代号 / 内网痕迹：`vantaloom-remote`、`lavm`、生产 IP、RFC1918 网段、
  `*.internal`。生产公域 `vanta.timefiles.online` 是 Hub 的对外地址，不算在内。
- 大二进制：>2MB 的跟踪文件（插件 `.vtlx` 包是有意随仓分发的，若将来超限须
  单独评估，不直接放行）。

LICENSE 暂不加——需要时由 owner 定。

## 红线

- 公开仓**永远只接快照**，不要把私有仓分支、tag 或 PR 直接推过去。
- 同步前确认要发布的提交已含当时该有的清理（密钥轮转、内部代号收口）。
- 闸门是底线不是替代：新加进仓的密钥类文件先 `.gitignore` + 改名惯例，再靠闸门兜底。
