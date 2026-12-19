# Vantaloom Hub 自建版

Hub 为自己的电脑提供账号、设备目录、连接信令和插件分发。新实例从空数据库启动。第一次运行请先在本机创建管理员，确认注册设置，再开放对外访问。

## 从源码启动

准备 Go 1.25 或更高版本、Node.js 24 和 pnpm。在仓库根目录运行下面的命令。

```bash
pnpm -C web install --frozen-lockfile
pnpm -C web build
cd server
go test ./...
go run . -addr 127.0.0.1:9802 -db ./hub.db -web ../web/out
```

1. 在服务器本机打开 http://127.0.0.1:9800 ，按提示绑定验证器。这是本机运维台。
2. 打开 http://127.0.0.1:9802 ，注册自己的账号。空库默认允许注册，第一个用户成为管理员。验证登录后回运维台决定是否继续开放注册。
3. 在运维台配置站点监听地址、反向代理、邮件和搜索服务。对外使用 HTTPS。工作台登录时填写你部署的站点地址。每次重启使用同一个数据目录。备份时保留数据库、运行配置及配套密钥。

## 桌面下载

默认从 [GitHub Releases](https://github.com/Vantaloom/Vantaloom-releases/releases) 获取桌面安装包。要自行托管，设置 `HUB_RELEASES_DIR` 为版本目录的父路径，`HUB_DESKTOP_ORIGIN` 为对外的 HTTPS 地址。首次将 `stable` 写成 `off`。上传完整版本到 `vX.Y.Z.incoming`，使用 Python 3.11 以上版本在 Linux 上激活。

```bash
python3 scripts/activate-desktop.py "$HUB_RELEASES_DIR" v1.0.0 --from-tag off --sha256 "$MANIFEST_SHA256" --origin http://127.0.0.1:9802
```

用实际版本和发行方提供的 release.json 摘要替换示例值。再次更新时用当前版本替换 `--from-tag off`。保留旧目录，方便用户续传。
