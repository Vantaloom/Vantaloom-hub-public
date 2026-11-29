package official

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 计费不能重复：三种协议的同一次「10 万输入（其中 8 万缓存命中、5 千缓存写入）+ 2 千输出」
// 必须落成完全相同的四个桶。OpenAI 与 Responses 的输入含缓存要扣，Anthropic 不扣。
func TestBillableNeverDoubleCountsCache(t *testing.T) {
	want := Billable{Uncached: 20_000, CacheRead: 80_000, CacheWrite: 0, Output: 2_000}

	openai := parseOpenAIUsage(map[string]any{
		"prompt_tokens": float64(100_000), "completion_tokens": float64(2_000),
		"prompt_tokens_details": map[string]any{"cached_tokens": float64(80_000)},
	})
	if got := openai.Billable(); got != want {
		t.Fatalf("openai chat: %+v, want %+v", got, want)
	}

	responses := parseResponsesUsage(map[string]any{
		"input_tokens": float64(100_000), "output_tokens": float64(2_000),
		"input_tokens_details":  map[string]any{"cached_tokens": float64(80_000)},
		"output_tokens_details": map[string]any{"reasoning_tokens": float64(1_500)},
	})
	if got := responses.Billable(); got != want {
		t.Fatalf("responses: %+v, want %+v（推理 token 已含在输出里，不能另算）", got, want)
	}

	// Anthropic：input_tokens 不含缓存；这里 15000 非缓存 + 80000 读 + 5000 写 = 10 万完整输入。
	anthropic := parseAnthropicUsage(map[string]any{
		"input_tokens": float64(15_000), "output_tokens": float64(2_000),
		"cache_read_input_tokens": float64(80_000), "cache_creation_input_tokens": float64(5_000),
	})
	wantA := Billable{Uncached: 15_000, CacheRead: 80_000, CacheWrite: 5_000, Output: 2_000}
	if got := anthropic.Billable(); got != wantA {
		t.Fatalf("anthropic: %+v, want %+v", got, wantA)
	}
	if anthropic.PromptTokens != 100_000 {
		t.Fatalf("anthropic 完整输入应为 10 万，得到 %d", anthropic.PromptTokens)
	}
	// 四个桶加起来必须正好等于完整输入 + 输出：一个 token 只落一个桶。
	for name, u := range map[string]*Usage{"openai": openai, "responses": responses, "anthropic": anthropic} {
		b := u.Billable()
		if b.Uncached+b.CacheRead+b.CacheWrite != u.PromptTokens {
			t.Fatalf("%s: 输入三桶之和 %d ≠ 完整输入 %d", name, b.Uncached+b.CacheRead+b.CacheWrite, u.PromptTokens)
		}
	}
}

// DeepSeek 一类只报 hit / miss 的 OpenAI 兼容响应。
func TestBillableDeepSeekHitMiss(t *testing.T) {
	u := parseOpenAIUsage(map[string]any{
		"prompt_tokens": float64(1000), "completion_tokens": float64(10),
		"prompt_cache_hit_tokens": float64(700), "prompt_cache_miss_tokens": float64(300),
	})
	if got := u.Billable(); got != (Billable{Uncached: 300, CacheRead: 700, Output: 10}) {
		t.Fatalf("got %+v", got)
	}
}

