package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/vantaloom/hub/internal/signaling"
)

// maxHookFireBodyBytes caps the inbound webhook body the Hub relays into the
// target machine's local fire endpoint. Mirrors the local endpoint's 64KB cap so
// {{payload}} stays bounded.
const maxHookFireBodyBytes = 64 << 10

// handleFireHook relays an external inbound webhook to a specific machine's local
// app, waking the agent behind the hook identified by {token}. It is the PUBLIC,
// internet-reachable counterpart to the local app's
// POST /v1/agent/hooks/{token}/fire — registered OUTSIDE the JWT middleware
// because the {token} IS the secret (like the local endpoint and like telemetry
// ingest). The (capped) POST body is carried through so it reaches the woken
// agent as {{payload}}.
//
// POST /api/hooks/{machineId}/{token}/fire
//
// Status mapping (from the machine's local response):
//   - 204 → 204 (hook fired)
//   - 404 → 404 (no matching hook / unknown token on that machine)
//   - 503 → 503 (the machine's hook engine isn't running)
//   - machine offline / no response in time → 502 / 504
func (s *Server) handleFireHook(w http.ResponseWriter, r *http.Request) {
	machineID := strings.TrimSpace(r.PathValue("machineId"))
	token := strings.TrimSpace(r.PathValue("token"))
	if machineID == "" || token == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "machineId 和 token 不能为空"})
		return
	}

	// Best-effort per-machine rate limit (reuses the telemetry token-bucket).
	if !s.hookFire.allow("hook:" + machineID) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "请求过于频繁，请稍后再试"})
		return
	}

	// Read the capped body; reject anything larger so a single caller can't push
	// an oversized payload through the relay.
	body, err := io.ReadAll(io.LimitReader(r.Body, maxHookFireBodyBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取请求体失败"})
		return
	}
	if len(body) > maxHookFireBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "请求体过大（上限 64KB）"})
		return
	}

	status, respBody, err := s.signaling.CallMachineAPI(
		r.Context(),
		machineID,
		http.MethodPost,
		"/v1/agent/hooks/"+token+"/fire",
		body,
		nil,
	)
	if err != nil {
		// Distinguish "machine unreachable" (no live connection) from "timed out
		// waiting for the machine's response".
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "超时") {
			writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "目标机器响应超时"})
			return
		}
		if signaling.IsMachineUnreachable(err) {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		// The machine returned a non-empty error envelope (with a status). Pass
		// the machine's status through when present; otherwise treat as upstream
		// gateway failure.
		if status > 0 {
			passThroughHookResponse(w, status, respBody)
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	passThroughHookResponse(w, status, respBody)
}

// passThroughHookResponse writes the machine's status + body back to the HTTP
// client. A 204 carries no body; for other statuses the machine's JSON body (an
// errorResponse like {"error":"..."}) is forwarded so the caller sees why.
func passThroughHookResponse(w http.ResponseWriter, status int, body []byte) {
	if status == 0 {
		status = http.StatusBadGateway
	}
	if status == http.StatusNoContent || len(body) == 0 {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
