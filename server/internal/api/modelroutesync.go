package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
)

// ── 模型路由云端同步端点（0.15.38）──
//
// 一个请求同时完成推与拉（`items` 为空 = 纯拉取）：客户端把本地**变过的**条目
// 连同上次的 rev 游标发上来，Hub 逐条按 sync_seq 做原子 LWW 合并，然后把
// rev > since 的条目回传。一次往返 = 一次完整的双向同步。
//
// 安全边界如实说明：payload 里带着渠道 API key（这正是设置里那句「可能有泄露
// 风险」的所指）。Hub 只做存取、不解析、不参与计费或转发；条目按用户隔离。

// modelRouteSyncMaxRequestBytes 是单次上传的请求体上限。
const modelRouteSyncMaxRequestBytes = 8 << 20

// modelRouteSyncMaxItemBytes 是单条条目载荷的上限（一条渠道的模型清单可能上千
// 条，但 512KB 已经远超任何真实路由）。
const modelRouteSyncMaxItemBytes = 512 << 10

type modelRouteSyncRequest struct {
	Since int64                      `json:"since"`
	Items []store.ModelRouteSyncItem `json:"items"`
}

type modelRouteSyncResponse struct {
	Cursor int64                      `json:"cursor"`
	More   bool                       `json:"more"`
	Items  []store.ModelRouteSyncItem `json:"items"`
	Live   int                        `json:"live"`
	// UserID 让客户端一眼看出「账本换主人了」（换号登录），从而作废旧游标与
	// 逐条版本账本。省掉一次 /api/auth/me 往返，也堵住「拿 A 账号的游标去读
	// B 账号账本」这个静默错读。
	UserID string `json:"userId"`
}

// describeJSONDecodeError 把一次 JSON 解码失败翻译成**能定位**的一句话。
//
// 硬约束：绝不回显请求体内容。这条同步链路的 payload 里带着渠道 API key，
// 而错误串会原样穿过 Hub → 客户端 syncOnce 的 `Hub 返回 %d：%s` → 设置页
// 那行红字，等于把密钥印到界面上。因此只输出**结构信息**：字段路径、JSON
// 类型名、Go 类型名、字节偏移量。特别注意两处内容泄露口子已被堵住：
//   - json.SyntaxError.Error() 会带上出错处的那个字符（"invalid character 'x'"），
//     所以这里只取它的 Offset，不用它的 Error()；
//   - json.UnmarshalTypeError.Value 对数字字面量是 "number <原文>"，
//     所以只取首个词（类型名），丢掉后面的字面量。
func describeJSONDecodeError(err error) string {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return fmt.Sprintf("request body exceeds the %d byte limit", maxBytesErr.Limit)
	}
	if errors.Is(err, io.EOF) {
		return "request body is empty"
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return "request body ended mid-value (truncated JSON)"
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		field := typeErr.Field
		if field == "" {
			field = "(root)"
		}
		got := typeErr.Value
		if space := strings.IndexByte(got, ' '); space >= 0 {
			got = got[:space]
		}
		return fmt.Sprintf("field %q: cannot decode JSON %s into Go type %s", field, got, typeErr.Type)
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return fmt.Sprintf("malformed JSON at byte offset %d", syntaxErr.Offset)
	}
	return "malformed JSON"
}

// describeJSONShape 说出一段 JSON 的**形状**（对象/数组/字符串/数字/...），
// 用于「这里要对象，你给的是别的」这类报错。同样只报形状，不报内容。
func describeJSONShape(raw []byte) string {
	if len(raw) == 0 {
		return "an empty value"
	}
	switch raw[0] {
	case '"':
		// 这一支正是历史 bug 的形状：payload 被二次编码成 JSON 字符串。
		return "a JSON string (payload must not be double-encoded)"
	case '[':
		return "a JSON array"
	case 't', 'f':
		return "a JSON boolean"
	case 'n':
		return "JSON null"
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return "a JSON number"
	case '{':
		return "an object that is not valid JSON"
	}
	return "not valid JSON"
}

