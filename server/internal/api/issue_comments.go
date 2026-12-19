package api

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/store"
)

// GET /api/issues/{id}/comments — owner/admin issue conversation, oldest first.
func (s *Server) handleListIssueComments(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	issueID := r.PathValue("id")
	if ok, status := s.callerCanAccessIssue(r.Context(), userID, issueID); !ok {
		writeJSON(w, status, map[string]string{"error": http.StatusText(status)})
		return
	}
	comments, err := s.store.ListIssueComments(issueID)
	if err != nil {
		log.Printf("list issue comments error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": comments})
}

// POST /api/issues/{id}/comments — owner or admin appends one visible reply.
func (s *Server) handleCreateIssueComment(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	issueID := r.PathValue("id")
	if ok, status := s.callerCanAccessIssue(r.Context(), userID, issueID); !ok {
		writeJSON(w, status, map[string]string{"error": http.StatusText(status)})
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "回复内容不能为空"})
		return
	}
	if len([]rune(content)) > 4000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "回复内容过长（最多 4000 字）"})
		return
	}
	admin := false
	if auth.TokenMachineID(r.Context()) == "" {
		admin, _ = s.store.IsUserAdmin(userID)
	}
	comment, err := s.store.CreateIssueComment(issueID, userID, admin, content)
	if err != nil {
		if errors.Is(err, store.ErrIssueNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "issue not found"})
			return
		}
		log.Printf("create issue comment error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"comment": comment})
}
