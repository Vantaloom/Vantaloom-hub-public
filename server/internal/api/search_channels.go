package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/searchchan"
	"github.com/vantaloom/hub/internal/store"
)

// 官方搜索的检索渠道管理（「搜索计费」页）。渠道的请求格式与归一化在 internal/searchchan，
// 存储在 store/search_channels.go。内置渠道 = 启动参数里的 VANTALOOM_HUB_SEARCH_URL / _KEY
// （Grok 搜索，Tavily 格式），id 固定是 "builtin"，不能改、不能删；没有选用别的渠道时用它。
//
//	GET    /api/admin/search-channels               列表 + 正在用哪个 + 可选的检索服务
//	POST   /api/admin/search-channels               新建 {name, provider, endpoint, apiKey}
//	PUT    /api/admin/search-channels/{id}          修改（apiKey 留空 = 不变）
//	DELETE /api/admin/search-channels/{id}          删除（删的是正在用的 ⇒ 退回内置）
//	POST   /api/admin/search-channels/{id}/activate 选用（先真搜一次，搜不通不切）
//	POST   /api/admin/search-channels/test          测试 {id?, provider?, endpoint?, apiKey?, query?}

const (
	builtinSearchChannelID = "builtin"
	searchTestTimeout      = 30 * time.Second
	searchTestQuery        = "最新科技新闻"
)

// builtinSearchChannel 是启动参数或内网运维台热配置的内置渠道（Tavily 格式）。
func (s *Server) builtinSearchChannel() searchchan.Channel {
	s.policyMu.RLock()
	ep := s.searchURL
	key := s.searchKey
	s.policyMu.RUnlock()
	return searchchan.Channel{Provider: "tavily", Endpoint: ep, APIKey: key}
}

// ProbeBuiltinSearch 供内网运维台执行一键内置搜索连通性实测。
func (s *Server) ProbeBuiltinSearch(ctx context.Context, endpoint, apiKey string) (int, int64, error) {
	ch := searchchan.Channel{
		Provider: "tavily",
		Endpoint: strings.TrimSpace(endpoint),
		APIKey:   strings.TrimSpace(apiKey),
	}
	tctx, cancel := context.WithTimeout(ctx, searchTestTimeout)
	defer cancel()
	start := time.Now()
	results, err := searchchan.Search(tctx, searchHTTP(), ch, searchTestQuery, 3)
	latMs := time.Since(start).Milliseconds()
	if err != nil {
		return 0, latMs, err
	}
	return len(results), latMs, nil
}

// currentSearchChannel 返回 /api/search 现在用的渠道与它的名字（日志用）。
// 内置渠道没配地址时 ok=false（= 搜索没配置）。
func (s *Server) currentSearchChannel() (ch searchchan.Channel, name string, ok bool, err error) {
	active, found, err := s.store.ActiveSearchChannel()
	if err != nil {
		return ch, "", false, err
	}
	if found {
		return searchchan.Channel{Provider: active.Provider, Endpoint: active.Endpoint, APIKey: active.APIKey}, active.Name, true, nil
	}
	builtin := s.builtinSearchChannel()
	return builtin, builtinSearchChannelID, strings.TrimSpace(builtin.Endpoint) != "", nil
}

type searchChannelView struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Provider      string    `json:"provider"`
	ProviderLabel string    `json:"providerLabel"`
	Endpoint      string    `json:"endpoint"`
	KeyHint       string    `json:"keyHint"`
	Active        bool      `json:"active"`
	Builtin       bool      `json:"builtin"`
	UpdatedAt     time.Time `json:"updatedAt,omitzero"`
}

func providerLabel(id string) string {
	if p, ok := searchchan.LookupProvider(id); ok {
		return p.Label
	}
	return id
}

func (s *Server) searchChannelsPayload() (map[string]any, error) {
	channels, err := s.store.ListSearchChannels()
	if err != nil {
		return nil, err
	}
	activeID := builtinSearchChannelID
	views := make([]searchChannelView, 0, len(channels)+1)
	builtin := s.builtinSearchChannel()
	views = append(views, searchChannelView{
		ID:            builtinSearchChannelID,
		Name:          "内置 Grok 搜索",
		Provider:      builtin.Provider,
		ProviderLabel: "Tavily 格式",
		Endpoint:      builtin.Endpoint,
		KeyHint:       searchchan.KeyHint(builtin.APIKey),
		Builtin:       true,
	})
	for _, ch := range channels {
		if ch.Active {
			activeID = ch.ID
		}
		views = append(views, searchChannelView{
			ID:            ch.ID,
			Name:          ch.Name,
			Provider:      ch.Provider,
			ProviderLabel: providerLabel(ch.Provider),
			Endpoint:      ch.Endpoint,
			KeyHint:       searchchan.KeyHint(ch.APIKey),
			Active:        ch.Active,
			UpdatedAt:     ch.UpdatedAt,
		})
	}
	if activeID == builtinSearchChannelID {
		views[0].Active = true
	}
	return map[string]any{"activeId": activeID, "channels": views, "providers": searchchan.Providers}, nil
}

