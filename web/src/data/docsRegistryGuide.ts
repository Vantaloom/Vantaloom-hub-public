import { text, type Guide } from "./docsTypes"

export const contribute: Guide = {
  slug: "ext-registry-contribute",
  title: text("分享自己的插件", "Share your plugin"),
  steps: [
    {
      title: text("让别人能看懂、能装上", "Help people try your plugin"),
      body: text("在插件仓库写清楚它能解决什么问题，支持哪些电脑，需要哪些权限。用一张实际界面截图说明从哪打开。", "Explain what the plugin does, which computers it supports and the permissions it needs. Include a screenshot showing where to open it."),
      tip: text("为每个支持的系统和架构打包。在干净的工作台里试装，检查能否启用、停用和卸载，再发布相应平台的 .vtlx 文件。", "Build for each supported platform, test installation, activation, disabling and removal in a clean workbench, then publish a .vtlx file for each supported target."),
    },
    {
      title: text("提交到官方市场", "Submit to the official market"),
      body: text("在 Vantaloom-plugins 里参考相近条目，把插件信息放到 catalog/open-source，提交合并请求。确保每个平台的版本、下载地址和校验值都对应同一份文件。", "Use a similar entry in Vantaloom-plugins as a reference. Add yours under catalog/open-source and open a pull request. Check the version, URL and checksum for every build."),
      tip: text("提交需要仓库访问权限。打不开索引仓库时，请先联系维护者。", "Contact the maintainers if you need access to the registry repository."),
    },
  ],
}
