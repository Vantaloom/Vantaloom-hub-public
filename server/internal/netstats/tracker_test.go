package netstats

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

func TestMeteredListenerAndRateComputation(t *testing.T) {
	tr := NewTracker()
	t0 := time.Now()
	tr.SampleNow(t0)

	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen error: %v", err)
	}
	ln := tr.WrapListener(ChanDirectTLS, rawLn)
	defer ln.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		srvConn, err := ln.Accept()
		if err != nil {
			return
		}
		buf := make([]byte, 1024)
		n, _ := srvConn.Read(buf)
		_, _ = srvConn.Write(buf[:n])
		_ = srvConn.Close()
	}()

	cli, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial error: %v", err)
	}
	payload := make([]byte, 500)
	if _, err := cli.Write(payload); err != nil {
		t.Fatalf("write error: %v", err)
	}
	_, _ = io.ReadFull(cli, payload)
	_ = cli.Close()
	<-done

	tr.SampleNow(t0.Add(1 * time.Second))
	snap := tr.Snapshot(nil)
	if snap.TotalBytes != 1000 {
		t.Fatalf("expected 1000 total bytes, got %d", snap.TotalBytes)
	}
	if snap.TotalBps < 900 {
		t.Fatalf("expected ~1000 B/s rate, got %d", snap.TotalBps)
	}
	if snap.TotalActiveConn != 0 {
		t.Fatalf("expected 0 active conns after close, got %d", snap.TotalActiveConn)
	}
}

func TestAnomalyRateLimitSuppression(t *testing.T) {
	tr := NewTracker()
	var mu sync.Mutex
	var events []string
	tr.SetAuditSink(func(event, source, detail string) {
		mu.Lock()
		events = append(events, event+":"+source+":"+detail)
		mu.Unlock()
	})

	for i := 0; i < 20; i++ {
		tr.RecordAnomaly(ChanDirectTLS, "net_direct_invalid_token", "198.51.100.7", "invalid bearer token")
	}

	mu.Lock()
	got := len(events)
	mu.Unlock()
	if got != 3 {
		t.Fatalf("expected rate-limiter to emit at most 3 immediate audit entries per minute, got %d", got)
	}
}