func (s *Server) writeSearchChannels(w http.ResponseWriter, status int, extra map[string]any) {
	payload, err := s.searchChannelsPayload()
	if err != nil {
		log.Printf("[search] list channels error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	for k, v := range extra {
		payload[k] = v
	}
	writeJSON(w, status, payload)
}

// GET /api/admin/search-channels
func (s *Server) handleAdminListSearchChannels(w http.ResponseWriter, r *http.Request) {
	s.writeSearchChannels(w, http.StatusOK, nil)
}

type searchChannelInput struct {
	Name     string  `json:"name"`
	Provider string  `json:"provider"`
	Endpoint string  `json:"endpoint"`
	APIKey   *string `json:"apiKey"`
}

// normalize 校验并收拾输入：检索服务必须认得；地址留空 = 用默认地址，填了必须是 http(s) 网址。
func (in *searchChannelInput) normalize() error {
	in.Provider = strings.TrimSpace(in.Provider)
	p, ok := searchchan.LookupProvider(in.Provider)
	if !ok {
		return fmt.Errorf("不认识的检索服务 %q", in.Provider)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = p.Label
	}
	if len([]rune(in.Name)) > 40 {
		return errors.New("名字太长（最多 40 个字）")
	}
	in.Endpoint = strings.TrimSpace(in.Endpoint)
	if in.Endpoint != "" {
		u, err := url.Parse(in.Endpoint)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("接口地址要是完整的 http(s) 网址，或者留空用默认地址")
		}
	}
	if in.APIKey != nil {
		key := strings.TrimSpace(*in.APIKey)
		in.APIKey = &key
	}
	return nil
}

