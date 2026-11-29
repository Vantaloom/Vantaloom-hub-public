// Package mailer 是 Hub 唯一的发信出口：注册验证码之类的事务邮件。
//
// 只实现 SMTP。QQ / 163 / Cloudflare Email Sending / 绝大多数事务邮件服务都提供
// SMTP 提交入口，所以换服务商只改配置、不改代码。两种连接方式：
//
//   - 465：隐式 TLS（QQ 邮箱、163 邮箱、Cloudflare 都是这种）
//   - 587 / 25：明文连上后 STARTTLS，**拿不到 TLS 就拒绝发**——授权码绝不明文过网
//
// 配置全部来自环境变量（见 FromEnv），生产机由 start-hub.ps1 从密钥文件注入。
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

// Sender 发一封同时带纯文本与 HTML 的邮件。实现必须在 ctx 到期时放弃。
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// Message 是一封事务邮件。To 必须是单个裸地址（不带显示名）。
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Config 是 SMTP 提交所需的全部配置。
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	// From 是信封发件人与 From 头的地址。QQ / 163 要求它等于登录账号，
	// 所以缺省取 Username。
	From     string
	FromName string
	// StartTLS 为 true 时先明文连接再升级；false（端口 465 的缺省）时直接 TLS。
	StartTLS bool
	// Timeout 是一次发送（拨号 + 会话）的总上限。
	Timeout time.Duration
}

// ErrNotConfigured 表示环境里没有 SMTP 配置（HUB_SMTP_HOST 为空）。
var ErrNotConfigured = errors.New("mailer: SMTP not configured")

// FromEnv 读环境变量：
//
//	HUB_SMTP_HOST       必填，如 smtp.qq.com
//	HUB_SMTP_PORT       缺省 465
//	HUB_SMTP_USER       必填，登录账号（QQ / 163 即完整邮箱地址）
//	HUB_SMTP_PASS       必填，授权码（不是邮箱登录密码）
//	HUB_MAIL_FROM       缺省 = HUB_SMTP_USER
//	HUB_MAIL_FROM_NAME  缺省 "Vantaloom"
//	HUB_SMTP_STARTTLS   "1"/"true" 强制 STARTTLS；缺省按端口判断（465 直连 TLS，其余 STARTTLS）
//
// HUB_SMTP_HOST 为空时返回 ErrNotConfigured；其余必填项缺失返回描述性错误。
func FromEnv() (Config, error) {
	cfg := Config{
		Host:     strings.TrimSpace(os.Getenv("HUB_SMTP_HOST")),
		Username: strings.TrimSpace(os.Getenv("HUB_SMTP_USER")),
		Password: strings.TrimSpace(os.Getenv("HUB_SMTP_PASS")),
		From:     strings.TrimSpace(os.Getenv("HUB_MAIL_FROM")),
		FromName: strings.TrimSpace(os.Getenv("HUB_MAIL_FROM_NAME")),
		Port:     465,
		Timeout:  20 * time.Second,
	}
	if cfg.Host == "" {
		return cfg, ErrNotConfigured
	}
	if p := strings.TrimSpace(os.Getenv("HUB_SMTP_PORT")); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return cfg, fmt.Errorf("mailer: HUB_SMTP_PORT %q is not a valid port", p)
		}
		cfg.Port = n
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("HUB_SMTP_STARTTLS"))) {
	case "1", "true", "yes":
		cfg.StartTLS = true
	case "0", "false", "no":
		cfg.StartTLS = false
	default:
		cfg.StartTLS = cfg.Port != 465
	}
	if cfg.From == "" {
		cfg.From = cfg.Username
	}
	if cfg.FromName == "" {
		cfg.FromName = "Vantaloom"
	}
	if err := cfg.validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.Username == "" {
		return errors.New("mailer: HUB_SMTP_USER is required")
	}
	if c.Password == "" {
		return errors.New("mailer: HUB_SMTP_PASS is required")
	}
	if _, err := mail.ParseAddress(c.From); err != nil {
		return fmt.Errorf("mailer: sender address %q is invalid: %v", c.From, err)
	}
	return nil
}

