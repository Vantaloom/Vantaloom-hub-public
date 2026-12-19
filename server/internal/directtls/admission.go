package directtls

import (
	"net"
	"sync"
	"time"
)

// Reject excess connections before starting TLS, including idle or upgraded sockets.
type admissionListener struct {
	net.Listener
	active   chan struct{}
	window   time.Time
	accepted int
	perIP    map[string]int
}

func (l *admissionListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		now := time.Now()
		if now.Sub(l.window) >= time.Second {
			l.window = now
			l.accepted = 0
			l.perIP = make(map[string]int)
		}
		host, _, err := net.SplitHostPort(c.RemoteAddr().String())
		if err != nil || l.accepted >= 128 || l.perIP[host] >= 32 {
			c.Close()
			continue
		}
		select {
		case l.active <- struct{}{}:
			l.accepted++
			l.perIP[host]++
			return &admittedConn{Conn: c, release: sync.OnceFunc(func() { <-l.active })}, nil
		default:
			c.Close()
		}
	}
}

type admittedConn struct {
	net.Conn
	release func()
}

func (c *admittedConn) Close() error {
	defer c.release()
	return c.Conn.Close()
}
