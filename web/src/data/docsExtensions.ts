import { text, type Guide } from "./docsTypes"

export const plugins: Guide = {
  slug: "ext-user-install",
  title: text("安装和更新插件", "Install and update plugins"),
  steps: [
    {
      title: text("先看看已经装了什么", "Check what you already have"),
      body: text("点左下角的「定制与扩展 → 已安装插件」。点开分类查看里面的插件，比如终端、模型渠道。带锁的是工作台运行需要的功能。", "Open Customization & extensions → Installed plugins. Expand a group such as Terminal or Model channels. A lock marks components the workbench needs."),
    },
    {
      title: text("同步市场，再搜索", "Sync the market and search"),
      body: text("切到「插件市场」，点右上角「同步」。输入名称，打开想用的插件，确认它要访问哪些内容，再点「安装」。", "Switch to Plugin market and click Sync in the top right. Search by name, open the plugin, check its permissions and choose Install."),
      tip: text("Hub 网页标着「待发布」的插件只能先看介绍。工作台同步后会列出已发布的包。", "Items marked Coming soon on the Hub are previews. The workbench lists released packages after syncing."),
      link: { label: text("浏览插件市场", "Browse plugins"), href: "#extensions" },
    },
    {
      title: text("更新后用不了，怎么退回去？", "What if an update breaks a plugin?"),
      body: text("到「已安装插件」点「检查更新」。更新后遇到问题，找到这个插件，打开「回退版本」，选上次能用的版本，切换后再试一次。", "Use Check for updates under Installed plugins. If an update causes problems, open Roll back version for that plugin and choose a version that worked."),
      tip: text("回退只能用这台电脑上保留的旧版本。准备回退时，先别点「设置 → 存储 → 清理旧版本」。没有旧版时，可以先停用有问题的可选插件。", "Rollback needs a cached version on this computer. Avoid clearing old versions in Settings → Storage. Without a cached copy, disable the optional plugin for now."),
    },
  ],
}
