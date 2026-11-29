---
name: official-readme
description: Vantaloom 官方技能源说明：如何发现、安装与使用来自 Hub 的官方技能。
whenToUse: 当你想了解官方技能从何而来、如何拉取到本地全局库或装入当前工作区时。
version: 1.0
source: official
---
# Vantaloom 官方技能源

本技能来自 **Hub 官方只读源**（`GET <hub>/api/skills`）。它由 Hub 运维统一维护，
本地无法修改；如需自定义，请 `pull` 到本地全局库后再编辑，或直接 `save` 一个新技能。

## 官方技能如何流转
1. Hub 机器上的 `~/hub/skills/<name>/SKILL.md` 是唯一事实源（只读）。
2. 本地 `skills.NewHubSource(<hub>/api/skills)` 通过两个端点发现并拉取：
   - `GET /api/skills` → `[{name, description, version}]`（仅元信息，用于列表/相关性）。
   - `GET /api/skills/{name}` → 原始 SKILL.md 文本（懒加载正文）。
3. `pull` 把官方技能写入本地全局规范库 `<dataDir>/skills/<name>/`。
4. `install` 再把它复制到当前工作区 `<workspace>/.vantaloom/skills/<name>/`（工作区拷贝优先）。

## 何时用官方技能
- 需要一套经过验证、跨项目通用的标准流程（如代码审查、系统化调试）时优先看官方源。
- 官方技能保持精简、可组合；项目专有约定请写成**项目记忆**或本地技能，不要混入官方源。

## 写好一个 SKILL.md
- frontmatter 必填 `name`（kebab-case）与 `description`（≤200 字，发现用一行）。
- 正文是完整指令，懒加载，不进系统提示词；保持步骤化、可执行。
