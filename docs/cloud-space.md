# Hub 云空间（Cloud Space）— relay-only v1

让用户在官网用**浏览器**打开并操作自己名下、且主动开放进云空间的某台本机运行时。
本版是**中继模式**：数据面由 Hub 居中转发（机器在线 + Hub 可达就一定能用）。

> 完整架构设计稿在主仓 `docs/hub-cloud-space-design.md`。本文是 Hub 侧的实现说明与运维/自建须知。

## 默认全关，三层门

1. **账号级开通（仅管理员）**——默认关。只有管理员能为某个用户开通云空间
   （控制台 `/dashboard/admin/cloud-space`，或 `PUT /api/admin/cloud-space/grants/{userId}`）。
2. **机器级开放（属主自己点）**——默认关。开通了账号也要机器属主在**本机客户端**里
   显式开放这一台（`PUT /api/machines/{id}/cloud-space {optIn}`，客户端 UI 在主仓）。
3. **会话令牌（一机一人、短 TTL、可吊销）**——用户点机器时 `POST /api/cloud-space/launch`
   现铸一枚令牌，在**云空间独立源**的 `/_cloudspace/enter?t=<令牌>` 落地后换成只属于那个源的
   `HttpOnly` cookie，令牌从 URL 302 抹掉。**链接只能落地一次**：落地时换一枚新令牌进 cookie，
   链接里那枚随即作废（泄进日志 / 历史也换不出第二个会话）。并发会话到了上限时，新打开的
   顶替最旧的（关掉标签页不会结束会话，拒绝就等于把人锁在门外直到会话过期）。

停用 / 撤销开放 / 删机器 / 删用户都会立即吊销相关会话并断掉机器的数据面隧道。

## 独立源（`HUB_SPACE_HOST`）

机器的整套前端经 Hub 反代出来，**必须住在一个与控制台不同的源上**（例如控制台在
`hub.example.com`，云空间在 `cloud.example.com`）：

- 同源 = 机器页面与 Hub 控制台共享源（同源请求、浏览器存储里的 Hub 登录态），机器端的任何一段
  脚本都能以用户身份调 Hub 的 API；
- 机器前端的静态资源与接口一律按**根路径**引用，挂在控制台的某个前缀下加载不起来。

所以 Hub 按请求的 `Host` 分两面（只看 `Host`，不信 `X-Forwarded-Host`）：

| 请求打在 | 行为 |
| --- | --- |
| `HUB_SPACE_HOST` | 只有云空间：Hub 自己只占 `/_cloudspace/enter`（令牌换 cookie），其余**每一条路径**（含 `/api/`、`/v1/`）验 cookie 后原样反代给会话绑定的那台机器；无 cookie / 已吊销一律 401。不带控制台 API 的 CORS 放行头 |
| 其他（控制台） | 照旧服务控制台与 API；`/space`、`/space/*` 只给一句指路的话，**从不反代机器页面** |

会话 cookie：不写 `Domain`（只在独立源这个主机上带）、`Path=/`、`HttpOnly`、`SameSite=Strict`、
HTTPS 下 `Secure` 且名字带 `__Host-` 前缀（同一注册域下的兄弟子站没法往父域上种同名 cookie）；
机器回的 `Set-Cookie` 与 `Access-Control-*` 一律不转给浏览器。

**来源闸门**：独立源与同一注册域下的其它子站「同站」，`SameSite` 挡不住它们。所以独立源上
`Sec-Fetch-Site` 为 `same-site` / `cross-site` 的请求只放行顶层导航（`GET` / `HEAD` 打开文档），
改状态的方法（`POST` / `PUT` / `PATCH` / `DELETE`）还必须带独立源自己的 `Origin`。机器回的响应一律收成
`Cache-Control: private`（并剥掉 `CDN-Cache-Control` 一类 CDN 专用头）——CDN 按扩展名缓存、
缓存键不含 cookie，不这样做私人文件会被边缘缓存、免 cookie 可取。`HUB_SPACE_HOST` 写主机名即可
（不写端口时请求上的端口忽略）；值非法时启动日志报 `DISABLED`，按没配处理。

## 诚实边界（必须让用户知道）

中继模式下 Hub 终结浏览器的 TLS、再向机器重放，**这一跳在 Hub 上是明文**。这与原生操控端
（端到端 mTLS、Hub 只见密文）本质不同。所以：

- 控制台的用户页与管理页都常驻一条说明，不给虚假安全感。

权限与在机器上操作一样：每个会话按它自己的权限档运行，远程照常切档、改设置。只有改这台
机器的 Hub 登录、在云空间里关掉开放这两件要回到机器上做——它们会切断远程正在用的这条连接
（机器侧执法）。

## 自建 / 隐私敏感部署：如何保持关闭

