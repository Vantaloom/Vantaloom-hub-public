package api

import (
	"errors"
	"net/mail"
	"os"
	"sort"
	"strings"
)

// defaultRegisterEmailDomains 是注册时接受的邮箱后缀（2026-10-18 用户裁定：只收主流邮箱）。
//
// 背景：10-14/15 那轮脚本探测用的全是能随手批量造的地址（proton、随机 gmail、自家
// 域名 admin@…）。白名单本身挡不住「真去开一堆 gmail」的人——那靠邮箱验证码；
// 它挡的是自建域名 / 一次性邮箱 / 隐私转发邮箱这些零成本来源。proton 刻意不在内：
// 探测号用的正是它。
//
// 部署可用 HUB_REGISTER_EMAIL_DOMAINS 整份覆盖（逗号分隔；"*" = 不限后缀，给自建 Hub）。
var defaultRegisterEmailDomains = []string{
	// 腾讯
	"qq.com", "vip.qq.com", "foxmail.com",
	// 网易
	"163.com", "126.com", "yeah.net", "vip.163.com", "vip.126.com", "188.com",
	// 其他国内常用
	"sina.com", "sina.cn", "vip.sina.com", "sohu.com", "aliyun.com", "139.com", "189.cn", "wo.cn",
	// Google
	"gmail.com", "googlemail.com",
	// Microsoft
	"outlook.com", "hotmail.com", "live.com", "msn.com", "live.cn",
	// Apple
	"icloud.com", "me.com", "mac.com",
	// Yahoo
	"yahoo.com",
}

// emailPolicy 决定一个邮箱能不能用来注册。nil 的 domains 表示不限后缀。
type emailPolicy struct {
	domains map[string]bool
}

func newEmailPolicy(domains []string) *emailPolicy {
	p := &emailPolicy{}
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "*" {
			return &emailPolicy{} // 不限
		}
		if d == "" {
			continue
		}
		if p.domains == nil {
			p.domains = make(map[string]bool)
		}
		p.domains[d] = true
	}
	return p
}

// emailPolicyFromEnv 读 HUB_REGISTER_EMAIL_DOMAINS；未设置时用缺省白名单。
func emailPolicyFromEnv() *emailPolicy {
	if v, ok := os.LookupEnv("HUB_REGISTER_EMAIL_DOMAINS"); ok && strings.TrimSpace(v) != "" {
		return newEmailPolicy(strings.Split(v, ","))
	}
	return newEmailPolicy(defaultRegisterEmailDomains)
}

// describe 给启动日志用。
func (p *emailPolicy) describe() string {
	if p.domains == nil {
		return "any domain"
	}
	ds := make([]string, 0, len(p.domains))
	for d := range p.domains {
		ds = append(ds, d)
	}
	sort.Strings(ds)
	return strings.Join(ds, ",")
}

// emailPolicyError 带一个机器可读的 code，前端据此给出提示。
type emailPolicyError struct {
	code    string
	message string
}

func (e *emailPolicyError) Error() string { return e.message }

var (
	errEmailInvalid = &emailPolicyError{"email_invalid", "邮箱格式不正确"}
	errEmailAlias   = &emailPolicyError{"email_alias_not_allowed", "邮箱地址里不能带「+」别名，请使用邮箱的原始地址"}
	errEmailDomain  = &emailPolicyError{"email_domain_not_allowed", "暂只支持 QQ、163、126、Gmail、Outlook、Hotmail、iCloud 等常用邮箱注册"}
)

// normalizeEmail 去空白、转小写，并要求它是一个不带显示名的裸地址。
// 返回的错误恒为 *emailPolicyError。
func normalizeEmail(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || len(s) > 254 || strings.ContainsAny(s, " \t\r\n") {
		return "", errEmailInvalid
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return "", errEmailInvalid
	}
	at := strings.LastIndex(s, "@")
	if at <= 0 || at > 64 || at == len(s)-1 || strings.Count(s, "@") != 1 {
		return "", errEmailInvalid
	}
	if !strings.Contains(s[at+1:], ".") {
		return "", errEmailInvalid
	}
	return s, nil
}

// checkRegisterEmail 规范化并按策略检查一个注册邮箱，返回规范化后的地址。
func (p *emailPolicy) checkRegisterEmail(raw string) (string, error) {
	email, err := normalizeEmail(raw)
	if err != nil {
		return "", err
	}
	at := strings.LastIndex(email, "@")
	local, domain := email[:at], email[at+1:]
	// 「+」别名让一个收件箱无限注册账号——验证码对它毫无约束力。
	if strings.Contains(local, "+") {
		return "", errEmailAlias
	}
	if p.domains != nil && !p.domains[domain] {
		return "", errEmailDomain
	}
	return email, nil
}

// asPolicyError 把错误拆成 (code, message)；不是策略错误时 ok=false。
func asPolicyError(err error) (code, message string, ok bool) {
	var pe *emailPolicyError
	if errors.As(err, &pe) {
		return pe.code, pe.message, true
	}
	return "", "", false
}