// clip 把回显的标识类字段截断到可控长度（kind / item id 都不是密钥，但没必要
// 让请求方决定错误串能有多长）。
func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// POST /api/model-routes/sync — 推 + 拉。
func (s *Server) handleModelRouteSync(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, modelRouteSyncMaxRequestBytes)
	var req modelRouteSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// 「invalid request body」一句话压掉所有解码失败，是这条链路上最贵的
		// 一次沉默：0.15.38 起 payload 的两侧类型不一致（这里曾是 string，
		// 客户端发的是对象），用户与我们看到的都只有这七个字，谁也判断不出
		// 是哪一条、哪个字段、什么类型对不上，于是这个 400 一直被当成鉴权或
		// 网络问题。现在带上结构化的定位信息。
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body: " + describeJSONDecodeError(err)})
		return
	}
	if req.Since < 0 {
		req.Since = 0
	}
	for i := range req.Items {
		item := &req.Items[i]
		item.Kind = strings.TrimSpace(item.Kind)
		if item.Kind != "route" && item.Kind != "group" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("items[%d]: kind must be route or group, got %q", i, clip(item.Kind, 32))})
			return
		}
		if strings.TrimSpace(item.ItemID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("items[%d] (kind=%s): id is required", i, item.Kind)})
			return
		}
		if len(item.Payload) > modelRouteSyncMaxItemBytes {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("items[%d] (%s %s): payload is %d bytes, limit is %d", i, item.Kind, clip(item.ItemID, 64), len(item.Payload), modelRouteSyncMaxItemBytes)})
			return
		}
		// 载荷必须是一个**裸 JSON 对象**：Hub 不解析它，但也不该沦为任意字节的
		// 存储桶。注意这里刻意**不接受**被引号包起来的 JSON 字符串——
		// 详见 store.ModelRouteSyncItem.Payload 上的说明：客户端唯一存在过的
		// 形态就是对象，容忍字符串只会让「双重编码」这种错误悄悄活下去，而它
		// 在拉方向是完全静默的（客户端解不开就整条丢掉）。宁可在这里响亮地拒。
		trimmed := bytes.TrimSpace(item.Payload)
		if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
			// 报「实际是什么形状」而不是回显内容：payload 里带着渠道 API key。
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("items[%d] (%s %s): payload must be a bare JSON object, got %s", i, item.Kind, clip(item.ItemID, 64), describeJSONShape(trimmed))})
			return
		}
		item.Payload = trimmed
	}

	cursor, items, more, err := s.store.SyncModelRoutes(userID, req.Items, req.Since)
	if err != nil {
		log.Printf("[routesync] sync error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	live, _, _, err := s.store.ModelRouteSyncStats(userID)
	if err != nil {
		log.Printf("[routesync] stats error: %v", err)
	}
	if items == nil {
		items = []store.ModelRouteSyncItem{}
	}
	writeJSON(w, http.StatusOK, modelRouteSyncResponse{Cursor: cursor, More: more, Items: items, Live: live, UserID: userID})
}

// DELETE /api/model-routes/sync — 清除本账号在云端的全部路由副本。
// 关闭同步时由客户端调用；也是用户「我不想让它留在云上」的唯一出口。
func (s *Server) handleModelRouteSyncPurge(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	removed, err := s.store.PurgeModelRouteSync(userID)
	if err != nil {
		log.Printf("[routesync] purge error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}

// GET /api/model-routes/sync/stats — 云端账本规模（前端状态行）。
func (s *Server) handleModelRouteSyncStats(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	live, tombstones, rev, err := s.store.ModelRouteSyncStats(userID)
	if err != nil {
		log.Printf("[routesync] stats error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"live": live, "tombstones": tombstones, "rev": rev})
}
