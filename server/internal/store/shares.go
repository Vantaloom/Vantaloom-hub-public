package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

// ErrShareNotFound 表示分享 id 不存在（或不属于调用者——删除路径上刻意不区分
// 这两种情况，见 DeleteSharedConversation）。
var ErrShareNotFound = errors.New("shared conversation not found")

// shareIDBytes 是分享 id 的熵。
//
// 分享页是**公开无鉴权**的：链接本身就是唯一的准入凭据。所以 id 绝不能是自增
// 序号、时间戳派生值或 8 位短码——那等于把别人的私有转录挂在一个能被枚举的地址
// 上。18 字节随机 → base64url 24 个字符，远超「至少 16 字节熵」的底线，且短到
// 能贴进聊天框。
const shareIDBytes = 18

// newShareID 生成一个 URL 安全的高熵分享 id。
//
// 用 crypto/rand；读失败时**返回错误而不是回落到弱随机**——一个可预测的 id 会
// 悄悄地把所有分享变成公开可枚举的，而调用方看不出任何异常。
func newShareID() (string, error) {
	b := make([]byte, shareIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateSharedConversation 落一条分享记录。payload 是本机上传的紧凑转录 JSON
// 原文（Hub 不改写一个字节，渲染时才解）。
func (s *Store) CreateSharedConversation(
	userID, title, machineID, conversationID string,
	convCount, rounds int,
	payload []byte,
) (models.SharedConversation, error) {
	id, err := newShareID()
	if err != nil {
		return models.SharedConversation{}, err
	}
	rec := models.SharedConversation{
		ID:             id,
		UserID:         userID,
		Title:          title,
		MachineID:      machineID,
		ConversationID: conversationID,
		ConvCount:      convCount,
		Rounds:         rounds,
		Size:           len(payload),
		CreatedAt:      time.Now().UTC(),
		Views:          0,
	}
	_, err = s.db.Exec(
		`INSERT INTO shared_conversations
		 (id, user_id, title, machine_id, conversation_id, conv_count, rounds, size, payload, created_at, views)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		rec.ID, rec.UserID, rec.Title, rec.MachineID, rec.ConversationID,
		rec.ConvCount, rec.Rounds, rec.Size, payload, timeStr(rec.CreatedAt),
	)
	if err != nil {
		return models.SharedConversation{}, err
	}
	return rec, nil
}

// ListSharedConversationsByUser 列出某个用户的分享，最新在前。**不带 payload**。
func (s *Store) ListSharedConversationsByUser(userID string) ([]models.SharedConversation, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, title, machine_id, conversation_id, conv_count, rounds, size, created_at, views
		 FROM shared_conversations WHERE user_id = ? ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.SharedConversation{}
	for rows.Next() {
		rec, err := scanShareMeta(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// GetSharedConversation 按 id 取元信息 + 载荷正文（公开分享页渲染用）。
// 不存在时返回 ErrShareNotFound。
func (s *Store) GetSharedConversation(id string) (models.SharedConversation, []byte, error) {
	var rec models.SharedConversation
	var machineID, conversationID sql.NullString
	var convCount, rounds, size, views sql.NullInt64
	var createdAt sql.NullString
	var payload []byte

	err := s.db.QueryRow(
		`SELECT id, user_id, title, machine_id, conversation_id, conv_count, rounds, size, created_at, views, payload
		 FROM shared_conversations WHERE id = ?`, id,
	).Scan(&rec.ID, &rec.UserID, &rec.Title, &machineID, &conversationID,
		&convCount, &rounds, &size, &createdAt, &views, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return models.SharedConversation{}, nil, ErrShareNotFound
	}
	if err != nil {
		return models.SharedConversation{}, nil, err
	}
	rec.MachineID = machineID.String
	rec.ConversationID = conversationID.String
	rec.ConvCount = int(convCount.Int64)
	rec.Rounds = int(rounds.Int64)
	rec.Size = int(size.Int64)
	rec.CreatedAt = parseTime(createdAt.String)
	rec.Views = int(views.Int64)
	return rec, payload, nil
}

// DeleteSharedConversation 删除一条分享，**只在 user_id 匹配时**生效。
//
// 刻意不先查存在性再比属主：那会让「别人的分享」与「不存在的分享」返回不同的
// 错误，等于给出一个存在性探测口。这里一律回 ErrShareNotFound（API 层译成 404）。
func (s *Store) DeleteSharedConversation(id, userID string) error {
	res, err := s.db.Exec(
		`DELETE FROM shared_conversations WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrShareNotFound
	}
	return nil
}

// BumpSharedConversationViews 把浏览计数 +1。调用方按 best-effort 处理失败
// ——计数掉一次远好过让分享页因此打不开。
func (s *Store) BumpSharedConversationViews(id string) error {
	_, err := s.db.Exec(
		`UPDATE shared_conversations SET views = COALESCE(views, 0) + 1 WHERE id = ?`, id)
	return err
}

// scanShareMeta 读一行元信息（列顺序与 ListSharedConversationsByUser 的 SELECT 对齐）。
func scanShareMeta(rows *sql.Rows) (models.SharedConversation, error) {
	var rec models.SharedConversation
	var machineID, conversationID sql.NullString
	var convCount, rounds, size, views sql.NullInt64
	var createdAt sql.NullString
	if err := rows.Scan(&rec.ID, &rec.UserID, &rec.Title, &machineID, &conversationID,
		&convCount, &rounds, &size, &createdAt, &views); err != nil {
		return models.SharedConversation{}, err
	}
	rec.MachineID = machineID.String
	rec.ConversationID = conversationID.String
	rec.ConvCount = int(convCount.Int64)
	rec.Rounds = int(rounds.Int64)
	rec.Size = int(size.Int64)
	rec.CreatedAt = parseTime(createdAt.String)
	rec.Views = int(views.Int64)
	return rec, nil
}
