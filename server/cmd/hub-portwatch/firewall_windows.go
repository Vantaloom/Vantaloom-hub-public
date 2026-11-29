//go:build windows

package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// 端口开关 = Windows 防火墙的入站拦截规则。
//
// 机器上防火墙原来整个是关的。「启用端口开关」先把三个配置文件的默认动作都设成「放行」，再打开防火墙
// ——所以打开那一刻什么都不会被挡（没有命中任何规则的流量照常放行）；之后关一个端口 = 加一条只拦这个端口的
// 入站规则，开 = 删掉它。规则都在「Vantaloom PortWatch」组里，名字 VantaloomPortWatch-TCP-443 这样。
//
// ⚠️ 防火墙打开、默认入站动作却是「拦截」（NotConfigured 的实际效果也是拦截）时，这套开关不成立：
// 那是别人的配置，工具只报告、不去改。
//
// 拦截规则只管新进来的连接；本机自己连自己（回环）不受影响。云服务商的安全组在机器外面，这里管不到。

const ruleGroup = "Vantaloom PortWatch"

func ruleName(proto string, port uint16) string {
	return fmt.Sprintf("VantaloomPortWatch-%s-%d", strings.ToUpper(proto), port)
}

// ProfileState 是一个防火墙配置文件（域 / 专用 / 公用）。
type ProfileState struct {
	Name     string `json:"name"`
	Enabled  string `json:"enabled"`
	Inbound  string `json:"inbound"`
	Outbound string `json:"outbound"`
}

// FirewallState 是界面上「端口开关」那一块。
type FirewallState struct {
	Profiles []ProfileState `json:"profiles"`
	// Ready：三个配置文件都开着、默认入站都是放行——开关能用。
	Ready bool `json:"ready"`
	// Off：三个都关着（机器原来的样子）——开关还没启用。
	Off bool `json:"off"`
	// Foreign：防火墙开着但默认拦截入站——不是这个工具管的模式，只报告。
	Foreign bool `json:"foreign"`
	// OtherBlockRules：别处来的、启用着的入站拦截规则条数（启用开关前要看一眼）。
	OtherBlockRules int       `json:"otherBlockRules"`
	Blocked         []string  `json:"blocked"` // 我们的规则：tcp/443 这样
	CheckedAt       time.Time `json:"checkedAt"`
	Error           string    `json:"error,omitempty"`
}

type firewall struct {
	mu    sync.Mutex
	state FirewallState
}

func (f *firewall) snapshot() FirewallState {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.state
	st.Profiles = append([]ProfileState(nil), st.Profiles...)
	st.Blocked = append([]string(nil), st.Blocked...)
	return st
}

func (f *firewall) isBlocked(proto string, port uint16) bool {
	key := fmt.Sprintf("%s/%d", proto, port)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.state.Blocked {
		if b == key {
			return true
		}
	}
	return false
}

// refresh 重读防火墙状态（PowerShell，一两秒）。
func (f *firewall) refresh() {
	script := `[Console]::OutputEncoding=[Text.Encoding]::UTF8;` +
		`$p=@(Get-NetFirewallProfile|ForEach-Object{[pscustomobject]@{name=[string]$_.Name;enabled=[string]$_.Enabled;inbound=[string]$_.DefaultInboundAction;outbound=[string]$_.DefaultOutboundAction}});` +
		`$ours=@(Get-NetFirewallRule -Group '` + ruleGroup + `' -ErrorAction SilentlyContinue|ForEach-Object{[string]$_.Name});` +
		`$other=@(Get-NetFirewallRule -Direction Inbound -Action Block -Enabled True -ErrorAction SilentlyContinue|Where-Object{$_.Group -ne '` + ruleGroup + `'}).Count;` +
		`ConvertTo-Json -Compress -Depth 4 -InputObject ([pscustomobject]@{profiles=$p;ours=$ours;other=$other})`
	var raw struct {
		Profiles []ProfileState `json:"profiles"`
		Ours     []string       `json:"ours"`
		Other    int            `json:"other"`
	}
	err := powershellJSON(script, 30*time.Second, &raw)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state.CheckedAt = time.Now()
	if err != nil {
		f.state.Error = err.Error()
		return
	}
	st := FirewallState{Profiles: raw.Profiles, OtherBlockRules: raw.Other, CheckedAt: f.state.CheckedAt, Blocked: []string{}}
	ready, off, foreign := len(raw.Profiles) > 0, len(raw.Profiles) > 0, false
	for _, p := range raw.Profiles {
		enabled := strings.EqualFold(p.Enabled, "True")
		if !enabled || !strings.EqualFold(p.Inbound, "Allow") {
			ready = false
		}
		if enabled {
			off = false
			if !strings.EqualFold(p.Inbound, "Allow") {
				foreign = true
			}
		}
	}
	st.Ready, st.Off, st.Foreign = ready, off, foreign
	for _, name := range raw.Ours {
		var proto string
		var port uint16
		if _, err := fmt.Sscanf(strings.ToLower(strings.TrimPrefix(name, "VantaloomPortWatch-")), "%3s-%d", &proto, &port); err == nil {
			st.Blocked = append(st.Blocked, fmt.Sprintf("%s/%d", proto, port))
		}
	}
	f.state = st
}

// enable 启用端口开关：先默认放行，再打开防火墙。顺序不能反——反过来那一瞬间默认动作是拦截。
func (f *firewall) enable() error {
	st := f.snapshot()
	if st.Foreign {
		return errors.New("防火墙已经开着、默认拦截入站：那是别处的配置，这里不改")
	}
	_, err := powershell(`Set-NetFirewallProfile -All -DefaultInboundAction Allow -DefaultOutboundAction Allow -ErrorAction Stop;`+
		`Set-NetFirewallProfile -All -Enabled True -ErrorAction Stop`, 60*time.Second)
	f.refresh()
	return err
}

// restore 恢复原状：删掉我们的全部规则，关掉防火墙。
func (f *firewall) restore() error {
	_, err := powershell(`Remove-NetFirewallRule -Group '`+ruleGroup+`' -ErrorAction SilentlyContinue;`+
		`Set-NetFirewallProfile -All -Enabled False -ErrorAction Stop`, 60*time.Second)
	f.refresh()
	return err
}

// setBlocked 关 / 开一个端口。
func (f *firewall) setBlocked(proto string, port uint16, block bool) error {
	if proto != "tcp" && proto != "udp" || port == 0 {
		return errors.New("端口不对")
	}
	name := ruleName(proto, port)
	var script string
	if block {
		if !f.snapshot().Ready {
			return errors.New("端口开关还没启用（防火墙关着，规则不起作用）")
		}
		script = fmt.Sprintf(`Remove-NetFirewallRule -Name '%s' -ErrorAction SilentlyContinue;`+
			`New-NetFirewallRule -Name '%s' -DisplayName 'PortWatch block %s %d' -Group '%s' -Direction Inbound -Action Block -Protocol %s -LocalPort %d -Profile Any -ErrorAction Stop | Out-Null`,
			name, name, strings.ToUpper(proto), port, ruleGroup, strings.ToUpper(proto), port)
	} else {
		script = fmt.Sprintf(`Remove-NetFirewallRule -Name '%s' -ErrorAction SilentlyContinue`, name)
	}
	_, err := powershell(script, 60*time.Second)
	f.refresh()
	return err
}