// POST /api/admin/search-channels
func (s *Server) handleAdminCreateSearchChannel(w http.ResponseWriter, r *http.Request) {
	var in searchChannelInput
	if err := decodeJSON(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := in.normalize(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	key := ""
	if in.APIKey != nil {
		key = *in.APIKey
	}
	ch, err := s.store.CreateSearchChannel(in.Name, in.Provider, in.Endpoint, key)
	if err != nil {
		log.Printf("[search] create channel error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	log.Printf("[search] admin %s 新建检索渠道 %s（%s）", auth.UserIDFromContext(r.Context()), ch.Name, ch.Provider)
	s.writeSearchChannels(w, http.StatusCreated, map[string]any{"createdId": ch.ID})
}

// PUT /api/admin/search-channels/{id}
func (s *Server) handleAdminUpdateSearchChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == builtinSearchChannelID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "内置渠道由启动参数配置，在这里改不了"})
		return
	}
	var in searchChannelInput
	if err := decodeJSON(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := in.normalize(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	key := in.APIKey
	if key != nil && *key == "" {
		key = nil // 留空 = 不改
	}
	ch, err := s.store.UpdateSearchChannel(id, in.Name, in.Provider, in.Endpoint, key)
	if errors.Is(err, store.ErrSearchChannelNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个渠道"})
		return
	}
	if err != nil {
		log.Printf("[search] update channel error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	log.Printf("[search] admin %s 修改检索渠道 %s（%s，Key %s）", auth.UserIDFromContext(r.Context()), ch.Name, ch.Provider, map[bool]string{true: "已换", false: "未变"}[key != nil])
	s.writeSearchChannels(w, http.StatusOK, nil)
}

// DELETE /api/admin/search-channels/{id}
func (s *Server) handleAdminDeleteSearchChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == builtinSearchChannelID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "内置渠道不能删除"})
		return
	}
	err := s.store.DeleteSearchChannel(id)
	if errors.Is(err, store.ErrSearchChannelNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个渠道"})
		return
	}
	if err != nil {
		log.Printf("[search] delete channel error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	log.Printf("[search] admin %s 删除检索渠道 %s", auth.UserIDFromContext(r.Context()), id)
	s.writeSearchChannels(w, http.StatusOK, nil)
}

type searchTestResult struct {
	OK        bool                `json:"ok"`
	LatencyMs int64               `json:"latencyMs"`
	Count     int                 `json:"count"`
	Query     string              `json:"query"`
	Sample    []searchchan.Result `json:"sample,omitempty"`
	Error     string              `json:"error,omitempty"`
}

// runSearchTest 用 ch 真搜一次。搜到 0 条也算不通：拿一个普通的词去搜，一条都没有，多半是
// 地址指到了别的接口（回了个能解析的空 JSON）。
func runSearchTest(ctx context.Context, ch searchchan.Channel, query string) searchTestResult {
	if strings.TrimSpace(query) == "" {
		query = searchTestQuery
	}
	ctx, cancel := context.WithTimeout(ctx, searchTestTimeout)
	defer cancel()
	start := time.Now()
	results, err := searchchan.Search(ctx, searchHTTP(), ch, query, 5)
	res := searchTestResult{LatencyMs: time.Since(start).Milliseconds(), Count: len(results), Query: query}
	switch {
	case err != nil:
		res.Error = err.Error()
	case len(results) == 0:
		res.Error = "请求成功了，但一条结果都没有——检查接口地址是不是指到了这种服务的搜索接口"
	default:
		res.OK = true
		for i, r := range results {
			if i == 3 {
				break
			}
			content := []rune(r.Content)
			if len(content) > 120 {
				content = append(content[:120], '…')
			}
			res.Sample = append(res.Sample, searchchan.Result{Title: r.Title, URL: r.URL, Content: string(content)})
		}
	}
	return res
}

// resolveTestChannel 把测试请求换成要测的渠道：带 id 就以存着的为底（内置的就是启动参数），
// 请求里填了的字段覆盖它（编辑时还没保存也能测；Key 留空 = 用存着的）。
type searchTestRequest struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"apiKey"`
	Query    string `json:"query"`
}

func (s *Server) resolveTestChannel(in searchTestRequest) (searchchan.Channel, error) {
	var ch searchchan.Channel
	switch strings.TrimSpace(in.ID) {
	case "":
	case builtinSearchChannelID:
		return s.builtinSearchChannel(), nil
	default:
		stored, err := s.store.GetSearchChannel(in.ID)
		if err != nil {
			return ch, err
		}
		ch = searchchan.Channel{Provider: stored.Provider, Endpoint: stored.Endpoint, APIKey: stored.APIKey}
	}
	if p := strings.TrimSpace(in.Provider); p != "" {
		ch.Provider = p
		ch.Endpoint = strings.TrimSpace(in.Endpoint)
	}
	if k := strings.TrimSpace(in.APIKey); k != "" {
		ch.APIKey = k
	}
	if _, ok := searchchan.LookupProvider(ch.Provider); !ok {
		return ch, fmt.Errorf("不认识的检索服务 %q", ch.Provider)
	}
	return ch, nil
}

// POST /api/admin/search-channels/test
func (s *Server) handleAdminTestSearchChannel(w http.ResponseWriter, r *http.Request) {
	var in searchTestRequest
	if err := decodeJSON(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	ch, err := s.resolveTestChannel(in)
	if errors.Is(err, store.ErrSearchChannelNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个渠道"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(ch.Endpoint) == "" && in.ID == builtinSearchChannelID {
		writeJSON(w, http.StatusOK, searchTestResult{Error: "内置渠道没有配置地址（VANTALOOM_HUB_SEARCH_URL）"})
		return
	}
	writeJSON(w, http.StatusOK, runSearchTest(r.Context(), ch, in.Query))
}

// POST /api/admin/search-channels/{id}/activate
func (s *Server) handleAdminActivateSearchChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	admin := auth.UserIDFromContext(r.Context())
	if id == builtinSearchChannelID {
		if err := s.store.SetActiveSearchChannel(""); err != nil {
			log.Printf("[search] activate builtin error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
		log.Printf("[search] admin %s 选用内置检索渠道", admin)
		s.writeSearchChannels(w, http.StatusOK, nil)
		return
	}
	stored, err := s.store.GetSearchChannel(id)
	if errors.Is(err, store.ErrSearchChannelNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个渠道"})
		return
	}
	if err != nil {
		log.Printf("[search] activate lookup error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	// 先真搜一次：搜不通的渠道切过去，所有人的官方搜索都会失败（虽然会退款）。
	test := runSearchTest(r.Context(), searchchan.Channel{Provider: stored.Provider, Endpoint: stored.Endpoint, APIKey: stored.APIKey}, "")
	if !test.OK {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "测试没通过，没有切换：" + test.Error, "test": test})
		return
	}
	if err := s.store.SetActiveSearchChannel(id); err != nil {
		log.Printf("[search] activate error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	log.Printf("[search] admin %s 选用检索渠道 %s（%s）", admin, stored.Name, stored.Provider)
	s.writeSearchChannels(w, http.StatusOK, map[string]any{"test": test})
}
