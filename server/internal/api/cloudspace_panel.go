package api

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// 云空间里的插件工程面板（Vantaloom 0.23.10）。
//
// 面板是 Vantaloom 页面里一个**无同源沙箱**的 iframe（opaque origin），里面的页面由插件
// 提供。它发出的每个请求——脚本、样式、fetch、SSE、面板内跳转——在浏览器眼里都是
// 「跨站、Origin: null」，而且带不上 SameSite=Strict 的云空间 cookie。于是独立源上的
// 来源闸门（spaceRequestAllowed）与 cookie 鉴权会把它们全部拦掉：HTML 能载入（那是父页面
// 发起的同源 iframe 导航），之后一个资源都拿不到。
//
// 这里给它一条专用通道：
//
//   - 父页面（同源、带 cookie）GET /__space/panel-base 换一把**钥匙**，回 "/__panel/<钥匙>/"；
//   - 面板 iframe 的地址 = 这个前缀 + 机器上的面板路径（/api/local/plugin-panels/t/<令牌>/…，
//     或经机器跨机代理的 /v1/remote/<机器>/plugin-panels/t/<令牌>/…）；
//   - Hub 认钥匙 → 找到会话（每次现查有效性）→ **只转发面板令牌形状的路径**到会话对应的机器。
//
// 钥匙不是会话凭据：它只开得了面板令牌路径，而那些路径还要机器自己验 128 位的面板令牌——
// 插件页面能从自己的地址里读到钥匙，但拿它够不着机器上的任何别的东西。钥匙只在内存里
// （Hub 重启后父页面重新换一把即可），跟着会话过期。

const (
	spacePanelPrefix   = "/__panel/"
	spacePanelBasePath = "/__space/panel-base"
	spacePanelKeysMax  = 4096
)

// spacePanelPathPattern 是能经面板通道转发的机器路径（与主仓 isPluginPanelTokenPath 对齐）。
var spacePanelPathPattern = regexp.MustCompile(`^/(?:api/local|v1|v1/remote/[A-Za-z0-9._-]+)/plugin-panels/t/[0-9a-f]{32}/`)

type spacePanelKey struct {
	sessionID string
	expires   time.Time
}

// spacePanelKeys 是钥匙 → 会话。零值可用。
type spacePanelKeys struct {
	mu   sync.Mutex
	keys map[string]spacePanelKey
	// bySession 让同一个会话反复换钥匙时拿到同一把（父页面每次开面板都会问一次）。
	bySession map[string]string
}

func (k *spacePanelKeys) issue(sess *models.CloudSpaceSession) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.keys == nil {
		k.keys = map[string]spacePanelKey{}
		k.bySession = map[string]string{}
	}
	now := time.Now()
	if key, ok := k.bySession[sess.ID]; ok {
		if entry, ok := k.keys[key]; ok && now.Before(entry.expires) {
			return key, nil
		}
	}
	if len(k.keys) >= spacePanelKeysMax {
		for key, entry := range k.keys {
			if now.After(entry.expires) {
				delete(k.keys, key)
				delete(k.bySession, entry.sessionID)
			}
		}
		if len(k.keys) >= spacePanelKeysMax {
			for key, entry := range k.keys { // 仍然满：丢最早过期的一批里的任意一把
				delete(k.keys, key)
				delete(k.bySession, entry.sessionID)
				break
			}
		}
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	key := hex.EncodeToString(raw[:])
	k.keys[key] = spacePanelKey{sessionID: sess.ID, expires: sess.ExpiresAt}
	k.bySession[sess.ID] = key
	return key, nil
}

func (k *spacePanelKeys) lookup(key string) (string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	entry, ok := k.keys[key]
	if !ok {
		return "", false
	}
	if time.Now().After(entry.expires) {
		delete(k.keys, key)
		delete(k.bySession, entry.sessionID)
		return "", false
	}
	return entry.sessionID, true
}

// handleSpacePanelBase 给父页面发钥匙（已过来源闸门与 cookie）。
func (s *Server) handleSpacePanelBase(w http.ResponseWriter, r *http.Request, sess *models.CloudSpaceSession) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	key, err := s.spacePanels.issue(sess)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"base": spacePanelPrefix + key})
}

// serveSpacePanel 是面板通道：认钥匙 → 现查会话 → 只转发面板令牌路径。
func (s *Server) serveSpacePanel(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, spacePanelPrefix)
	key, machinePath, found := strings.Cut(rest, "/")
	if !found || len(key) != 32 {
		http.NotFound(w, r)
		return
	}
	machinePath = "/" + machinePath
	if !spacePanelPathPattern.MatchString(machinePath) || strings.Contains(machinePath, "..") {
		http.NotFound(w, r)
		return
	}
	// 面板 iframe 的预检（OPTIONS）也走这里：照常转给机器，机器回 CORS *。
	sessionID, ok := s.spacePanels.lookup(key)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "面板通道已失效，请重新打开面板"})
		return
	}
	sess, err := s.store.GetValidCloudSpaceSessionByID(sessionID)
	if err != nil {
		log.Printf("space panel session lookup error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "云空间会话已过期或被撤销"})
		return
	}
	s.proxyToMachine(w, r, sess, machinePath)
}
