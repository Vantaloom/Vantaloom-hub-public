import { text, type Guide } from "./docsTypes"

const desktop = text("回到下载页", "Back to downloads")
const openWorkbench = text(
  "浏览器会自动打开工作台。没打开时，运行下面的命令。Status 显示 running，就把 URL 那一行的地址复制到浏览器。显示 stopped 时，回到上一步，运行启动命令。",
  "The workbench opens in your browser. If it doesn’t, run the command below. If Status says running, open the URL it prints. If stopped, use the start command in the previous step.",
)
const download = { label: desktop, href: "#docs" }
const status = text("打开工作台", "Open the workbench")

export const installations: Guide[] = [
  {
    slug: "install-windows",
    title: text("安装 Windows 版", "Install on Windows"),
    next: "first-chat",
    steps: [
      {
        title: text("查一下电脑的系统类型", "Check your system type"),
        body: text(
          "按 `Win + I`，打开「系统 → 系统信息」，找到「系统类型」。写着 x64 就选 **x64**，写着 ARM 就选 **ARM64**。",
          "Press `Win + I` and open System → About. Under System type, choose **x64** for x64-based processors or **ARM64** for ARM.",
        ),
        tip: text("如果你已经装过，先运行 `vantaloom status`，记下 Root 后面的路径。确认安装位置时会用到。", "Already installed? Run `vantaloom status` and note the Root folder. Use it to check your installation folder."),
        link: download,
      },
      {
        title: text("在 PowerShell 里安装", "Install with PowerShell"),
        body: text(
          "在下载页选 Windows。看到安装命令后，点「复制」。打开开始菜单，搜索 PowerShell，打开后粘贴命令，按回车。等安装窗口提示完成。**如果选的是 ZIP 下载**，先完整解压，在解压后的文件夹里打开 PowerShell，运行下面的命令。",
          "Choose Windows on the download page. When the install command appears, copy it. Open PowerShell from Start, paste the command, press Enter and wait for setup to finish. **For ZIP downloads**, extract everything and run the command below in PowerShell from the extracted folder.",
        ),
        tip: text("默认装到 `D:\\Vantaloom`。没有 D 盘时，按 Win + R 输入 `%LOCALAPPDATA%\\Vantaloom` 就能找到它。", "The default is `D:\\Vantaloom`. Without a D drive, open `%LOCALAPPDATA%\\Vantaloom` via Win + R."),
        code: ".\\vantaloom.exe start --open",
        link: download,
      },
      {
        title: status,
        body: openWorkbench,
        code: ".\\vantaloom.exe status",
      },
    ],
  },
  {
    slug: "install-macos",
    title: text("安装 macOS 版", "Install on macOS"),
    next: "first-chat",
    steps: [
      {
        title: text("确认 Mac 用的芯片", "Identify your Mac chip"),
        body: text("点屏幕左上角的苹果菜单，打开「关于本机」。看到 Apple M 系列就选 **ARM64**，看到 Intel 就选 **x64**。", "Choose About This Mac from the Apple menu. Pick **ARM64** for Apple M series chips, or **x64** for Intel."),
        link: download,
      },
      {
        title: text("用终端完成安装", "Install in Terminal"),
        body: text("在下载页选 macOS，复制安装命令。按 `⌘ + 空格`，搜索「终端」。粘贴命令后按回车，完成后重新开一个终端窗口。**如果下载的是压缩包**，先解压，在解压目录运行下面的命令。", "Choose macOS and copy the install command. Press `⌘ + Space` and search for Terminal. Paste and press Return. Open a new Terminal window after setup. **For archive downloads**, extract the archive and run this in the extracted folder."),
        tip: text("在访达按 `⌘ + Shift + G`，粘贴 `~/Library/Application Support/Vantaloom` 可以找到默认安装位置。", "In Finder, press `⌘ + Shift + G` and enter `~/Library/Application Support/Vantaloom` for the default folder."),
        code: "./vantaloom start --open",
        link: download,
      },
      {
        title: status,
        body: openWorkbench,
        code: '"$HOME/Library/Application Support/Vantaloom/vantaloom" status',
      },
    ],
  },
  {
    slug: "install-linux",
    title: text("安装 Linux 版", "Install on Linux"),
    next: "first-chat",
    steps: [
      {
        title: text("在终端查看处理器类型", "Check the CPU in a terminal"),
        body: text("在准备安装的电脑上运行下方命令。结果是 `x86_64` 就选 **x64**，`aarch64` 或 `arm64` 就选 **ARM64**。", "Run this on the target computer. Choose **x64** for `x86_64` or **ARM64** for `aarch64` or `arm64`."),
        code: "uname -srm",
        link: download,
      },
      {
        title: text("用自己的账号安装", "Install as your normal user"),
        body: text("在下载页选择 Linux，复制安装命令，在终端粘贴并回车。脚本需要 Bash 和 curl，会把程序装在你的用户目录里。**如果下载的是压缩包**，先解压，在解压目录运行下面的命令。", "Choose Linux and paste the installation command into your terminal. The script uses Bash and curl and installs in your user directory. **For archive downloads**, extract the archive and run this in the extracted folder."),
        tip: text("默认位置是 `~/.local/share/vantaloom`。如果设置过 XDG_DATA_HOME，就在那个目录下找 vantaloom。", "The default is `~/.local/share/vantaloom`. If XDG_DATA_HOME is set, look for vantaloom there."),
        code: "./vantaloom start --open",
        link: download,
      },
      {
        title: status,
        body: openWorkbench,
        code: "~/.local/bin/vantaloom status",
        tip: text("脚本会在 `~/.local/bin` 建立快捷方式。用解压版时，在解压目录运行 `./vantaloom status`。", "Setup creates a link in `~/.local/bin`. For a portable copy, run `./vantaloom status` in the extracted folder."),
      },
    ],
  },
]

