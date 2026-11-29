package api

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
)

// ── Per-account synced user preferences ──
//
// Machine-independent UI preferences (appearance theme, dark/light mode, …)
// synced across a user's devices: one JSON blob per user, last-write-wins by a
// client-supplied timestamp. The Hub is the ONLY cross-device channel for this
// state (network-connectivity-redesign §2) — clients pull on login/foreground
// and push (debounced) on change.
//
// Canonical timestamp format: UTC with FIXED millisecond width
// ("2006-01-02T15:04:05.000Z"), so lexicographic compare == chronological
// compare and the store's single-statement conditional upsert is a correct
// atomic LWW. Client toISOString() emits exactly this shape.

const userPrefsMaxBytes = 64 << 10 // 64KB blob cap — UI prefs, not a datastore

const userPrefsTimeFormat = "2006-01-02T15:04:05.000Z07:00"

// GET /api/user/preferences → {"data":{…},"updatedAt":"…"}. data is {} and
// updatedAt "" when the user never stored preferences.
func (s *Server) handleGetUserPrefs(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	data, updatedAt, err := s.store.GetUserPrefs(userID)
	if err != nil {
		log.Printf("[prefs] get error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if data == "" {
		data = "{}"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":      json.RawMessage(data),
		"updatedAt": updatedAt,
	})
}

// PUT /api/user/preferences  body {"data":{…},"updatedAt":"RFC3339"} → stores
// when strictly newer than the current row and always returns the canonical
// row plus whether this write applied ({"applied":bool,"data":…,"updatedAt":…}).
// A racing stale writer can never clobber a newer blob (atomic conditional
// upsert in the store).
func (s *Server) handlePutUserPrefs(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, userPrefsMaxBytes)
	var req struct {
		Data      json.RawMessage `json:"data"`
		UpdatedAt string          `json:"updatedAt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	trimmed := bytes.TrimSpace(req.Data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "data must be a JSON object"})
		return
	}
	parsed, err := time.Parse(time.RFC3339Nano, req.UpdatedAt)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "updatedAt must be RFC3339"})
		return
	}
	// Normalize to the canonical fixed-width UTC format before the string-LWW
	// compare — mixed precision ("…:00Z" vs "…:00.500Z") would otherwise sort
	// wrong lexicographically.
	canonical := parsed.UTC().Format(userPrefsTimeFormat)

	// 记下改之前的连接偏好：写成功且它变了，就推给这个账号的在线机器立即生效。
	prevData, _, _ := s.store.GetUserPrefs(userID)

	applied, err := s.store.SetUserPrefs(userID, string(trimmed), canonical)
	if err != nil {
		log.Printf("[prefs] set error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	data, updatedAt, err := s.store.GetUserPrefs(userID)
	if err != nil {
		log.Printf("[prefs] readback error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if data == "" {
		data = "{}"
	}
	if applied && s.signaling != nil && connectionPrefsBlob(prevData) != connectionPrefsBlob(data) {
		// 机器原本每 30 秒才拉一次 overlay 配置，用户在这里拨了开关要等半分钟才生效、
		// 而且看不出生效没有。推一条信令让在线机器立刻重拉（旧客户端不认这个类型，
		// 走轮询兜底）。
		s.signaling.BroadcastToUser("connection-prefs-changed", userID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"applied":   applied,
		"data":      json.RawMessage(data),
		"updatedAt": updatedAt,
	})
}

// connectionPrefsBlob 取偏好 blob 里 "connection" 那一段的规范化 JSON（键排序），
// 用来判断连接偏好变没变。读不出来按空串处理。
func connectionPrefsBlob(data string) string {
	if strings.TrimSpace(data) == "" {
		return ""
	}
	var blob struct {
		Connection map[string]any `json:"connection"`
	}
	if err := json.Unmarshal([]byte(data), &blob); err != nil || blob.Connection == nil {
		return ""
	}
	out, _ := json.Marshal(blob.Connection) // map 序列化时键已排序
	return string(out)
}