// 有的中转报的 prompt_tokens 不含缓存命中（主仓 #273）：新读那部分必须照样计费，
// 不能被「prompt − cached」夹成 0；标准口径（含缓存）一个字都不能动。
func TestBillablePromptExcludingCache(t *testing.T) {
	u := parseOpenAIUsage(map[string]any{
		"prompt_tokens": float64(2_200), "completion_tokens": float64(600), "total_tokens": float64(2_800),
		"prompt_tokens_details": map[string]any{"cached_tokens": float64(360_000)},
	})
	if got := u.Billable(); got != (Billable{Uncached: 2_200, CacheRead: 360_000, Output: 600}) {
		t.Fatalf("cached > prompt: %+v", got)
	}
	if u.PromptTokens != 362_200 {
		t.Fatalf("完整输入应为 362200，得到 %d", u.PromptTokens)
	}

	u = parseOpenAIUsage(map[string]any{
		"prompt_tokens": float64(8_000), "completion_tokens": float64(500), "total_tokens": float64(13_500),
		"prompt_tokens_details": map[string]any{"cached_tokens": float64(5_000)},
	})
	if got := u.Billable(); got != (Billable{Uncached: 8_000, CacheRead: 5_000, Output: 500}) {
		t.Fatalf("total 另算缓存: %+v", got)
	}

	u = parseOpenAIUsage(map[string]any{
		"prompt_tokens": float64(10_000), "completion_tokens": float64(800),
		"prompt_tokens_details": map[string]any{"cached_tokens": float64(10_000)},
	})
	if got := u.Billable(); got != (Billable{Uncached: 0, CacheRead: 10_000, Output: 800}) {
		t.Fatalf("标准口径被误改: %+v", got)
	}
}

func TestCostRounding(t *testing.T) {
	// $3 / M 输入、$15 / M 输出、$0.3 / M 缓存读、$3.75 / M 缓存写。
	p := Prices{Input: 3_000_000, Output: 15_000_000, CacheRead: 300_000, CacheWrite: 3_750_000}
	b := Billable{Uncached: 15_000, CacheRead: 80_000, CacheWrite: 5_000, Output: 2_000}
	// 0.045 + 0.024 + 0.01875 + 0.03 = 0.11775 USD = 117750 micro
	if got := Cost(b, p); got != 117_750 {
		t.Fatalf("cost = %d, want 117750", got)
	}
	if Cost(Billable{}, p) != 0 {
		t.Fatal("零用量零费用")
	}
}

func tapAll(protocol string, chunks ...string) (Usage, bool) {
	tap := NewUsageTap(protocol)
	for _, c := range chunks {
		tap.Write([]byte(c))
	}
	return tap.Finish()
}

func TestUsageTapStreams(t *testing.T) {
	// OpenAI Chat：usage 在最后一个 chunk；分块边界故意切在行中间。
	u, ok := tapAll("openai-v1",
		"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\nda",
		"ta: {\"choices\":[],\"usage\":{\"prompt_tokens\":50,\"completion_tokens\":5,\"prompt_tokens_details\":{\"cached_tokens\":20}}}\n\n",
		"data: [DONE]\n\n")
	if !ok || u.Billable() != (Billable{Uncached: 30, CacheRead: 20, Output: 5}) {
		t.Fatalf("openai stream: ok=%v %+v", ok, u.Billable())
	}

	// Responses：usage 在 response.completed 的 response 里。
	u, ok = tapAll("openai-responses",
		"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"x\"}\n\n",
		"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":40,\"output_tokens\":7,\"input_tokens_details\":{\"cached_tokens\":10}}}}\n\n")
	if !ok || u.Billable() != (Billable{Uncached: 30, CacheRead: 10, Output: 7}) {
		t.Fatalf("responses stream: ok=%v %+v", ok, u.Billable())
	}

	// Anthropic：message_start 给输入，message_delta 给累计输出，合起来。
	u, ok = tapAll("anthropic",
		"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":12,\"cache_read_input_tokens\":100,\"cache_creation_input_tokens\":8,\"output_tokens\":1}}}\n\n",
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"text\":\"usage is a word\"}}\n\n",
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":42}}\n\n")
	if !ok || u.Billable() != (Billable{Uncached: 12, CacheRead: 100, CacheWrite: 8, Output: 42}) {
		t.Fatalf("anthropic stream: ok=%v %+v", ok, u.Billable())
	}
}

func TestUsageTapNonStreaming(t *testing.T) {
	u, ok := tapAll("anthropic", `{"type":"message","content":[],"usage":{"input_tokens":3,"output_tokens":4}}`)
	if !ok || u.Billable() != (Billable{Uncached: 3, Output: 4}) {
		t.Fatalf("non-stream anthropic: ok=%v %+v", ok, u.Billable())
	}
	if _, ok := tapAll("openai-v1", "data: {\"choices\":[]}\n\n"); ok {
		t.Fatal("没有 usage 的流不该报找到")
	}
}

