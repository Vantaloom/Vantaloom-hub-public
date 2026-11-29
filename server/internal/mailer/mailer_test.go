package mailer

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// 用一个进程内的真 SMTP 服务器（TLS + AUTH PLAIN + DATA）把客户端整条线路跑一遍：
// 握手、认证、信封、MIME 编码。只 mock 掉 Send 的测试什么都证明不了。

type fakeSMTP struct {
	addr     string
	startTLS bool // true: 明文连上、宣告 STARTTLS；false: 465 式隐式 TLS
	offerTLS bool // startTLS 模式下是否真的宣告 STARTTLS

	mu       sync.Mutex
	authUser string
	authPass string
	mailFrom string
	rcpt     []string
	data     string
	sawAuth  bool
}

func selfSignedTLS(t *testing.T) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, pool
}

func startFakeSMTP(t *testing.T, srvTLS *tls.Config, startTLS, offerTLS bool) *fakeSMTP {
	t.Helper()
	var ln net.Listener
	var err error
	if startTLS {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	} else {
		ln, err = tls.Listen("tcp", "127.0.0.1:0", srvTLS)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{addr: ln.Addr().String(), startTLS: startTLS, offerTLS: offerTLS}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c, srvTLS)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(c net.Conn, srvTLS *tls.Config) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := func(s string) { io.WriteString(c, s+"\r\n") }
	w("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch verb {
		case "EHLO", "HELO":
			if f.startTLS && f.offerTLS {
				if _, isTLS := c.(*tls.Conn); !isTLS {
					w("250-fake")
					w("250 STARTTLS")
					continue
				}
			}
			w("250-fake")
			w("250 AUTH PLAIN LOGIN")
		case "STARTTLS":
			w("220 go ahead")
			tc := tls.Server(c, srvTLS)
			if tc.Handshake() != nil {
				return
			}
			c = tc
			r = bufio.NewReader(c)
		case "AUTH":
			parts := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(parts[len(parts)-1])
			fields := strings.Split(string(raw), "\x00")
			f.mu.Lock()
			f.sawAuth = true
			if len(fields) == 3 {
				f.authUser, f.authPass = fields[1], fields[2]
			}
			f.mu.Unlock()
			w("235 ok")
		case "MAIL":
			f.mu.Lock()
			f.mailFrom = line
			f.mu.Unlock()
			w("250 ok")
		case "RCPT":
			f.mu.Lock()
			f.rcpt = append(f.rcpt, line)
			f.mu.Unlock()
			w("250 ok")
		case "DATA":
			w("354 send it")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.data = b.String()
			f.mu.Unlock()
			w("250 queued")
		case "QUIT":
			w("221 bye")
			return
		default:
			w("502 unknown")
		}
	}
}

