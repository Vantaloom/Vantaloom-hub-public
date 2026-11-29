package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/searchchan"
)

// searchUpstreamTimeout bounds a single upstream search call. Grok-style search
// backends can be slow, so we allow a generous window.
const searchUpstreamTimeout = 60 * time.Second

// searchHTTP is the shared outbound client for the search upstream. It used to
// be borrowed from the CPA sidecar client (s.cpa.HTTP); CPA was removed in
// 0.16.63, so the gateway now owns its transport. Tuned for connection reuse;
// no client-level timeout because each request carries its own context deadline
// (searchUpstreamTimeout).
var searchHTTP = sync.OnceValue(func() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:          256,
			MaxIdleConnsPerHost:   64,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			ForceAttemptHTTP2:     true,
		},
	}
})

// gatewayID generates a usage-record id consistent with the store's hex ids
// (store.newID is unexported, so we mirror it here).
func gatewayID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// handleSearch is the metered search gateway for POST /api/search. It is JWT
// protected (registered on the protected submux), charges an admin-configured
// FLAT per-search price from the user's balance, forwards the query to the
// selected search channel (search_channels.go; the built-in Tavily-shaped one when
// none is selected) and returns the results normalized to the Tavily shape,
// refunding the charge and recording a failed usage record on any upstream failure.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	userID := auth.UserIDFromContext(r.Context())
	if userID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	var req struct {
		Query      string `json:"query"`
		Count      int    `json:"count"`
		MaxResults int    `json:"max_results"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "query is required"})
		return
	}

	// Resolve the requested result count: max_results, then count, else default.
	n := req.MaxResults
	if n == 0 {
		n = req.Count
	}
	if n == 0 {
		n = 8
	}
	if n < 1 {
		n = 1
	}
	if n > 20 {
		n = 20
	}

	// Flat per-search charge (0 = free). Debit up front; refund on any failure.
	price, _ := s.store.GetFlatSearchPrice()
	charged := false
	if price > 0 {
		ok, _, err := s.store.TryDebitBalance(userID, price)
		if err != nil {
			log.Printf("[search] debit error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		if !ok {
			writeJSON(w, http.StatusPaymentRequired, map[string]string{"error": "insufficient balance"})
			return
		}
		charged = true
	}

	// refund returns the charge (best-effort) when the request can't be fulfilled.
	refund := func() {
		if charged {
			if _, err := s.store.CreditBalance(userID, price); err != nil {
				log.Printf("[search] refund error: %v", err)
			}
		}
	}

	// 检索渠道：管理员在「搜索计费」页选用的，没有就用内置的（启动参数）。见 search_channels.go。
	channel, channelName, configured, err := s.currentSearchChannel()
	if err != nil {
		refund()
		log.Printf("[search] resolve channel error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if !configured {
		refund()
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "search not configured"})
		return
	}

	// recordFailure refunds, logs a failed usage record, and returns 502 without
	// leaking the upstream body/url.
	recordFailure := func(statusCode int) {
		refund()
		s.store.Usage.Enqueue(models.UsageRecord{
			ID:         gatewayID(),
			UserID:     userID,
			ModelID:    "search",
			Channel:    "search",
			CostMicro:  0,
			Success:    false,
			StatusCode: statusCode,
			LatencyMs:  time.Since(start).Milliseconds(),
			CreatedAt:  start,
		})
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "search upstream failed"})
	}

	ctx, cancel := context.WithTimeout(r.Context(), searchUpstreamTimeout)
	defer cancel()
	results, err := searchchan.Search(ctx, searchHTTP(), channel, req.Query, n)
	if err != nil {
		// 错误里没有网址与 Key（searchchan 已经去掉）；上游的回答只截了一小段。
		log.Printf("[search] upstream %s (%s) failed: %v", channelName, channel.Provider, err)
		status := http.StatusBadGateway
		var upstream *searchchan.UpstreamError
		if errors.As(err, &upstream) {
			status = upstream.Status
		}
		recordFailure(status)
		return
	}
	if results == nil {
		results = []searchchan.Result{}
	}

	// 不管上游是哪家，回给客户端的都是 Tavily 形状（本体按这个解析）。
	writeJSON(w, http.StatusOK, searchchan.Response{Query: req.Query, Results: results})

	s.store.Usage.Enqueue(models.UsageRecord{
		ID:         gatewayID(),
		UserID:     userID,
		ModelID:    "search",
		Channel:    "search",
		CostMicro:  price,
		Success:    true,
		StatusCode: 200,
		LatencyMs:  time.Since(start).Milliseconds(),
		CreatedAt:  start,
	})
}
