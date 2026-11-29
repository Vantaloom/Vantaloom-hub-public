package official

import (
	"encoding/json"
	"errors"
	"strings"
)

// DefaultPreamble 是云端强制系统提示的默认内容（管理后台可改）。
//
// 它由 Hub 加在**每一个**转发给上游的请求的系统提示最前面，客户端去不掉
// （Vantaloom-hub#6）：就算有人把官方渠道反代出去，请求里也带着 Vantaloom 的提示词。
// 内容是固定字节，所以不影响上游的提示词缓存。措辞刻意中性——标题生成、审批判官
// 这类辅助请求也走官方渠道，提示不能改变它们的输出格式。
const DefaultPreamble = "This request is served through Vantaloom's official channel and is part of the Vantaloom desktop agent. " +
	"Follow the instructions and output format given after this notice."

// PrepareUpstreamBody 把客户端发来的请求体改成发给上游的样子：
//   - model 换成上游模型名；
//   - 系统提示最前面加上 preamble（三种协议各自的位置）；
//   - OpenAI Chat 流式请求补上 stream_options.include_usage（否则拿不到用量）。
//
// 返回新的请求体与这次请求是不是流式。body 不是 JSON 对象时报错。
func PrepareUpstreamBody(protocol string, body []byte, upstreamModel, preamble string) ([]byte, bool, error) {
	var req map[string]json.RawMessage
	if err := json.Unmarshal(body, &req); err != nil || req == nil {
		return nil, false, errors.New("request body must be a JSON object")
	}
	model, _ := json.Marshal(upstreamModel)
	req["model"] = model

	stream := false
	if raw, ok := req["stream"]; ok {
		_ = json.Unmarshal(raw, &stream)
	}

	preamble = strings.TrimSpace(preamble)
	if preamble != "" {
		var err error
		switch protocol {
		case "anthropic":
			err = prependAnthropicSystem(req, preamble)
		case "openai-responses":
			err = prependResponsesInstructions(req, preamble)
		default:
			err = prependChatSystem(req, preamble)
		}
		if err != nil {
			return nil, false, err
		}
	}

	if stream && protocol != "anthropic" && protocol != "openai-responses" {
		so := map[string]json.RawMessage{}
		if raw, ok := req["stream_options"]; ok {
			_ = json.Unmarshal(raw, &so)
		}
		so["include_usage"] = json.RawMessage(`true`)
		merged, _ := json.Marshal(so)
		req["stream_options"] = merged
	}

	out, err := json.Marshal(req)
	if err != nil {
		return nil, false, err
	}
	return out, stream, nil
}

// prependChatSystem：Chat Completions 的 messages。第一条是 system / developer 就并进
// 它（有的上游不接受多条 system），否则在最前面插一条 system。
func prependChatSystem(req map[string]json.RawMessage, preamble string) error {
	var messages []map[string]json.RawMessage
	if raw, ok := req["messages"]; ok {
		if err := json.Unmarshal(raw, &messages); err != nil {
			return errors.New("messages must be an array of objects")
		}
	}
	text, _ := json.Marshal(preamble)
	if len(messages) > 0 {
		var role string
		_ = json.Unmarshal(messages[0]["role"], &role)
		if role == "system" || role == "developer" {
			merged, ok := prependContent(messages[0]["content"], preamble)
			if ok {
				messages[0]["content"] = merged
				out, err := json.Marshal(messages)
				if err != nil {
					return err
				}
				req["messages"] = out
				return nil
			}
		}
	}
	first := map[string]json.RawMessage{"role": json.RawMessage(`"system"`), "content": text}
	messages = append([]map[string]json.RawMessage{first}, messages...)
	out, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	req["messages"] = out
	return nil
}

// prependContent 把 preamble 并进一条消息的 content：字符串就拼在前面，数组就在最前
// 插一个 text 块。其它形状返回 ok=false（调用方改成插一条新消息）。
func prependContent(raw json.RawMessage, preamble string) (json.RawMessage, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		out, _ := json.Marshal(preamble + "\n\n" + s)
		return out, true
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) == nil {
		block, _ := json.Marshal(map[string]string{"type": "text", "text": preamble})
		out, _ := json.Marshal(append([]json.RawMessage{block}, parts...))
		return out, true
	}
	return nil, false
}

// prependResponsesInstructions：Responses 的 instructions 字段。
func prependResponsesInstructions(req map[string]json.RawMessage, preamble string) error {
	instructions := preamble
	if raw, ok := req["instructions"]; ok && string(raw) != "null" {
		var existing string
		if err := json.Unmarshal(raw, &existing); err != nil {
			return errors.New("instructions must be a string")
		}
		if strings.TrimSpace(existing) != "" {
			instructions = preamble + "\n\n" + existing
		}
	}
	out, _ := json.Marshal(instructions)
	req["instructions"] = out
	return nil
}

// prependAnthropicSystem：Anthropic 的 system（字符串或 text 块数组）。数组就在最前
// 插一个 text 块（不带 cache_control，不占缓存断点名额）。
func prependAnthropicSystem(req map[string]json.RawMessage, preamble string) error {
	raw, ok := req["system"]
	if !ok || string(raw) == "null" {
		out, _ := json.Marshal(preamble)
		req["system"] = out
		return nil
	}
	merged, ok := prependContent(raw, preamble)
	if !ok {
		return errors.New("system must be a string or an array of blocks")
	}
	req["system"] = merged
	return nil
}