// Describe 返回一行不含密码的配置摘要，给启动日志用。
func (c Config) Describe() string {
	mode := "TLS"
	if c.StartTLS {
		mode = "STARTTLS"
	}
	return fmt.Sprintf("%s:%d (%s) from %s", c.Host, c.Port, mode, c.From)
}

// SMTPSender 按 Config 每封信建一条新连接（事务邮件量小，不值得维护连接池；
// 而且 QQ / 163 会掐掉闲置连接）。
type SMTPSender struct {
	cfg Config
	// dial 可在测试里替换。
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// tlsConfig 可在测试里替换（信任自签证书）。
	tlsConfig *tls.Config
}

// NewSMTPSender 用已校验过的配置构造发信器。
func NewSMTPSender(cfg Config) (*SMTPSender, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 20 * time.Second
	}
	d := &net.Dialer{}
	return &SMTPSender{
		cfg:       cfg,
		dial:      d.DialContext,
		tlsConfig: &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12},
	}, nil
}

// Send 实现 Sender。
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	to, err := bareAddress(msg.To)
	if err != nil {
		return err
	}
	raw, err := s.build(msg, to)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	conn, err := s.dial(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mailer: dial %s: %w", addr, err)
	}
	// 截止时间一次设满：SMTP 会话里任何一步卡住都要在 Timeout 内放弃。
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	if !s.cfg.StartTLS {
		tc := tls.Client(conn, s.tlsConfig)
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return fmt.Errorf("mailer: TLS handshake with %s: %w", addr, err)
		}
		conn = tc
	}

	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("mailer: SMTP greeting from %s: %w", addr, err)
	}
	defer c.Close()

	if s.cfg.StartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("mailer: %s does not offer STARTTLS; refusing to send credentials in clear text", addr)
		}
		if err := c.StartTLS(s.tlsConfig); err != nil {
			return fmt.Errorf("mailer: STARTTLS with %s: %w", addr, err)
		}
	}

	if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
		return fmt.Errorf("mailer: SMTP auth as %s: %w", s.cfg.Username, err)
	}
	if err := c.Mail(s.cfg.From); err != nil {
		return fmt.Errorf("mailer: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("mailer: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mailer: DATA: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		w.Close()
		return fmt.Errorf("mailer: write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mailer: server rejected message: %w", err)
	}
	// QUIT 失败不影响已投递的结果。
	_ = c.Quit()
	return nil
}

// build 组装一封 multipart/alternative 的 MIME 邮件（CRLF 行尾，正文 base64）。
func (s *SMTPSender) build(msg Message, to string) ([]byte, error) {
	if hasCRLF(msg.Subject) {
		return nil, errors.New("mailer: subject contains a line break")
	}
	boundary, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	msgID, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	domain := "localhost"
	if i := strings.LastIndex(s.cfg.From, "@"); i >= 0 {
		domain = s.cfg.From[i+1:]
	}

	from := (&mail.Address{Name: s.cfg.FromName, Address: s.cfg.From}).String()
	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", from)
	header("To", to)
	header("Subject", mime.BEncoding.Encode("UTF-8", msg.Subject))
	header("Date", time.Now().Format(time.RFC1123Z))
	header("Message-ID", "<"+msgID+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")

	part := func(contentType, body string) {
		b.WriteString("--" + boundary + "\r\n")
		header("Content-Type", contentType+"; charset=UTF-8")
		header("Content-Transfer-Encoding", "base64")
		b.WriteString("\r\n")
		writeBase64Lines(&b, []byte(body))
	}
	part("text/plain", msg.Text)
	if msg.HTML != "" {
		part("text/html", msg.HTML)
	}
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes(), nil
}

// bareAddress 要求收件人是一个不带显示名、不含换行的裸地址。
func bareAddress(raw string) (string, error) {
	if hasCRLF(raw) {
		return "", errors.New("mailer: recipient contains a line break")
	}
	a, err := mail.ParseAddress(raw)
	if err != nil || a.Address != strings.TrimSpace(raw) {
		return "", fmt.Errorf("mailer: recipient %q is not a bare address", raw)
	}
	return a.Address, nil
}

func hasCRLF(s string) bool { return strings.ContainsAny(s, "\r\n") }

func writeBase64Lines(b *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	if enc != "" {
		b.WriteString(enc + "\r\n")
	}
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