**什么都不用做——默认就是关的。** 没有管理员为任何用户开通（`cloud_space_grants` 为空或
`enabled=0`），就无法对任何人铸令牌，云空间事实上不存在。**不设 `HUB_SPACE_HOST`** 时数据面
根本不对外（launch 直接报错、一个会话都不铸）。要彻底不提供这个入口，两条做到任意一条即可。
机器侧的 cloudbridge 客户端也只有在机器属主开放后才会连上。

## 数据面：cloudbridge 隧道

机器开放后向 Hub 常驻一条多路复用 WS 隧道（`GET /api/cloudbridge/connect?machineId=…`，
JWT + 属主 + 已开放；绑定到某台机器的令牌——一次性接入码接入的机器——只能给它自己接），独立源上的反代把浏览器的 HTTP/SSE 请求按 streamID 派进去、把响应
（含流式）即时回传。线协议（JSON 文本帧）详见 `server/internal/cloudbridge/cloudbridge.go`
文件头。本版实现 REST 与 SSE；机器侧客户端在**主仓**（`apps/api/internal/cloudspace`）。

**两条入口**（Vantaloom#223）：同一个处理器既挂在常规地址上（经 Cloudflare），也挂在中继的
**直连监听**上（公网 TCP 443，自签证书、机器按 overlay 配置下发的 `relaySpki` 钉扎）。新机器
先拨直连、拨不通回落常规地址。原因：官方 Hub 的 Cloudflare ↔ 后端那一段经中转链路，又窄又会
整条断，而云空间的每个字节都要过它两次（机器 → Hub、Hub → 浏览器）；机器那一半走直连就不再
挤在里面。直连监听前面没有任何中间件，处理器本来就自己鉴权。

**流控两层**：隧道级 `ack`（Hub 读到的累计字节，管 CDN 边缘缓冲）+ 逐流 `sack`（写给浏览器的
累计字节 / 帧数）。机器走直连之后比浏览器那一段快一个数量级，只有隧道级的话，读到的数据会堆满
这条流的事件缓冲（256 帧）然后整条流被断掉——大文件下载必断。Hub 在升级响应头
`X-Vantaloom-Cloudbridge: stream-ack` 声明支持，机器据此给每条流单独一个窗口；慢的那条只卡它自己。

**中途出错必须中止连接**：响应头里没有长度（逐跳头剥掉了），正常收尾就是完整的 chunked 结尾，
浏览器会把半截文件当成完整的。所以头发出之后隧道断了 / 流溢出 / 机器报错，一律
`panic(http.ErrAbortHandler)`（日志 `[cloudbridge] stream … cut mid-response`）。

Hub 在每个代理请求上注入它为这次会话背书的身份（浏览器自带的 `X-Vantaloom-*` 一律先剥掉；
机器认「这是远程操作者」靠的是请求从隧道进来，不靠这些头）：

| 头 | 含义 |
| --- | --- |
| `X-Vantaloom-Cloud-Space: 1` | 这是一条云空间代理请求 |
| `X-Vantaloom-Cloud-Space-User` | 被授权的用户 id |
| `X-Vantaloom-Cloud-Space-Session` | 会话 id |
| `X-Vantaloom-Cloud-Space-Machine` | 目标机器 id |

## 阶段 2：浏览器直连（Vantaloom#224，机器侧已实现，Hub 无改动）

信令走中继本身：浏览器把 WebRTC offer 作为一条普通的云空间请求经 Hub 发到机器
（`/v1/cloud-space/rtc/offer`），机器回 answer。所以 Hub 不需要撮合 SDP / ICE，准入天然由
Hub 的会话 cookie 背书；直连上的请求身份在建立时由机器定死。会话被吊销时，浏览器每分钟经
中继的续命请求会被 Hub 拒掉，机器 5 分钟没收到续命就关掉直连。STUN 用 Hub 已有的观测点
（overlay 配置的 `stunAddrs`）。下面这段是当初的设计接缝，留作史料。

### 原接缝说明

浏览器↔机器的 WebRTC 直连升级（绕开 Hub 中继省带宽）在本版刻意不做，接缝与下一期的
落点见 `server/internal/cloudbridge/cloudbridge.go` 的 `UpgradeSeam`。中继模式是永远的地板。

## 相关端点一览

- 管理员：`GET/PUT /api/admin/cloud-space/grants[/{userId}]`、`GET /api/admin/cloud-space/audit`
- 用户：`GET /api/cloud-space/status`、`GET /api/cloud-space/machines`、`POST /api/cloud-space/launch`
- 机器：`PUT /api/machines/{id}/cloud-space`、`GET /api/cloudbridge/connect`（WS）
- 独立源（`HUB_SPACE_HOST`）：`GET /_cloudspace/enter?t=`（令牌落地），其余任意路径（反代给机器）
- 控制台：`/space`、`/space/*`（只给指路页，不反代）
