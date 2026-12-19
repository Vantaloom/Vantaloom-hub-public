package api

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const probeALPN = "loomnet-public-check/1"

func internetAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return true
}

// Resolve once. Never accept forwarded headers as proof of address.
func publicAddress(ctx context.Context, remote, host string, port int) (string, error) {
	source, err := netip.ParseAddrPort(remote)
	if err != nil || !internetAddress(source.Addr()) || port < 1 || port > 65535 {
		return "", errors.New("Hub 未直接观察到可验证的公网地址或端口无效")
	}
	ip := source.Addr().Unmap()
	host = strings.TrimSpace(host)
	if host != "" && host != ip.String() {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return "", errors.New("公网域名解析失败")
		}
		match := false
		for _, v := range ips {
			if !internetAddress(v) {
				return "", errors.New("域名包含非公网地址")
			}
			if v.Unmap() == ip {
				match = true
			}
		}
		if !match {
			return "", errors.New("公网地址与 Hub 观察到的源地址不一致")
		}
	}
	return net.JoinHostPort(ip.String(), strconv.Itoa(port)), nil
}

func probePublic(ctx context.Context, addr, fp string) error {
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{probeALPN},
		// Self-signed device certificate, pinned to the registered SPKI.
		InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
			if cs.NegotiatedProtocol != probeALPN || len(cs.PeerCertificates) == 0 || fmt.Sprintf("%x", sha256.Sum256(cs.PeerCertificates[0].RawSubjectPublicKeyInfo)) != fp {
				return errors.New("公网端口设备身份不匹配")
			}
			return nil
		}}
	d := tls.Dialer{Config: cfg}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return errors.New("公网 TCP 回连或设备 TLS 身份校验失败")
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	var nonce [32]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return err
	}
	if _, err = c.Write(nonce[:]); err != nil {
		return err
	}
	var proof [32]byte
	if _, err = io.ReadFull(c, proof[:]); err != nil || proof != sha256.Sum256(nonce[:]) {
		return errors.New("公网入口挑战校验失败")
	}
	return nil
}

func verifyPublicCommand(cmd publicEnvelope, fp string) bool {
	key, err := hex.DecodeString(cmd.Key)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	der, err := x509.MarshalPKIXPublicKey(ed25519.PublicKey(key))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(der)) != fp {
		return false
	}
	return ed25519.Verify(key, append([]byte("loomnet-public-v1\n"), cmd.Payload...), cmd.Signature)
}
