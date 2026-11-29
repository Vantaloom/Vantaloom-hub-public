package relay

// 协议消息类型 + NDJSON 帧编解码。
//
// 中继协议跑在 QUIC 流上，每条消息是一个 JSON 对象后跟换行符 `\n`
// （NDJSON 风格）。控制流上跑 HELLO/HELLO-OK/HELLO-ERR/INCOMING；
// 电路建立流上跑 OPEN/OPEN-OK/OPEN-ERR/ACCEPT。
//
// 主叫方（A）发 OPEN 后必然收到一帧回执：配对成功是 OPEN-OK，失败是
// OPEN-ERR。OPEN-OK 之后本流即字节管道，中继不再解析其内容（A↔B 在其上
// 跑 mTLS + yamux）。**成功必须有显式回执**：早期版本以「短时间内没收到
// OPEN-ERR」判定成功，等于每次中继建连都白等一个猜测窗口（2s），而中继
// 恰恰是给最差网络兜底的路径。被叫方（B）发 ACCEPT 后无回执——它的流一
// 经投递就直接进入对拼。

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// 消息类型常量。
const (
	MsgHello    = "HELLO"     // 客户端 → 中继：登记控制连接
	MsgHelloOK  = "HELLO-OK"  // 中继 → 客户端：登记成功，回带反射地址
	MsgHelloErr = "HELLO-ERR" // 中继 → 客户端：登记失败
	MsgOpen     = "OPEN"      // 客户端 → 中继：发起电路
	MsgOpenOK   = "OPEN-OK"   // 中继 → 主叫方：配对成功，此帧之后本流即字节管道
	MsgOpenErr  = "OPEN-ERR"  // 中继 → 客户端：电路建立失败
	MsgIncoming = "INCOMING"  // 中继 → 被叫方控制流：有电路呼入
	MsgAccept   = "ACCEPT"    // 被叫方 → 中继：接受电路
)

// Message 是所有协议消息的联合体。Type 字段区分具体消息；未用字段
// 在对应消息类型下为零值/空。用指针语义：只读 Type 做分发，再按类型
// 取所需字段。
type Message struct {
	Type         string `json:"type"`
	MachineID    string `json:"machineId,omitempty"`    // HELLO
	JWT          string `json:"jwt,omitempty"`          // HELLO/OPEN/ACCEPT
	ObservedAddr string `json:"observedAddr,omitempty"` // HELLO-OK
	CircuitID    string `json:"circuitId,omitempty"`    // OPEN/OPEN-ERR/INCOMING/ACCEPT
	Target       string `json:"target,omitempty"`       // OPEN（被叫 machineId）
	From         string `json:"from,omitempty"`         // INCOMING（主叫 machineId）
	Reason       string `json:"reason,omitempty"`       // *-ERR

	// Rendezvous 是**匿名会合键**：临时连接（tempconn）场景下双方都可能没有
	// Hub 账号，于是拿不到 JWT，也就登记不了控制连接、更收不到反拨信令——被控
	// 端一旦在 NAT 后面就彻底不可达（0.15.37 之前的死局）。会合模式让两端用同一
	// 个会合键在中继处配对：HELLO 用它登记、OPEN 用它寻址、ACCEPT 用它认领。
	//
	// 该键是**连接码里那把持久会合密钥的 sha256**，中继因此永远看不到密钥本身，
	// 也就无法冒充任何一方去兑换。中继看到的仍然只有密文：A 与 B 在配对出的字节
	// 管道上跑 mTLS（A 按连接码里的 SPKI 指纹钉扎 B），所以哪怕中继自己想插到
	// 中间，握手也会当场失败——它只能拒绝服务，不能冒名。
	Rendezvous string `json:"rz,omitempty"` // HELLO/OPEN/ACCEPT（匿名会合）
}

// textFrameWriter 是能发送 WebSocket 文本帧的写入器（wsStream 实现）。
// encodeFrame 优先用 WriteText 发送 NDJSON，使 WSS 控制帧以 TextMessage
// 传输（客户端期望控制帧为文本消息，字节管道数据为二进制消息）。
type textFrameWriter interface {
	WriteText(p []byte) (int, error)
}

// encodeFrame 把 msg 编码成 NDJSON 帧（JSON + '\n'）并写入 w。
// 若 w 实现了 textFrameWriter（即 wsStream），用 TextMessage 发送；
// 否则（QUIC 流或 *bufio.Writer）直接写字节。
func encodeFrame(w io.Writer, msg Message) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("编码消息: %w", err)
	}
	framed := append(b, '\n')
	if tw, ok := w.(textFrameWriter); ok {
		if _, err := tw.WriteText(framed); err != nil {
			return fmt.Errorf("写入帧: %w", err)
		}
		return nil
	}
	if _, err := w.Write(framed); err != nil {
		return fmt.Errorf("写入帧: %w", err)
	}
	return nil
}

// decodeFrame 从 r 读取一行 NDJSON 并解码为 Message。r 应为 *bufio.Reader
// （QUIC 流包一层 bufio）。遇到 EOF 或空行返回 io.EOF。
func decodeFrame(r *bufio.Reader) (Message, error) {
	var msg Message
	line, err := r.ReadBytes('\n')
	if err != nil {
		if err == io.EOF && len(line) == 0 {
			return msg, io.EOF
		}
		// ReadBytes 在读到 '\n' 前遇到 EOF 会把已读字节连同 io.EOF 一起返回；
		// 若已有内容则先尝试解码，否则上抛。
		if len(line) == 0 {
			return msg, fmt.Errorf("读取帧: %w", err)
		}
	}
	if err := json.Unmarshal(line, &msg); err != nil {
		return msg, fmt.Errorf("解码帧 %q: %w", string(line), err)
	}
	return msg, nil
}
