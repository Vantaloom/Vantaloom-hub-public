package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vantaloom/hub/internal/store"
)

// ── 模型路由同步端点的线格式回归 ──
//
// 这一组测试全部围着同一件事：**payload 在线上是裸 JSON 对象**。
//
// 0.15.38 落地到 0.16.4 之间，Hub 侧把它声明成了 string，而客户端
// （apps/api/internal/modelroutes.SyncItem）发的一直是对象，于是：
//   - 只要请求里带任何一条待推条目，解码就整个失败 ⇒ 400 invalid request body
//     （用户实测到的那句），推方向从来没成功过一次；
//   - `items` 为空的纯拉取反而 200，于是开关能开、状态行有数，假象十足；
//   - 回传方向 Hub 把 payload 发成 JSON 字符串，客户端 RawMessage 收得下却解
//     不成路由，**每条都被静默丢掉**。
//
// 两侧的单元测试当时全绿，因为各自都在跟**自己的**结构体对话（客户端的
// fakeHub 直接用 modelroutes.SyncItem 解码，Hub 的 store 测试直接构造
// ModelRouteSyncItem）——谁也没把真正的字节喂给对面。下面这些用例因此一律
// 从**原始 JSON 字节**出发，不借助任何一侧的结构体做序列化。

// clientPushBody 是客户端真实发出的请求体形状：payload 是**裸对象**。
// 这段字节是从 apps/api 侧 json.Marshal(syncRequest{...}) 的实际输出抄回来的。
func clientPushBody(itemID string, syncSeq int64) string {
	return fmt.Sprintf(`{"since":0,"items":[{"kind":"route","id":%q,"sourceMachine":"local","syncSeq":%d,`+
		`"payload":{"schema":1,"id":%q,"providerName":"alpha","protocol":"openai-v1",`+
		`"endpointUrl":"https://example.test/v1","apiKey":"sk-alpha",`+
		`"models":[{"id":"alpha-m","displayName":"alpha"}],"selectedModelIds":["alpha-m"],`+
		`"builtin":false,"sourceMachine":"local","syncSeq":%d},`+
		`"updatedAt":"2026-08-18T14:06:49.5797319Z"}]}`, itemID, syncSeq, itemID, syncSeq)
}