func decodeBody(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return m
}

func TestPrepareUpstreamBodyInjectsPreamble(t *testing.T) {
	const pre = "VANTALOOM PREAMBLE"

	// OpenAI：并进第一条 system，模型名换成上游的，流式补 include_usage。
	out, stream, err := PrepareUpstreamBody("openai-v1",
		[]byte(`{"model":"vm-1","stream":true,"messages":[{"role":"system","content":"sys"},{"role":"user","content":"hi"}]}`),
		"up-1", pre)
	if err != nil || !stream {
		t.Fatalf("openai: err=%v stream=%v", err, stream)
	}
	m := decodeBody(t, out)
	msgs := m["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["content"] != pre+"\n\nsys" || m["model"] != "up-1" {
		t.Fatalf("openai body: %s", out)
	}
	if so := m["stream_options"].(map[string]any); so["include_usage"] != true {
		t.Fatalf("流式要补 include_usage: %s", out)
	}

	// OpenAI 没有 system：插一条。
	out, _, _ = PrepareUpstreamBody("openai-v1", []byte(`{"model":"vm-1","messages":[{"role":"user","content":"hi"}]}`), "up-1", pre)
	msgs = decodeBody(t, out)["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["role"] != "system" {
		t.Fatalf("openai 无 system: %s", out)
	}

	// Responses：instructions。
	out, _, _ = PrepareUpstreamBody("openai-responses", []byte(`{"model":"vm","instructions":"ins","input":[]}`), "up", pre)
	if decodeBody(t, out)["instructions"] != pre+"\n\nins" {
		t.Fatalf("responses: %s", out)
	}

	// Anthropic：system 数组最前插一个 text 块，原来的块（含 cache_control）原样保留。
	out, _, _ = PrepareUpstreamBody("anthropic",
		[]byte(`{"model":"vm","system":[{"type":"text","text":"core","cache_control":{"type":"ephemeral"}}],"messages":[]}`), "up", pre)
	sys := decodeBody(t, out)["system"].([]any)
	if len(sys) != 2 || sys[0].(map[string]any)["text"] != pre || sys[1].(map[string]any)["cache_control"] == nil {
		t.Fatalf("anthropic: %s", out)
	}
	if strings.Contains(string(out), "include_usage") {
		t.Fatal("anthropic 不该加 stream_options")
	}

	// 同样的输入两次改写必须逐字节相同（上游的提示词缓存靠它）。
	a, _, _ := PrepareUpstreamBody("anthropic", []byte(`{"model":"vm","system":"s","messages":[]}`), "up", pre)
	b, _, _ := PrepareUpstreamBody("anthropic", []byte(`{"model":"vm","system":"s","messages":[]}`), "up", pre)
	if string(a) != string(b) {
		t.Fatal("改写不确定")
	}
	if _, _, err := PrepareUpstreamBody("openai-v1", []byte(`[1]`), "up", pre); err == nil {
		t.Fatal("非对象请求体要报错")
	}
}

func signedFor(sess *Session, method, path string, body []byte, ts time.Time, nonce string) SignedHeaders {
	tsStr := strconv.FormatInt(ts.UnixMilli(), 10)
	return SignedHeaders{
		Session: sess.ID, Timestamp: tsStr, Nonce: nonce, Runtime: sess.Runtime,
		Signature: Sign(sess.Secret, Canonical(method, path, tsStr, nonce, body, sess.MachineID)),
	}
}

