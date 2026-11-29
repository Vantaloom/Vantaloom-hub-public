package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// writeJSON 的失败形态守卫。
//
// 原实现是 `WriteHeader(status)` 之后再 `json.NewEncoder(w).Encode(data)`：编码
// 中途出错时状态码已经发出去了，客户端拿到「200 + 半截 body」——它按成功解析，
// 解析失败又报不出是谁的错。这是最难查的一类失败：日志里什么都没有，调用方看到
// 的是「JSON 坏了」，而真正坏掉的是服务端的响应结构。

// unencodable 是一个必定编码失败的载荷（chan 不可序列化）。
type unencodable struct {
	Bad chan int `json:"bad"`
}

func TestWriteJSONFailsLoudlyInsteadOfTruncating(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, unencodable{Bad: make(chan int)})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("编码失败时状态码应为 500，实际 %d —— 半截 body 配一个成功状态码是最坏的形态", rec.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("兜底响应本身必须是合法 JSON，实际 %q（%v）", rec.Body.String(), err)
	}
	if strings.TrimSpace(payload["error"]) == "" {
		t.Fatalf("兜底响应要带一句能定位的 error，实际 %+v", payload)
	}
}

func TestWriteJSONKeepsTheOriginalWireShape(t *testing.T) {
	// 改成「先编码再写头」之后，正常路径的字节必须与原先 json.Encoder 的输出
	// 逐字节一致——Encoder 会在每条记录后面补一个换行，别把它丢了。
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusCreated, map[string]any{"ok": true, "n": 3})

	if rec.Code != http.StatusCreated {
		t.Fatalf("状态码应原样透传，实际 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type 变了：%q", ct)
	}
	var want strings.Builder
	if err := json.NewEncoder(&want).Encode(map[string]any{"ok": true, "n": 3}); err != nil {
		t.Fatal(err)
	}
	if rec.Body.String() != want.String() {
		t.Fatalf("线上字节与 json.Encoder 不一致：\n实际 %q\n期望 %q", rec.Body.String(), want.String())
	}
}