export const everyday: Guide[] = [
  {
    slug: "first-chat",
    title: text("发出第一条消息", "Send your first message"),
    next: "workspace-modes",
    steps: [
      {
        title: text("连接你要用的模型", "Connect a model"),
        body: text("用自带的 Vantaloom Agent 聊天，先到模型服务商的控制台，找到接口地址、API Key 和模型 ID。回到工作台，点左下角「设置 → 模型渠道 → 新建渠道」。", "This guide uses the built-in Vantaloom Agent. Have the API address, API key and model ID from your provider ready. Open Settings → Model channels → New channel."),
        tip: text("按服务商的说明选协议，填 Base URL 和 API Key，再把模型 ID 加到「可用模型」。Hub 登录密码和 API Key 用途不同。", "Use the protocol specified by your provider. Enter the Base URL and API key, then add the model ID under Available models. Use your provider key here, not your Hub password."),
      },
      {
        title: text("给助手起个名字", "Name your assistant"),
        body: text("在设置左侧点「Vantaloom Agent → 新建智能体」。给它取个好认的名字，比如「项目助手」。连接模式选「Vantaloom 模型网关」，再点「创建智能体」。", "Choose Vantaloom Agent → New agent. Give it a name you’ll recognize, such as Project assistant. Choose Vantaloom model gateway and click Create agent."),
        tip: text("创建完成后，名字会出现在「自定义智能体」列表里。", "Look for the new name in the custom agents list."),
      },
      {
        title: text("从本机新建对话", "Start a local chat"),
        body: text("关掉设置，回到左边的「会话」。点标题旁的加号，把鼠标移到「本机」上，选刚创建的助手。", "Close Settings and return to Sessions. Click + beside the heading, hover over Local and select your new assistant."),
        tip: text("菜单里只有「新建 / 管理智能体」？回上一步，确认最后点了「创建智能体」。", "Only see Create / manage agents? Go back one step and check that you clicked Create agent."),
      },
      {
        title: text("选模型，试着问一句", "Choose a model and try a question"),
        body: text("点输入框下方的「未选择」，选刚才添加的模型。第一次可以先问一句「你能帮我做什么？」。点击发送，看到回复就可以继续聊了。", "Click the model picker below the message box and choose your model. Try “What can you help me with?” Click Send and wait for a reply."),
        tip: text("要让助手看项目文件，先点输入框上方的「选择文件夹」，选好后再提问。", "To ask about your project, use Choose folder above the input first."),
        link: { label: text("找不到模型或收不到回复", "Missing model or no reply"), href: "#docs/troubleshooting/model" },
      },
    ],
  },
  {
    slug: "workspace-modes",
    title: text("把对话放进工程", "Organize work in projects"),
    steps: [
      {
        title: text("为同一件事建一个工程", "Create a project"),
        body: text("比如你在做个人网站，想把改首页和修问题的对话放在一起。点左侧「工程」，再点加号，输入「个人网站」，点「创建」。", "Keep your website design and fixes together. Click + in Projects, enter Personal website and click Create."),
      },
      {
        title: text("选好工作文件夹", "Choose the right folder"),
        body: text("在工程名旁打开「… → 工程设置 → 可用文件夹 → 添加文件夹」，选择网站所在的文件夹。回到工程里新建会话，确认输入框上方的机器和文件夹。", "Open … → Project settings → Available folders → Add folder and pick the website folder. Start a session inside the project and check the machine and folder above the input."),
        tip: text("工程里看不到刚配好的模型？到「工程设置 → 可用模型与子代理」检查可用范围。", "If your new model is missing, check the allowed models in Project settings → Available models and subagents."),
      },
    ],
  },
  {
    slug: "history",
    title: text("找不到对话怎么办？", "Missing conversations"),
    steps: [
      {
        title: text("先核对账号和电脑", "Check the account and computer"),
        body: text("在原来那台电脑上，打开「设置 → 账号」，核对登录邮箱和「高级连接设置」里的 Hub 地址。原来没登录就用的对话，回到当时的本机身份查看。", "On the original computer, open Settings → Account. Check the email and Hub under Advanced connection settings. For chats created while signed out, return to the original local profile."),
        tip: text("点顶部搜索框，输入会话标题里的几个字。记得工程名的话，也可以从左边「工程」里找。", "Search for part of the title at the top, or open Projects and look under the project name."),
      },
      {
        title: text("确认打开的是哪一份数据", "Check the storage location"),
        body: text("打开「设置 → 存储」，看看当前的存储位置。如果电脑里有好几份 Vantaloom，先对照原来的安装位置，确认启动的是平常用的那一份。", "Open Settings → Storage and check the location. If there are multiple copies of Vantaloom on this computer, compare the paths and open the copy you usually use."),
        tip: text("也可以用系统终端运行下面的命令，查看 Root 后面的路径。", "You can also run this in a system terminal and check the path under Root."),
        code: "vantaloom status",
      },
    ],
  },
  {
    slug: "connection-ladder",
    title: text("连接另一台电脑", "Connect two computers"),
    steps: [
      {
        title: text("两端登录同一个账号", "Sign in on both computers"),
        body: text("在两台电脑上都打开「设置 → 账号」，确认 Hub 地址相同，再用同一个账号登录。让两台电脑上的 Vantaloom 都保持运行。", "Open Settings → Account on both computers. Check that their Hub addresses match, sign in with the same account and keep both copies running."),
      },
      {
        title: text("决定哪台电脑能访问哪台", "Choose the direction of access"),
        body: text("比如你在笔记本上想用台式机的文件，在 Hub 的设备拓扑里从笔记本连向台式机，再从台式机一侧批准。要让台式机反过来访问笔记本，需要另开一次授权。", "To use desktop files from a laptop, request access from the laptop to the desktop in the Hub topology. Approve on the desktop side. For the reverse direction, request access separately."),
        link: { label: text("进入 Hub 账号页", "Open your Hub account"), href: "#account" },
      },
      {
        title: text("看连接是否成功", "Check your connection"),
        body: text("点工作台左上角的「设备连接」，确认另一台电脑在线。新建对话时选择那台电脑，再选它上面的文件夹。用完后，可以在 Hub 删除这条授权。", "Open Device connections in the top left and check that the other computer is online. Choose it when creating a chat, then select a folder on it. Remove access in the Hub when finished."),
        link: { label: text("设备列表里只有本机", "Only the local computer appears"), href: "#docs/troubleshooting/device" },
      },
    ],
  },
]