func TestSessionVerify(t *testing.T) {
	st := NewSessionStore()
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	st.now = func() time.Time { return now }
	sess := st.Issue("u1", "m1", "0.20.0/win32-x64")
	body := []byte(`{"model":"x"}`)
	const path = "/api/official/v1/chat/completions"
	nonce := "nonce-0123456789abcdef"

	h := signedFor(sess, "POST", path, body, now, nonce)
	if got, err := st.Verify("POST", path, body, h); err != nil || got.UserID != "u1" {
		t.Fatalf("合法请求应通过: %v", err)
	}
	if _, err := st.Verify("POST", path, body, h); !errors.Is(err, ErrReplay) {
		t.Fatalf("同一个随机数第二次应判重放: %v", err)
	}
	h2 := signedFor(sess, "POST", path, body, now, nonce+"x")
	if _, err := st.Verify("POST", path, []byte(`{"model":"y"}`), h2); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("请求体被改应判签名错: %v", err)
	}
	if _, err := st.Verify("POST", "/api/official/v1/messages", body, h2); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("路径被改应判签名错: %v", err)
	}
	stale := signedFor(sess, "POST", path, body, now.Add(-10*time.Minute), nonce+"y")
	if _, err := st.Verify("POST", path, body, stale); !errors.Is(err, ErrStaleRequest) {
		t.Fatalf("过时的时间戳应拒: %v", err)
	}
	other := signedFor(sess, "POST", path, body, now, nonce+"z")
	other.Runtime = "0.19.0/win32-x64"
	if _, err := st.Verify("POST", path, body, other); !errors.Is(err, ErrRuntimeChanged) {
		t.Fatalf("运行时头对不上应拒: %v", err)
	}
	unknown := signedFor(sess, "POST", path, body, now, nonce+"w")
	unknown.Session = "vmhs_nope"
	if _, err := st.Verify("POST", path, body, unknown); !errors.Is(err, ErrSessionUnknown) {
		t.Fatalf("不认识的会话: %v", err)
	}

	// 过期。
	now = now.Add(SessionTTL + time.Second)
	late := signedFor(sess, "POST", path, body, now, nonce+"v")
	if _, err := st.Verify("POST", path, body, late); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("过期会话: %v", err)
	}
}

func TestSessionIssueKeepsAtMostThreePerMachine(t *testing.T) {
	st := NewSessionStore()
	base := time.Now()
	var ids []string
	for i := 0; i < 5; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		st.now = func() time.Time { return at }
		ids = append(ids, st.Issue("u", "m", "").ID)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.sessions) != maxSessionsPerMachine {
		t.Fatalf("同一台机器应只留 %d 个会话，得到 %d", maxSessionsPerMachine, len(st.sessions))
	}
	if _, ok := st.sessions[ids[4]]; !ok {
		t.Fatal("最新的会话必须在")
	}
	if _, ok := st.sessions[ids[0]]; ok {
		t.Fatal("最旧的会话应被淘汰")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, 3)
	r1, ok1 := l.Acquire("u", "m1")
	_, ok2 := l.Acquire("u", "m1")
	_, ok3 := l.Acquire("u", "m1")
	if !ok1 || !ok2 || ok3 {
		t.Fatalf("每台机器上限 2：%v %v %v", ok1, ok2, ok3)
	}
	_, ok4 := l.Acquire("u", "m2")
	_, ok5 := l.Acquire("u", "m2")
	if !ok4 || ok5 {
		t.Fatalf("每个账号上限 3：%v %v", ok4, ok5)
	}
	r1()
	r1() // 重复释放无害
	if _, ok := l.Acquire("u", "m2"); !ok {
		t.Fatal("释放后应能再占")
	}
}

func TestCanonicalMatchesClientContract(t *testing.T) {
	// 与主仓 apps/api/internal/officialchannel 的 canonical 逐字节一致（两个独立模块，
	// 编译器帮不上；改一边必须改另一边）。
	got := Canonical("post", "/api/official/v1/messages", "1700000000000", "n0", []byte("{}"), "m1")
	want := "POST\n/api/official/v1/messages\n1700000000000\nn0\n44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a\nm1"
	if got != want {
		t.Fatalf("签名原文与客户端不一致:\n%q\n%q", got, want)
	}
}
