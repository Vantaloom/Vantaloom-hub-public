package api

import (
	"errors"
	"log"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
)

// 问题上报的文本附件（2026-10，Vantaloom#187）：小助手排错时把「近期对话记录 /
// 工具调用报错 / 初步排查」导出成文本随报告一起上传。截图仍走 images。
const (
	maxIssueAttachmentBytes      = 512 << 10 // 单个 512 KB
	maxIssueAttachments          = 8         // 每个问题最多 8 个
	maxIssueAttachmentTotalBytes = 2 << 20   // 每个问题合计 2 MB
	maxIssueAttachmentNameRunes  = 120
)

// allowedAttachmentMimes：只收文本。下载时按 mime 回给浏览器，所以绝不能出现
// text/html 一类会被渲染的类型。
var allowedAttachmentMimes = map[string]bool{
	"text/plain":       true,
	"text/markdown":    true,
	"application/json": true,
}

// POST /api/issues/{id}/attachments  body {"filename":"conversation.md","mime":"text/markdown","content":"..."}
func (s *Server) handleUploadIssueAttachment(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	issueID := r.PathValue("id")
	if ok, status := s.callerCanAccessIssue(r.Context(), userID, issueID); !ok {
		writeIssueAccessError(w, status)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxIssueAttachmentBytes*2+4096) // JSON 转义最多翻倍
	var req struct {
		Filename string `json:"filename"`
		Mime     string `json:"mime"`
		Content  string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "附件过大或格式不对（单个上限 512KB）"})
		return
	}
	data := []byte(req.Content)
	if len(data) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "空附件"})
		return
	}
	if len(data) > maxIssueAttachmentBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "附件过大（单个上限 512KB）"})
		return
	}
	if !utf8.Valid(data) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "附件必须是 UTF-8 文本"})
		return
	}
	mimeType := normalizeAttachmentMime(req.Mime, req.Filename)
	if mimeType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅支持文本附件（txt / md / json）"})
		return
	}

	count, total, err := s.store.IssueAttachmentUsage(issueID)
	if err != nil {
		log.Printf("issue attachment usage error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if count >= maxIssueAttachments {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "附件数量已达上限（最多 8 个）"})
		return
	}
	if total+len(data) > maxIssueAttachmentTotalBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "附件合计超出上限（每个问题 2MB）"})
		return
	}

	meta, err := s.store.AddIssueAttachment(issueID, sanitizeAttachmentName(req.Filename, mimeType), mimeType, data)
	if err != nil {
		log.Printf("add issue attachment error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"attachment": meta})
}

// GET /api/issues/{id}/attachments/{attachmentId} — raw text bytes. Owner (or
// the submitting isolated machine) or admin only.
func (s *Server) handleGetIssueAttachment(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	issueID := r.PathValue("id")
	if ok, status := s.callerCanAccessIssue(r.Context(), userID, issueID); !ok {
		writeIssueAccessError(w, status)
		return
	}
	attIssueID, meta, data, err := s.store.GetIssueAttachment(r.PathValue("attachmentId"))
	if err != nil || attIssueID != issueID {
		if err != nil && !errors.Is(err, store.ErrAttachmentNotFound) {
			log.Printf("get issue attachment error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "attachment not found"})
		return
	}
	w.Header().Set("Content-Type", meta.Mime+"; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": meta.Filename}))
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func writeIssueAccessError(w http.ResponseWriter, status int) {
	switch status {
	case http.StatusNotFound:
		writeJSON(w, status, map[string]string{"error": "issue not found"})
	case http.StatusForbidden:
		writeJSON(w, status, map[string]string{"error": "无权访问该问题"})
	default:
		writeJSON(w, status, map[string]string{"error": "internal error"})
	}
}

// normalizeAttachmentMime picks the stored type from the declared mime, falling
// back to the file extension; "" means not an accepted text type.
func normalizeAttachmentMime(declared, filename string) string {
	m := strings.ToLower(strings.TrimSpace(declared))
	if i := strings.IndexByte(m, ';'); i >= 0 {
		m = strings.TrimSpace(m[:i])
	}
	if m == "" {
		switch strings.ToLower(path.Ext(filename)) {
		case ".md", ".markdown":
			m = "text/markdown"
		case ".json":
			m = "application/json"
		default:
			m = "text/plain"
		}
	}
	if allowedAttachmentMimes[m] {
		return m
	}
	return ""
}

// sanitizeAttachmentName keeps a short, path-free display name.
func sanitizeAttachmentName(name, mimeType string) string {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, "\\", "/")))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		switch mimeType {
		case "text/markdown":
			name = "attachment.md"
		case "application/json":
			name = "attachment.json"
		default:
			name = "attachment.txt"
		}
	}
	if utf8.RuneCountInString(name) > maxIssueAttachmentNameRunes {
		name = string([]rune(name)[:maxIssueAttachmentNameRunes])
	}
	return name
}
