package api

import (
	"context"
	"crypto/tls"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	channelPingInterval = 60 * time.Second
	channelPingTimeout  = 3 * time.Second
	channelPingStaleTTL = 2 * time.Minute
	channelPingMinGap   = 10 * time.Second
)

type channelPingSample struct {
	pingMs   int64
	baseURL  string
	probedAt time.Time
}

type channelPingTarget struct {
	id      string
	baseURL string
}

type channelPingCache struct {
	mu          sync.RWMutex
	entries     map[string]channelPingSample
	probing     bool
	lastTrigger time.Time
}

func newChannelPingCache() *channelPingCache {
	return &channelPingCache{
		entries: make(map[string]channelPingSample),
	}
}

func (c *channelPingCache) get(id string) int64 {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.entries[id]
	if !ok || time.Since(s.probedAt) > 5*time.Minute {
		return 0
	}
	return s.pingMs
}

func (c *channelPingCache) isFresh(id string) bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.entries[id]
	return ok && time.Since(s.probedAt) <= channelPingStaleTTL
}

// probeEndpointRTT measures lightweight TCP (or TCP+TLS) handshake latency to rawURL
// without issuing any HTTP/LLM API request or consuming tokens.
func probeEndpointRTT(ctx context.Context, rawURL string) int64 {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return 0
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return 0
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return 0
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	addr := net.JoinHostPort(host, port)

	pctx, cancel := context.WithTimeout(ctx, channelPingTimeout)
	defer cancel()

	dialer := &net.Dialer{Timeout: channelPingTimeout}
	start := time.Now()
	conn, err := dialer.DialContext(pctx, "tcp", addr)
	if err != nil {
		return 0
	}
	if scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(pctx); err != nil {
			_ = conn.Close()
			return 0
		}
		_ = tlsConn.Close()
	} else {
		_ = conn.Close()
	}
	ms := time.Since(start).Milliseconds()
	if ms < 1 {
		ms = 1
	}
	return ms
}

func (s *Server) collectChannelPingTargets() []channelPingTarget {
	if s.store == nil {
		return nil
	}
	var targets []channelPingTarget
	if providers, err := s.store.ListOfficialProviders(); err == nil {
		for _, p := range providers {
			if p.Enabled && strings.TrimSpace(p.BaseURL) != "" {
				targets = append(targets, channelPingTarget{id: p.ID, baseURL: p.BaseURL})
			}
		}
	}
	if jevCfg, err := s.store.GetJevConfig(); err == nil {
		for _, u := range jevCfg.Upstreams {
			if u.Enabled && strings.TrimSpace(u.BaseURL) != "" {
				targets = append(targets, channelPingTarget{id: "ch_jev", baseURL: u.BaseURL})
				break
			}
		}
	}
	return targets
}

func (s *Server) probeAllChannels(ctx context.Context) {
	if s.channelPinger == nil {
		return
	}
	s.channelPinger.mu.Lock()
	if s.channelPinger.probing {
		s.channelPinger.mu.Unlock()
		return
	}
	s.channelPinger.probing = true
	s.channelPinger.lastTrigger = time.Now()
	s.channelPinger.mu.Unlock()

	defer func() {
		s.channelPinger.mu.Lock()
		s.channelPinger.probing = false
		s.channelPinger.mu.Unlock()
	}()

	targets := s.collectChannelPingTargets()
	if len(targets) == 0 {
		return
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	results := make([]channelPingSample, len(targets))
	now := time.Now()

	for i, tgt := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, t channelPingTarget) {
			defer wg.Done()
			defer func() { <-sem }()
			ms := probeEndpointRTT(ctx, t.baseURL)
			results[idx] = channelPingSample{
				pingMs:   ms,
				baseURL:  t.baseURL,
				probedAt: now,
			}
		}(i, tgt)
	}
	wg.Wait()

	s.channelPinger.mu.Lock()
	for i, tgt := range targets {
		s.channelPinger.entries[tgt.id] = results[i]
	}
	s.channelPinger.mu.Unlock()
}

// TriggerChannelPingAsync kicks off a rate-limited background ping refresh.
func (s *Server) TriggerChannelPingAsync() {
	if s.channelPinger == nil {
		return
	}
	s.channelPinger.mu.Lock()
	if s.channelPinger.probing || time.Since(s.channelPinger.lastTrigger) < channelPingMinGap {
		s.channelPinger.mu.Unlock()
		return
	}
	s.channelPinger.mu.Unlock()

	go s.probeAllChannels(context.Background())
}

// RunChannelPingProber periodically probes enabled official channel endpoints (TCP/TLS RTT only).
func (s *Server) RunChannelPingProber(ctx context.Context) {
	s.probeAllChannels(ctx)
	ticker := time.NewTicker(channelPingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.probeAllChannels(ctx)
		}
	}
}
