import { text, type GuideStep } from "./docsTypes"

export const issues: (GuideStep & { id: string })[] = [
  {
    id: "download",
    title: text("为什么没有下载按钮？", "Why is there no download button?"),
    body: text("「安装包暂不可用」表示所选系统和架构还没有可下载的包。确认选择无误后，等对应版本发布。「下载列表加载失败」表示网页没能取到列表，检查网络后刷新页面。", "Package unavailable means there is no download for your selected system and processor yet. Check your selection and wait for a matching release. If the list failed to load, check your connection and refresh."),
    link: { label: text("重新选择系统和架构", "Check the system and CPU"), href: "#docs" },
  },
  {
    id: "startup",
    title: text("浏览器打不开工作台，或提示连接被拒绝", "The workbench won’t open or the connection is refused"),
    body: text("在安装的那台电脑上运行 `vantaloom status`。看到 running 就复制 URL 到浏览器，看到 stopped 就运行下面的命令。还是打不开时，用 `vantaloom logs` 查看最后一条错误。", "On the computer where you installed the app, run `vantaloom status`. If running, open the URL shown. If stopped, use the command below. If it still fails, check the latest error with `vantaloom logs`."),
    code: "vantaloom start --open",
  },
  {
    id: "path",
    title: text("提示找不到命令或 command not found", "Command not found"),
    body: text("先关掉安装前打开的终端，再开一个。还找不到时，进入程序所在文件夹。Windows 用 PowerShell 运行 `.\\vantaloom.exe status`，macOS 和 Linux 运行 `./vantaloom status`。", "Open a new terminal. If the command is still missing, go to the program folder. In Windows PowerShell, run `.\\vantaloom.exe status`. On macOS and Linux run `./vantaloom status`."),
  },
  {
    id: "interrupted",
    title: text("安装到一半断网了，怎么办？", "Setup lost its connection"),
    body: text("如果安装脚本还在下载压缩包，恢复网络后重新运行原命令。如果已经打开程序，保留安装目录，在同一个位置重新启动，等它继续下载缺少的组件。", "If the installer was fetching an archive, reconnect and run the same command again. If the app already opened, restart it from the same folder so it can resume fetching missing components."),
    tip: text("如果提示校验失败，重新从下载页获取和本机匹配的包。", "For a checksum error, download the matching package again."),
  },
  {
    id: "model",
    title: text("模型列表是空的，或发出消息没有回复", "No models appear or messages get no reply"),
    body: text("在「设置 → 模型渠道」展开你的渠道。确认它已启用，「可用模型」里有服务商给的模型 ID。回到对话，从输入框下方选中这个模型。", "Expand your channel in Settings → Model channels. Make sure it is enabled and lists the provider’s model ID. Select that model below the message box."),
    tip: text("提示 401 时检查 API Key 是否有效。提示 404 时对照服务商文档核对协议、接口地址和模型 ID。若只有某个工程看不到模型，检查工程设置里的可用模型。", "For 401, check the API key. For 404, verify the protocol, base URL and model ID with your provider. If only one project is affected, check its model settings."),
    link: { label: text("检查模型设置", "See model setup"), href: "#docs/first-chat" },
  },
  {
    id: "login",
    title: text("无法注册，或原来的账号登不上", "Registration or sign-in fails"),
    body: text("如果页面提示注册已关闭，联系这个 Hub 的管理员开通账号。已有账号请核对原来注册的 Hub 地址，换了网站后，旧账号仍归原网站管理。", "If registration is closed, contact that Hub’s administrator for access. Existing accounts belong to the Hub where you registered. Check the original address before signing in."),
    link: { label: text("查看账号设置", "View account settings"), href: "#docs/history" },
  },
  {
    id: "device",
    title: text("另一台电脑在线，却选不到它", "The other computer is online but unavailable"),
    body: text("先核对两边登录的账号和 Hub 地址。再看设备之间的箭头，应该从你手上的电脑指向要访问的电脑。如果还在等待批准，请在被访问的电脑上确认。", "Check both accounts and Hub addresses. The arrow should point from this computer to the target. Approve any pending request on the target."),
    link: { label: text("按步骤检查两台电脑", "Check both computers"), href: "#docs/connection-ladder" },
  },
  {
    id: "market",
    title: text("插件市场为空，或插件更新后打不开", "Empty plugin market or a broken update"),
    body: text("先清空搜索框并选「全部」，再点「同步」。如果同步报错，检查插件源地址和网络。同步成功仍为空时，确认需要的插件是否已发布、是否支持这台电脑。", "Clear the search, choose All and click Sync. If sync fails, check the source address and connection. If sync succeeds, check whether the plugin is released for this computer."),
    link: { label: text("退回能用的插件版本", "Roll back a plugin"), href: "#docs/ext-user-install/3" },
  },
]
