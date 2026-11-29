package official

import (
	"bytes"
	"encoding/json"
)

// UsageTap 挂在上游响应流的旁路上（io.Writer），边转发边把用量取出来。
//
// 只解析 SSE 的 data 行里**带 usage 字样**的那几条，内存有界：一行超过 maxTapLine
// 就丢掉那一行（真实的 usage 事件只有几百字节，超长的是正文增量，与计费无关）。
// 非流式响应（整份 JSON）同样能吃：Finish 时把攒下的整份正文当一个 JSON 解析。
type UsageTap struct {
	protocol string
	line     []byte
	overflow bool
	// whole 攒非流式响应的整份正文（上限 maxTapWhole），流式时不用。
	whole     []byte
	wholeFull bool
	sawSSE    bool
	usage     Usage
	found     bool
}

const (
	maxTapLine  = 1 << 20
	maxTapWhole = 8 << 20
)

// NewUsageTap 按协议（models.OfficialProtocol*）建一个旁路。
func NewUsageTap(protocol string) *UsageTap {
	return &UsageTap{protocol: protocol}
}

// Write 吃进一段响应字节（永不报错，绝不影响转发）。
func (t *UsageTap) Write(p []byte) (int, error) {
	// 整份正文只为非流式响应攒；一认出是 SSE 就不再攒（流可以很长）。
	if !t.wholeFull && !t.sawSSE {
		if len(t.whole)+len(p) > maxTapWhole {
			t.wholeFull = true
			t.whole = nil
		} else {
			t.whole = append(t.whole, p...)
		}
	}
	rest := p
	for len(rest) > 0 {
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			t.appendLine(rest)
			break
		}
		t.appendLine(rest[:i])
		t.flushLine()
		rest = rest[i+1:]
	}
	if t.sawSSE {
		t.whole = nil
	}
	return len(p), nil
}

func (t *UsageTap) appendLine(p []byte) {
	if t.overflow {
		return
	}
	if len(t.line)+len(p) > maxTapLine {
		t.overflow = true
		t.line = t.line[:0]
		return
	}
	t.line = append(t.line, p...)
}

func (t *UsageTap) flushLine() {
	line := bytes.TrimRight(t.line, "\r")
	overflow := t.overflow
	t.line = t.line[:0]
	t.overflow = false
	if overflow {
		return
	}
	if !bytes.HasPrefix(line, []byte("data:")) {
		if bytes.HasPrefix(line, []byte("event:")) {
			t.sawSSE = true
		}
		return
	}
	t.sawSSE = true
	data := bytes.TrimSpace(line[len("data:"):])
	if !bytes.Contains(data, []byte(`"usage"`)) {
		return
	}
	var payload map[string]any
	if json.Unmarshal(data, &payload) != nil {
		return
	}
	t.absorbEvent(payload)
}

// absorbEvent 从一条流事件里取用量（三种协议各自的位置）。
func (t *UsageTap) absorbEvent(payload map[string]any) {
	var u *Usage
	switch t.protocol {
	case "anthropic":
		switch payload["type"] {
		case "message_start":
			if message, _ := payload["message"].(map[string]any); message != nil {
				u = parseAnthropicUsage(message["usage"])
			}
		default:
			u = parseAnthropicUsage(payload["usage"])
		}
	case "openai-responses":
		if response, _ := payload["response"].(map[string]any); response != nil {
			u = parseResponsesUsage(response["usage"])
		} else {
			u = parseResponsesUsage(payload["usage"])
		}
	default:
		u = parseOpenAIUsage(payload["usage"])
	}
	if u != nil {
		t.usage = mergeUsage(t.usage, *u)
		t.found = true
	}
}

// Finish 在响应读完后调用：非流式响应在这里整份解析。返回用量与是否找到。
func (t *UsageTap) Finish() (Usage, bool) {
	if len(t.line) > 0 {
		t.flushLine()
	}
	if !t.found && !t.sawSSE && !t.wholeFull && len(t.whole) > 0 {
		var payload map[string]any
		if json.Unmarshal(bytes.TrimSpace(t.whole), &payload) == nil {
			switch t.protocol {
			case "anthropic":
				if u := parseAnthropicUsage(payload["usage"]); u != nil {
					t.usage, t.found = *u, true
				}
			case "openai-responses":
				if u := parseResponsesUsage(payload["usage"]); u != nil {
					t.usage, t.found = *u, true
				}
			default:
				if u := parseOpenAIUsage(payload["usage"]); u != nil {
					t.usage, t.found = *u, true
				}
			}
		}
	}
	t.whole = nil
	return t.usage, t.found
}
