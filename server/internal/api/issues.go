package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/store"
)

// Image upload limits.
const (
	maxIssueImageBytes = 8 << 20 // 8 MB per image
	maxIssueImages     = 10      // per issue
)

// allowedImageMimes is the set of image content types accepted for upload, as
// reported by http.DetectContentType.
var allowedImageMimes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

// callerCanAccessIssue verifies the issue exists and that the caller either owns
// it or is an admin. Returns (ok, status) where status is the HTTP status to
// reply with when ok is false.
//
// An isolated machine (machine token) only reaches the issues it submitted
// itself — the rest of the account's issues are account data.
func (s *Server) callerCanAccessIssue(ctx context.Context, userID, issueID string) (bool, int) {
	ownerID, submitter, err := s.store.GetIssueSubmitter(issueID)
	if err != nil {
		if errors.Is(err, store.ErrIssueNotFound) {
			return false, http.StatusNotFound
		}
		log.Printf("issue owner lookup error: %v", err)
		return false, http.StatusInternalServerError
	}
	if machine := auth.TokenMachineID(ctx); machine != "" {
		if ownerID != userID || submitter != machine {
			return false, http.StatusForbidden
		}
		return true, http.StatusOK
	}
	if ownerID == userID {
		return true, http.StatusOK
	}
	if admin, err := s.store.IsUserAdmin(userID); err == nil && admin {
		return true, http.StatusOK
	}
	return false, http.StatusForbidden
}

// ── User issue handlers ──