func postSync(t *testing.T, s *Server, userID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/model-routes/sync", strings.NewReader(body))
	req.Header.Set("Authorization", bearer(t, userID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

// TestModelRouteSyncAcceptsClientObjectPayload 是这条链路的核心回归：把客户端
// 真实发出的字节原样喂进 handler，必须 200。任何一侧把 payload 的类型改回
// string，这条立刻红。
func TestModelRouteSyncAcceptsClientObjectPayload(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	rr := postSync(t, s, u.ID, clientPushBody("route-1", 1787062009579731900))
	if rr.Code != http.StatusOK {
		t.Fatalf("推送客户端真实请求体必须成功，得到 %d：%s", rr.Code, rr.Body.String())
	}

	live, _, _, err := st.ModelRouteSyncStats(u.ID)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if live != 1 {
		t.Fatalf("推上去的条目应当真的落库，live=%d", live)
	}
}

// TestModelRouteSyncResponsePayloadIsBareObject 钉住**回传方向**的线格式：
// 响应里的 payload 必须是对象，不能是被引号包起来的 JSON 字符串。
// 客户端的 json.RawMessage 对字符串照收不误，所以这个错误在客户端是完全无声的
// （每条都解不开、全部跳过），只能在这一侧钉死。
func TestModelRouteSyncResponsePayloadIsBareObject(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	if rr := postSync(t, s, u.ID, clientPushBody("route-1", 100)); rr.Code != http.StatusOK {
		t.Fatalf("seed push: %d %s", rr.Code, rr.Body.String())
	}
	// 另一台机器（游标 0）来拉。
	rr := postSync(t, s, u.ID, `{"since":0,"items":[]}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("pull: %d %s", rr.Code, rr.Body.String())
	}

	// 刻意用 map/RawMessage 解，而不是用 store 的结构体——要验的正是字节本身。
	var resp struct {
		Items []struct {
			Payload json.RawMessage `json:"payload"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("应当拉到 1 条，得到 %d", len(resp.Items))
	}
	raw := strings.TrimSpace(string(resp.Items[0].Payload))
	if raw == "" || raw[0] != '{' {
		t.Fatalf("payload 必须是裸 JSON 对象，实际首字符是 %q（整段：%.40s…）", raw[:1], raw)
	}
	// 再证一次它真的能当对象解开（客户端 MergeSynced 做的就是这一步）。
	var asObject map[string]any
	if err := json.Unmarshal(resp.Items[0].Payload, &asObject); err != nil {
		t.Fatalf("payload 必须能直接解成对象（客户端 MergeSynced 依赖这一点）：%v", err)
	}
	if asObject["apiKey"] != "sk-alpha" {
		t.Fatalf("payload 应当原样带回条目内容，得到 %+v", asObject)
	}
}

// TestModelRouteSyncRejectsDoubleEncodedPayload：被二次编码成 JSON 字符串的
// payload 必须**响亮地**拒（而不是存下来，让它在客户端悄悄消失）。
func TestModelRouteSyncRejectsDoubleEncodedPayload(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	body := `{"since":0,"items":[{"kind":"route","id":"r1","sourceMachine":"local","syncSeq":1,` +
		`"payload":"{\"id\":\"r1\",\"apiKey\":\"sk-secret-value\"}"}]}`
	rr := postSync(t, s, u.ID, body)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("双重编码的 payload 必须被拒，得到 %d：%s", rr.Code, rr.Body.String())
	}
	msg := rr.Body.String()
	if !strings.Contains(msg, "double-encoded") {
		t.Fatalf("报错要说清是什么问题，得到：%s", msg)
	}
	if strings.Contains(msg, "sk-secret-value") {
		t.Fatalf("错误信息里绝不能回显 payload 内容（含渠道密钥）：%s", msg)
	}
	live, _, _, _ := st.ModelRouteSyncStats(u.ID)
	if live != 0 {
		t.Fatalf("被拒的条目不该落库，live=%d", live)
	}
}

// TestModelRouteSyncDecodeErrorIsDiagnosable：解码失败不能再压成一句
// 「invalid request body」——那正是这个 bug 被误判成鉴权/网络问题的原因。
// 同时：错误串会一路走到设置页那行红字，所以绝不能带上请求体内容。
func TestModelRouteSyncDecodeErrorIsDiagnosable(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	cases := []struct {
		name string
		body string
		want []string // 错误串里必须出现的定位线索
	}{
		{
			name: "类型不匹配要指出字段与类型",
			body: `{"since":"not-a-number","items":[]}`,
			want: []string{"since", "string", "int64"},
		},
		{
			name: "语法错误要给偏移量",
			body: `{"since":0,,"items":[]}`,
			want: []string{"offset"},
		},
		{
			name: "截断的请求体要说是截断",
			body: `{"since":0,"items":[`,
			want: []string{"truncated"},
		},
		{
			name: "空请求体要说是空的",
			body: ``,
			want: []string{"empty"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := postSync(t, s, u.ID, tc.body)
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d: %s", rr.Code, rr.Body.String())
			}
			msg := rr.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(msg, want) {
					t.Fatalf("错误信息缺少定位线索 %q，实际是：%s", want, msg)
				}
			}
			if strings.TrimSpace(msg) == `{"error":"invalid request body"}` {
				t.Fatalf("解码失败不能再是一句没有信息量的话：%s", msg)
			}
		})
	}
}