export const terminal: Guide = {
  slug: "terminal",
  title: text("打开终端，运行命令", "Run commands in a terminal"),
  steps: [
    {
      title: text("选一台电脑和一个终端", "Choose a computer and shell"),
      body: text("点左边的「终端」，点加号，把鼠标移到「本机」上。Windows 可以选 PowerShell 或命令提示符。macOS 和 Linux 选列表中已有的 zsh 或 bash。", "Click Terminal in the sidebar, then + and hover over Local. On Windows, choose PowerShell or Command Prompt. On macOS or Linux, choose an available shell such as zsh or bash."),
    },
    {
      title: text("先看看自己在哪个文件夹", "Check the current folder"),
      body: text("点击终端空白处，输入下方命令，按回车。PowerShell、macOS 和 Linux 都能用 pwd。Windows 命令提示符里输入 `cd` 即可。", "Click inside the terminal, type this command and press Enter. It works in PowerShell, macOS and Linux. In Windows Command Prompt, use `cd`."),
      code: "pwd",
      tip: text("输入 `cd` 和一个空格，再输入用英文双引号括起来的文件夹路径，按回车切换目录。左边的「运行中」可以切回已打开的终端。", "Type `cd`, a space and the folder path in double quotes to switch folders. Select an existing terminal under Running to return to it."),
    },
  ],
}