func newTestSender(t *testing.T, f *fakeSMTP, pool *x509.CertPool) *SMTPSender {
	t.Helper()
	host, portStr, _ := net.SplitHostPort(f.addr)
	port, _ := strconv.Atoi(portStr)
	s, err := NewSMTPSender(Config{
		Host: host, Port: port, Username: "hub@example.com", Password: "auth-code",
		From: "hub@example.com", FromName: "Vantaloom", StartTLS: f.startTLS, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.tlsConfig = &tls.Config{RootCAs: pool, ServerName: host}
	return s
}

func TestSendOverImplicitTLS(t *testing.T) {
	srvTLS, pool := selfSignedTLS(t)
	f := startFakeSMTP(t, srvTLS, false, false)
	s := newTestSender(t, f, pool)

	err := s.Send(context.Background(), Message{
		To: "alice@qq.com", Subject: "Vantaloom 注册验证码：123456",
		Text: "你的验证码是：123456", HTML: "<p>你的验证码是：<b>123456</b></p>",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.authUser != "hub@example.com" || f.authPass != "auth-code" {
		t.Errorf("AUTH PLAIN 凭据不对：user=%q", f.authUser)
	}
	if !strings.Contains(f.mailFrom, "<hub@example.com>") || len(f.rcpt) != 1 || !strings.Contains(f.rcpt[0], "<alice@qq.com>") {
		t.Errorf("信封不对：from=%q rcpt=%v", f.mailFrom, f.rcpt)
	}

	msg, err := mail.ReadMessage(strings.NewReader(f.data))
	if err != nil {
		t.Fatalf("服务器收到的不是合法邮件：%v\n%s", err, f.data)
	}
	subj, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subj != "Vantaloom 注册验证码：123456" {
		t.Errorf("Subject 解码 = %q (%v)", subj, err)
	}
	from, err := mail.ParseAddress(msg.Header.Get("From"))
	if err != nil || from.Name != "Vantaloom" || from.Address != "hub@example.com" {
		t.Errorf("From = %v (%v)", from, err)
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	var types, bodies []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(p)
		dec, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(raw), "\r\n", ""))
		if err != nil {
			t.Fatalf("正文不是合法 base64：%v", err)
		}
		types = append(types, p.Header.Get("Content-Type"))
		bodies = append(bodies, string(dec))
	}
	if len(types) != 2 || !strings.HasPrefix(types[0], "text/plain") || !strings.HasPrefix(types[1], "text/html") {
		t.Errorf("应是 text/plain + text/html 两段，得到 %v", types)
	}
	if len(bodies) == 2 && (!strings.Contains(bodies[0], "123456") || !strings.Contains(bodies[1], "<b>123456</b>")) {
		t.Errorf("正文解码后不对：%q", bodies)
	}
}

func TestSendOverSTARTTLS(t *testing.T) {
	srvTLS, pool := selfSignedTLS(t)
	f := startFakeSMTP(t, srvTLS, true, true)
	s := newTestSender(t, f, pool)
	if err := s.Send(context.Background(), Message{To: "bob@163.com", Subject: "hi", Text: "hello"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.authPass != "auth-code" {
		t.Error("STARTTLS 之后应完成 AUTH")
	}
}

// 服务器不提供 STARTTLS 时必须拒绝发送——绝不能把授权码明文发出去。
func TestRefusesPlaintextAuth(t *testing.T) {
	srvTLS, pool := selfSignedTLS(t)
	f := startFakeSMTP(t, srvTLS, true, false)
	s := newTestSender(t, f, pool)
	err := s.Send(context.Background(), Message{To: "bob@163.com", Subject: "hi", Text: "hello"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("没有 STARTTLS 时应拒绝发送，得到 %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sawAuth {
		t.Fatal("凭据在明文连接上发出去了")
	}
}

func TestRejectsHeaderInjection(t *testing.T) {
	srvTLS, pool := selfSignedTLS(t)
	f := startFakeSMTP(t, srvTLS, false, false)
	s := newTestSender(t, f, pool)
	for _, m := range []Message{
		{To: "a@qq.com\r\nBcc: evil@example.com", Subject: "x", Text: "x"},
		{To: "a@qq.com", Subject: "x\r\nBcc: evil@example.com", Text: "x"},
		{To: "Name <a@qq.com>", Subject: "x", Text: "x"},
	} {
		if err := s.Send(context.Background(), m); err == nil {
			t.Errorf("应拒绝 %+v", m)
		}
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("HUB_SMTP_HOST", "")
	if _, err := FromEnv(); err != ErrNotConfigured {
		t.Errorf("没有 HOST 应报 ErrNotConfigured，得到 %v", err)
	}
	t.Setenv("HUB_SMTP_HOST", "smtp.example.com")
	t.Setenv("HUB_SMTP_USER", "hub@example.com")
	t.Setenv("HUB_SMTP_PASS", "")
	if _, err := FromEnv(); err == nil {
		t.Error("缺授权码应报错")
	}
	t.Setenv("HUB_SMTP_PASS", "SECRET-AUTH-CODE")
	t.Setenv("HUB_SMTP_PORT", "")
	t.Setenv("HUB_SMTP_STARTTLS", "")
	t.Setenv("HUB_MAIL_FROM", "")
	t.Setenv("HUB_MAIL_FROM_NAME", "")
	cfg, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 465 || cfg.StartTLS || cfg.From != "hub@example.com" || cfg.FromName != "Vantaloom" {
		t.Errorf("缺省值不对：%+v", cfg)
	}
	if strings.Contains(cfg.Describe(), "SECRET-AUTH-CODE") {
		t.Error("Describe 进启动日志，绝不能带授权码")
	}
	t.Setenv("HUB_SMTP_PORT", "587")
	if cfg, _ := FromEnv(); !cfg.StartTLS {
		t.Error("587 缺省应走 STARTTLS")
	}
}
