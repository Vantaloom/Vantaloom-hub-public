package relay

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func pinnedDialer(t *testing.T, spki string) *websocket.Dialer {
	t.Helper()
	return &websocket.Dialer{
		HandshakeTimeout: 5 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			MinVersion:         tls.VersionTLS13,
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				cert, err := x509.ParseCertificate(raw[0])
				if err != nil {
					return err
				}
				der, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
				if err != nil {
					return err
				}
				sum := sha256.Sum256(der)
				if hex.EncodeToString(sum[:]) != spki {
					return errors.New("spki mismatch")
				}
				return nil
			},
		},
	}
}

// TestWSSDirectServesRelayWithQUICCertificate：直连 WSS 用的就是 QUIC 中继那把证书
// （客户端按同一个 relaySpki 钉扎），HELLO 能登记；钉错指纹握手失败；只挂中继这一条路。
func TestWSSDirectServesRelayWithQUICCertificate(t *testing.T) {
	s := NewServer("127.0.0.1:0")
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()
	if s.WSSDirectAddr() != "" {
		t.Fatal("没起直连监听时不该有坐标")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// 加挂的路由（云空间隧道入口就是这么挂的）：带方法的 pattern 照样生效，别的方法不放行。
	s.SetDirectHandler("GET /api/extra", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	bound, err := s.ServeWSSDirect(ctx, "127.0.0.1:0", "203.0.113.5:443")
	if err != nil {
		t.Fatalf("ServeWSSDirect: %v", err)
	}
	if got := s.WSSDirectAddr(); got != "203.0.113.5:443" {
		t.Fatalf("WSSDirectAddr = %q", got)
	}

	url := "wss://" + bound.String() + "/api/loom-relay"
	header := http.Header{}
	header.Set("Authorization", "Bearer "+token(t, "user-1"))

	ws, _, err := pinnedDialer(t, s.SPKIFingerprint()).Dial(url, header)
	if err != nil {
		t.Fatalf("按 relaySpki 钉扎拨直连 WSS 失败: %v", err)
	}
	defer ws.Close()
	raw, _ := json.Marshal(map[string]string{"type": MsgHello, "machineId": "m-A"})
	if err := ws.WriteMessage(websocket.TextMessage, append(raw, '\n')); err != nil {
		t.Fatalf("发 HELLO: %v", err)
	}
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("读 HELLO 回帧: %v", err)
	}
	var reply Message
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &reply); err != nil || reply.Type != MsgHelloOK {
		t.Fatalf("HELLO 回 %q（%s）%v", reply.Type, reply.Reason, err)
	}
	if !strings.HasPrefix(reply.ObservedAddr, "127.0.0.1:") {
		t.Fatalf("直连路径的反射地址应是真实对端，got %q", reply.ObservedAddr)
	}

	if _, _, err := pinnedDialer(t, strings.Repeat("0", 64)).Dial(url, header); err == nil {
		t.Fatal("钉错指纹也握手成功了——中间人可以冒充中继")
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get("https://" + bound.String() + "/api/health")
	if err != nil {
		t.Fatalf("GET 其他路径: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("直连端口只该挂中继，/api/health 回了 %d", resp.StatusCode)
	}
	if resp, err := client.Get("https://" + bound.String() + "/api/extra"); err != nil || resp.StatusCode != http.StatusTeapot {
		t.Fatalf("加挂的 GET 路由没生效: %v %v", resp, err)
	} else {
		resp.Body.Close()
	}
	if resp, err := client.Post("https://"+bound.String()+"/api/extra", "text/plain", nil); err != nil || resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("加挂的路由只该放行 GET: %v %v", resp, err)
	} else {
		resp.Body.Close()
	}

	cancel()
	deadline := time.Now().Add(3 * time.Second)
	for s.WSSDirectAddr() != "" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if s.WSSDirectAddr() != "" {
		t.Fatal("监听关闭后坐标还在——会给客户端下发死地址")
	}
}