export const maintenance: Guide = {
  slug: "self-hosting",
  title: text("自启动、存储和日志", "Startup, storage and logs"),
  steps: [
    {
      title: text("查安装位置和运行状态", "Find the installation and check its status"),
      body: text("打开系统终端，Windows 用 PowerShell。输入下面的命令。Status 显示 running 表示正在运行，Root 是当前使用的目录，URL 可以直接复制到浏览器。", "Open your system terminal or PowerShell on Windows. Run this command. Look for running under Status, the active folder under Root, and the browser address under URL."),
      code: "vantaloom status",
      tip: text("想看对话和缓存各占多少空间？打开「设置 → 存储」。清理旧版本会减少插件可以回退的版本。", "To see space used by conversations and caches, open Settings → Storage. Removing old plugin versions limits rollback options."),
    },
    {
      title: text("登录电脑后自动启动", "Start automatically at sign-in"),
      body: text("在你日常使用的系统账号下运行下面的命令。Windows 会添加登录启动项，macOS 会添加登录代理，Linux 会配置当前用户的自启动服务。", "Run this under your usual desktop account. Windows adds a login item, macOS creates a LaunchAgent and Linux configures startup for your user."),
      code: "vantaloom autostart on",
      tip: text("再次运行 `vantaloom status`，Autostart 显示 true 就已开启。想取消时把 on 换成 off。", "Check `vantaloom status` for Autostart set to true. To disable it, replace on with off."),
    },
    {
      title: text("找到刚才那次失败的原因", "Find the latest error"),
      body: text("记下出错时间，再做一次出问题的操作。打开系统终端运行下面的命令，从末尾向上看，找到时间对应的报错。", "Note the time and reproduce the problem. Run this in a system terminal, then read from the bottom for errors at that time."),
      code: "vantaloom logs",
      tip: text("找人帮忙时，附上系统、版本、操作步骤和对应几行报错即可。先遮住密钥、邮箱和私人文件路径。", "Share your system, version, steps and the relevant lines. Remove keys, email addresses and personal paths first."),
    },
  ],
}
