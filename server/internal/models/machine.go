package models

import "encoding/json"

// PeerMachineInfo represents another machine owned by the same account (user).
type PeerMachineInfo struct {
	ID                 string          `json:"id"`
	Name               string          `json:"name"`
	Platform           string          `json:"platform"`
	Arch               string          `json:"arch"`
	Status             string          `json:"status"`
	Reachable          bool            `json:"reachable"`
	OverlayFingerprint string          `json:"overlayFingerprint"`
	OverlayEndpoints   json.RawMessage `json:"overlayEndpoints"`
	PublicIP           string          `json:"publicIp"`
	LocalIP            string          `json:"localIp"`
	LastHeartbeat      string          `json:"lastHeartbeat"`
	OwnerID            string          `json:"ownerId"`
	OwnerName          string          `json:"ownerName"`
	Role               string          `json:"role,omitempty"`
}