// POST /api/issues  body {"title":...,"type":...,"content":...}
func (s *Server) handleCreateIssue(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var req struct {
		Title   string `json:"title"`
		Type    string `json:"type"`
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title is required"})
		return
	}

	issue, err := s.store.CreateIssueFrom(userID, auth.TokenMachineID(r.Context()), req.Title, req.Type, req.Content)
	if err != nil {
		log.Printf("create issue error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"issue": issue})
}

// GET /api/issues — the caller's own issues.
func (s *Server) handleListIssues(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	var issues []models.Issue
	var err error
	if machine := auth.TokenMachineID(r.Context()); machine != "" {
		issues, err = s.store.ListIssuesByMachine(userID, machine)
	} else {
		issues, err = s.store.ListIssuesByUser(userID)
	}
	if err != nil {
		log.Printf("list issues error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if issues == nil {
		issues = []models.Issue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

// ── Admin issue handlers ──

// GET /api/admin/issues — all issues with submitter names (board view).
func (s *Server) handleAdminListIssues(w http.ResponseWriter, r *http.Request) {
	issues, err := s.store.ListAllIssues()
	if err != nil {
		log.Printf("admin list issues error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if issues == nil {
		issues = []models.Issue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

// PATCH /api/admin/issues/{id}  body {"status":?,"sortOrder":?}
func (s *Server) handleAdminUpdateIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status    *string `json:"status"`
		SortOrder *int    `json:"sortOrder"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	issue, err := s.store.UpdateIssue(id, req.Status, req.SortOrder)
	if err != nil {
		if errors.Is(err, store.ErrIssueNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "issue not found"})
			return
		}
		log.Printf("admin update issue error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issue": issue})
}

// DELETE /api/admin/issues/{id}
func (s *Server) handleAdminDeleteIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteIssue(id); err != nil {
		log.Printf("admin delete issue error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ── Issue image handlers ──

// POST /api/issues/{id}/images — multipart/form-data, file field "image".
// Accepts a single image (png/jpeg/gif/webp) ≤ 8 MB, up to 10 per issue. The
// caller must own the issue or be an admin.
func (s *Server) handleUploadIssueImage(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	issueID := r.PathValue("id")

	if ok, status := s.callerCanAccessIssue(r.Context(), userID, issueID); !ok {
		switch status {
		case http.StatusNotFound:
			writeJSON(w, status, map[string]string{"error": "issue not found"})
		case http.StatusForbidden:
			writeJSON(w, status, map[string]string{"error": "无权访问该问题"})
		default:
			writeJSON(w, status, map[string]string{"error": "internal error"})
		}
		return
	}

	// 插件端经账号安全代理转发时只能携带 JSON：接受 dataBase64 截图上传，
	// 与浏览器 multipart 走同一套大小、类型与数量校验。
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		var req struct {
			Filename   string `json:"filename"`
			Mime       string `json:"mime"`
			DataBase64 string `json:"dataBase64"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 12<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.DataBase64))
		if err != nil || len(data) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "截图数据无效"})
			return
		}
		if len(data) > maxIssueImageBytes {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片过大（上限 8MB）"})
			return
		}
		sniff := data
		if len(sniff) > 512 {
			sniff = sniff[:512]
		}
		detected := http.DetectContentType(sniff)
		base := detected
		if i := strings.IndexByte(base, ';'); i >= 0 {
			base = strings.TrimSpace(base[:i])
		}
		if !strings.HasPrefix(base, "image/") || !allowedImageMimes[base] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅支持图片文件"})
			return
		}
		count, err := s.store.CountIssueImages(issueID)
		if err != nil {
			log.Printf("count issue images error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		if count >= maxIssueImages {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片数量已达上限（最多 10 张）"})
			return
		}
		meta, err := s.store.AddIssueImage(issueID, req.Filename, base, data)
		if err != nil {
			log.Printf("add issue image error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"image": meta})
		return
	}

	// Cap how much we buffer in memory; the explicit size check below still
	// enforces the per-image limit on the actual file.
	if err := r.ParseMultipartForm(maxIssueImageBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid multipart form"})
		return
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少图片文件"})
		return
	}
	defer file.Close()

	// Read with a hard cap (+1 byte) so we can detect oversize without trusting
	// the declared Content-Length.
	data, err := io.ReadAll(io.LimitReader(file, maxIssueImageBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取图片失败"})
		return
	}
	if len(data) > maxIssueImageBytes {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片过大（上限 8MB）"})
		return
	}
	if len(data) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "空文件"})
		return
	}

	// Validate it is actually an image by content sniffing the first 512 bytes.
	sniff := data
	if len(sniff) > 512 {
		sniff = sniff[:512]
	}
	mime := http.DetectContentType(sniff)
	// DetectContentType may append parameters (e.g. "; charset=..."), so compare
	// on the media type prefix only.
	base := mime
	if i := strings.IndexByte(base, ';'); i >= 0 {
		base = strings.TrimSpace(base[:i])
	}
	if !strings.HasPrefix(base, "image/") || !allowedImageMimes[base] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅支持图片文件"})
		return
	}

	count, err := s.store.CountIssueImages(issueID)
	if err != nil {
		log.Printf("count issue images error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if count >= maxIssueImages {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "图片数量已达上限（最多 10 张）"})
		return
	}

	filename := ""
	if header != nil {
		filename = header.Filename
	}
	meta, err := s.store.AddIssueImage(issueID, filename, base, data)
	if err != nil {
		log.Printf("add issue image error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"image": meta})
}

// GET /api/issues/{id}/images/{imageId} — serve the raw image bytes. The caller
// must own the issue or be an admin. Bearer auth is required (handlers live on
// the protected mux) since the dashboard fetches with the auth header.
func (s *Server) handleGetIssueImage(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	issueID := r.PathValue("id")
	imageID := r.PathValue("imageId")

	if ok, status := s.callerCanAccessIssue(r.Context(), userID, issueID); !ok {
		switch status {
		case http.StatusNotFound:
			writeJSON(w, status, map[string]string{"error": "issue not found"})
		case http.StatusForbidden:
			writeJSON(w, status, map[string]string{"error": "无权访问该问题"})
		default:
			writeJSON(w, status, map[string]string{"error": "internal error"})
		}
		return
	}

	imgIssueID, mime, data, err := s.store.GetIssueImage(imageID)
	if err != nil {
		if errors.Is(err, store.ErrImageNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "image not found"})
			return
		}
		log.Printf("get issue image error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	// Ensure the image actually belongs to the issue named in the path.
	if imgIssueID != issueID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "image not found"})
		return
	}

	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}
