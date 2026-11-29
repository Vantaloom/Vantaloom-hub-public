package models

import (
	"encoding/json"
	"time"
)

// TelemetryReport is an opt-in, NON-PRIVATE network-diagnostic report sent by a
// local app when an outbound provider request fails (or for diagnostics). It is
// deliberately identity-free: DeviceID is a client-supplied stable RANDOM id (a
// correlation handle), NOT a hardware id or user id. The report carries enough
// environment + network-stack context for an operator (Claude) to diagnose
// connectivity/TLS/proxy errors without any PII.
type TelemetryReport struct {
	ID         string `json:"id"`
	DeviceID   string `json:"deviceId"`   // client-supplied stable random id (not identity)
	AppVersion string `json:"appVersion"` // runtime/app version
	OS         string `json:"os"`         // runtime.GOOS
	Arch       string `json:"arch"`       // runtime.GOARCH
	GoVersion  string `json:"goVersion"`  // runtime.Version()
	NumCPU     int    `json:"numCpu"`
	Locale     string `json:"locale"` // e.g. zh-CN
	TZ         string `json:"tz"`     // IANA tz name, e.g. Asia/Shanghai

	// Network is the network-stack snapshot at the time of the error, stored as a
	// raw JSON object so the client can evolve the shape without a schema
	// migration. Well-known keys: proxyMode (string), enableUTLS (bool),
	// enableBrowserHeaders (bool), systemProxyDetected (bool), fallbackTried (bool).
	// Always a valid JSON value; defaults to {} when omitted.
	Network json.RawMessage `json:"network"`

	ProviderName string `json:"providerName"` // logical provider/channel name
	ProviderHost string `json:"providerHost"` // host only (no path/query/credentials)
	StatusCode   int    `json:"statusCode"`   // HTTP status if any, else 0
	ErrorKind    string `json:"errorKind"`    // coarse class, e.g. tls_reset | timeout | dns | http_error
	Message      string `json:"message"`      // full error text, capped ~8KB server-side
	FallbackPath string `json:"fallbackPath"` // which fallback path was taken, if any

	OccurredAt     time.Time `json:"occurredAt"`               // client timestamp
	ReceivedAt     time.Time `json:"receivedAt"`               // server timestamp (stamped on ingest)
	ClientIPCoarse string    `json:"clientIpCoarse,omitempty"` // coarse /24 (IPv4) or omitted for privacy
}
