package api

import (
	"log"
	"net/http"

	"github.com/vantaloom/hub/internal/auth"
)

// 用户自己的 Hub API 密钥（/api/keys）。0.16.63 下线转卖模型 API 之前它们住在
// llm_proxy.go 里，和被计费的 /v1 网关共用一个文件；网关删了，这三条与它无关的
// 账号级端点搬到这里单独放着。

// handleListApiKeys lists API keys for the authenticated user.
func (s *Server) handleListApiKeys(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())

	keys, err := s.store.ListApiKeysByUser(userID)
	if err != nil {
		log.Printf("list api keys error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	if keys == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}

	writeJSON(w, http.StatusOK, keys)
}

func (s *Server) handleCreateApiKey(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())

	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}

	// Generate the key
	fullKey, prefix := auth.GenerateAPIKey()
	keyHash := auth.HashAPIKey(fullKey)

	apiKey, err := s.store.CreateApiKey(userID, req.Name, keyHash, prefix)
	if err != nil {
		log.Printf("create api key error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	// Return the full key only on creation
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        apiKey.ID,
		"name":      apiKey.Name,
		"key":       fullKey,
		"keyPrefix": apiKey.KeyPrefix,
		"createdAt": apiKey.CreatedAt,
	})
}

func (s *Server) handleDeleteApiKey(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	keyID := r.PathValue("id")

	if err := s.store.DeleteApiKey(keyID, userID); err != nil {
		log.Printf("delete api key error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
