package api

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/vantaloom/hub/internal/models"
)

// 分享载荷的**跨模块契约**：apps/api 产、这里消费，而两者是两个独立的 Go 模块
// ——编译器帮不上忙。字段名一改就是「上传成功、分享页一片空白」，而且**两侧都不会
// 报错**（json.Unmarshal 对不认识的键与缺失的键一律沉默）。
//
// 金样 contracts/share-payload-v1.json 由主仓 apps/api 侧生成并钉住形状（那边
// 的路径是 docs/contracts/share-payload-v1.json，两份必须逐字节相同）；这一侧
// 对着同一份文件断言「它能被解析，并且每一类条目都真的渲染进了页面」。要改契约
// 就得显式重新生成金样，那一刻 diff 会摆在评审面前。
func TestSharePayloadFixtureRendersEveryItemKind(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/share-payload-v1.json")
	if err != nil {
		t.Fatalf("读不到分享载荷金样（apps/api 侧生成）：%v", err)
	}
	var payload sharePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("金样解析失败——客户端发来的载荷这一侧读不懂：%v", err)
	}

	if payload.Version != 1 {
		t.Fatalf("version = %d，期望 1", payload.Version)
	}
	if payload.Title != "0.16.53 发版" {
		t.Fatalf("title = %q（字段名对不上就会是空串）", payload.Title)
	}
	if len(payload.Conversations) != 2 {
		t.Fatalf("会话数 = %d，期望 2（主会话 + 一个子代理）", len(payload.Conversations))
	}
	head := payload.Conversations[0]
	if head.ID != "conv-parent" || head.Title != "0.16.53 发版" || head.Role != "main" || head.Depth != 0 {
		t.Fatalf("主会话解析错了：%+v", head)
	}
	if len(head.Rounds) != 1 {
		t.Fatalf("主会话轮次数 = %d，期望 1", len(head.Rounds))
	}
	if head.Rounds[0].N != 1 || len(head.Rounds[0].Items) != 5 {
		t.Fatalf("第 1 轮解析错了：n=%d items=%d", head.Rounds[0].N, len(head.Rounds[0].Items))
	}
	child := payload.Conversations[1]
	if child.ID != "conv-child" || child.Title != "查清发版链路" || child.Role != "subagent" ||
		child.Name != "探索" || child.ParentID != "conv-parent" || child.Depth != 1 || child.Truncated != 12 {
		t.Fatalf("子代理会话解析错了：%+v", child)
	}
	// 条目的每个字段都逐个断言：漏掉哪个，哪个字段名漂了就抓不住
	// （json.Unmarshal 对不认识的键与缺失的键一律沉默）。
	items := head.Rounds[0].Items
	if items[0].T != "user" || items[0].Text == "" || items[0].AtMs == 0 {
		t.Fatalf("user 条目解析错了：%+v", items[0])
	}
	if items[1].T != "tool" || items[1].Label != "命令" || items[1].Title != "准备 npm 发版事项" || items[1].Status != "done" {
		t.Fatalf("tool 条目解析错了：%+v", items[1])
	}
	if items[2].T != "subagent" || items[2].ChildID != "conv-child" || items[2].Text == "" {
		t.Fatalf("subagent 条目解析错了：%+v", items[2])
	}
	if items[3].T != "note" || items[3].Title == "" || items[3].Text == "" {
		t.Fatalf("note 条目解析错了：%+v", items[3])
	}
	if items[4].T != "assistant" || items[4].Text == "" {
		t.Fatalf("assistant 条目解析错了：%+v", items[4])
	}

	page := renderSharePage(models.SharedConversation{
		ID: "fixture", Title: payload.Title, Rounds: 1, ConvCount: 2,
	}, payload)

	// 每一类条目都必须真的出现在页面上。少一类 = 那类内容在分享页上凭空消失，
	// 而后端一声不吭。
	mustContain := map[string]string{
		"用户消息":    "帮我把发版链路再核一遍",
		"助手正文":    "四个平台的 latest 都是 0.16.53",
		"工具行的动词":  "命令",
		"工具行的标题":  "准备 npm 发版事项",
		"子代理条目":   "查清发版链路",
		"子代理结果正文": "四个平台包都在 0.16.53",
		"系统提醒正文":  "已经核完了",
		"子会话标题":   "探索",
		"轮次编号":    "R1",
	}
	for label, want := range mustContain {
		if !strings.Contains(page, want) {
			t.Fatalf("%s 没有渲染进分享页（找不到 %q）", label, want)
		}
	}
	// truncated 必须如实显示——一份**看起来完整**的截断转录比标了截断的糟得多。
	if !strings.Contains(page, "12") {
		t.Fatal("被省略的字符数没有如实显示在页面上")
	}
}
