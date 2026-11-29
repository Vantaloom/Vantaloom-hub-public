package daemon

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveMgmtPort_HubIdentifyVsForeignBackoff(t *testing.T) {
	tmp := t.TempDir()

	// Case 1: Foreign (non-Hub) TCP/HTTP server occupies requested port -> MUST back off!
	foreignLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	foreignPort := foreignLn.Addr().(*net.TCPAddr).Port
	foreignSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("nginx welcome"))
		}),
	}
	go func() { _ = foreignSrv.Serve(foreignLn) }()
	defer foreignSrv.Close()

	res, err := ResolveMgmtPort(foreignPort, tmp, false)
	if err != nil {
		t.Fatalf("ResolveMgmtPort on foreign port failed: %v", err)
	}
	if res.Action != ActionBackedOff || res.Port == foreignPort || res.BackedOffFrom != foreignPort {
		t.Fatalf("expected ActionBackedOff away from %d, got %+v", foreignPort, res)
	}

	// Case 2: Vantaloom Hub Ops occupies requested port -> MUST detect IsHub and attach cleanly!
	hubLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hubPort := hubLn.Addr().(*net.TCPAddr).Port
	hubSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/ops/identify" {
				_ = json.NewEncoder(w).Encode(IdentifyInfo{
					Service:       "vantaloom-hub-ops",
					Version:       "0.25.0",
					PID:           os.Getpid(),
					MgmtPort:      hubPort,
					PublicHost:    "0.0.0.0",
					PublicPort:    6050,
					PublicAddr:    "0.0.0.0:6050",
					PublicRunning: true,
				})
				return
			}
			http.NotFound(w, r)
		}),
	}
	go func() { _ = hubSrv.Serve(hubLn) }()
	defer hubSrv.Close()

	res2, err := ResolveMgmtPort(hubPort, tmp, false)
	if err != nil {
		t.Fatalf("ResolveMgmtPort on Hub port failed: %v", err)
	}
	if res2.Action != ActionAlreadyRunning || res2.Port != hubPort || res2.Identify == nil {
		t.Fatalf("expected ActionAlreadyRunning on %d, got %+v", hubPort, res2)
	}
}

func TestRotatingFileWriter_RotatesWithinBounds(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "logs", "hub.log")
	w, err := NewRotatingFileWriter(logPath, 512, 2)
	if err != nil {
		t.Fatal(err)
	}
	line := append(bytes.Repeat([]byte("A"), 200), '\n')
	for i := 0; i < 6; i++ {
		if _, err := w.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()

	for _, suffix := range []string{"", ".1", ".2"} {
		if _, err := os.Stat(logPath + suffix); err != nil {
			t.Fatalf("expected rotated log %s%s to exist: %v", logPath, suffix, err)
		}
	}
	if _, err := os.Stat(logPath + ".3"); err == nil {
		t.Fatalf("expected backup > maxBackups (.3) to be pruned")
	}
}
