package signaling

import (
	"encoding/json"
	"strings"
)

// SendSignalToMachine delivers a Hub-originated SignalMessage envelope to a specific
// online machine owned by userID (e.g., directional-access-request / directional-edge-updated).
func (s *Server) SendSignalToMachine(userID, targetID string, msg SignalMessage) bool {
	if s == nil || strings.TrimSpace(userID) == "" || strings.TrimSpace(targetID) == "" {
		return false
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return false
	}
	return s.relayToAccountMachine(userID, targetID, raw)
}