// TestModelRouteSyncErrorsNeverEchoPayload：payload 里带着渠道 API key，而
// syncOnce 会把 Hub 的响应体原样拼进错误、一路显示到设置页。任何一条 400 都
// 不允许把请求体内容带出来。
func TestModelRouteSyncErrorsNeverEchoPayload(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	const secret = "sk-super-secret-key-do-not-leak"
	bodies := []string{
		// payload 是数组（形状不对）。
		`{"since":0,"items":[{"kind":"route","id":"r1","syncSeq":1,"payload":["` + secret + `"]}]}`,
		// payload 是字符串（双重编码）。
		`{"since":0,"items":[{"kind":"route","id":"r1","syncSeq":1,"payload":"` + secret + `"}]}`,
		// payload 是对象但 JSON 非法。
		`{"since":0,"items":[{"kind":"route","id":"r1","syncSeq":1,"payload":{"apiKey":"` + secret + `"}}}`,
		// kind 不认识。
		`{"since":0,"items":[{"kind":"secrets","id":"r1","syncSeq":1,"payload":{"apiKey":"` + secret + `"}}]}`,
		// syncSeq 类型不对（解码期失败，payload 就在同一段字节里）。
		`{"since":0,"items":[{"kind":"route","id":"r1","syncSeq":"x","payload":{"apiKey":"` + secret + `"}}]}`,
	}
	for i, body := range bodies {
		rr := postSync(t, s, u.ID, body)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("case %d: want 400, got %d: %s", i, rr.Code, rr.Body.String())
		}
		if strings.Contains(rr.Body.String(), secret) {
			t.Fatalf("case %d: 错误信息泄露了 payload 内容：%s", i, rr.Body.String())
		}
	}
}

// TestModelRouteSyncStoreRoundTripKeepsObject 走完整的 handler → store → handler
// 一圈，确认 DB 里存的是**裸对象文本**（不是被引号包起来的字符串，也不是 BLOB）。
func TestModelRouteSyncStoreRoundTripKeepsObject(t *testing.T) {
	s, st := newAPITestServer(t)
	u, _ := st.CreateUser("Al", "al@example.com", "hash")

	if rr := postSync(t, s, u.ID, clientPushBody("route-1", 100)); rr.Code != http.StatusOK {
		t.Fatalf("push: %d %s", rr.Code, rr.Body.String())
	}
	_, items, _, err := st.SyncModelRoutes(u.ID, nil, 0)
	if err != nil {
		t.Fatalf("store pull: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 stored item, got %d", len(items))
	}
	raw := strings.TrimSpace(string(items[0].Payload))
	if raw == "" || raw[0] != '{' {
		t.Fatalf("库里存的必须是裸 JSON 对象文本，实际：%.60s", raw)
	}
	var route struct {
		ID     string `json:"id"`
		APIKey string `json:"apiKey"`
	}
	if err := json.Unmarshal(items[0].Payload, &route); err != nil {
		t.Fatalf("存下来的 payload 必须能直接解成对象：%v", err)
	}
	if route.ID != "route-1" || route.APIKey != "sk-alpha" {
		t.Fatalf("payload 内容不该被改动，得到 %+v", route)
	}
}

// TestModelRouteSyncItemPayloadIsRawMessage 是一条**类型层**的护栏：直接钉住
// store.ModelRouteSyncItem.Payload 序列化出来是对象。有人把它改回 string 时，
// 这条会以「编译不过」或「断言失败」的形式立刻拦下来，而不是等到线上 400。
func TestModelRouteSyncItemPayloadIsRawMessage(t *testing.T) {
	item := store.ModelRouteSyncItem{
		Kind:    "route",
		ItemID:  "r1",
		Payload: json.RawMessage(`{"id":"r1"}`),
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(encoded), `"payload":{"id":"r1"}`) {
		t.Fatalf("payload 的线格式必须是裸对象，实际：%s", encoded)
	}
	if strings.Contains(string(encoded), `"payload":"`) {
		t.Fatalf("payload 被序列化成了字符串（双重编码），实际：%s", encoded)
	}
}
