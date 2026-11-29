package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

// ── 模型路由云端同步（0.15.38，账户危险操作，默认关闭）──
//
// 一份**按条目**的共享账本：用户的每条模型路由 / 聚合模型组在这里各占一行，
// 主键 = (user_id, kind, item_id, source_machine) —— 与客户端 AdoptFromMerge 的
// 合并键逐字对齐，云端因此不需要理解路由本身的语义，只做同一套 LWW 仲裁。
//
// 三条硬性质，都是为了「不能因为同步反而丢配置」：
//
//  1. **每条目原子 LWW**：写入是单条 conditional upsert
//     （WHERE excluded.sync_seq > model_route_sync.sync_seq），落后的写入者无论
//     怎么并发都不可能盖掉更新的版本。绝不做「读出来 → 合并 → 整份写回」，
//     那种写法两台机器同时同步就会互相抹掉对方。
//  2. **删除靠墓碑而非缺席**：客户端删掉一条路由会保留记录并置 deleted=1、
//     bump sync_seq。云端永远不会把「你这次没上传某条」理解成删除——
//     **一台刚加入、本地 0 条路由的新机器因此不可能清空云端**。
//  3. **增量拉取靠服务端 rev**：rev 是每用户单调递增的批次号（与 sync_seq 无关，
//     后者是客户端时钟派生的条目版本）。客户端只需记住上次的 rev 游标。
//
// rev 是**逐条**分配的（不是每批一个）。这一点是刻意的：若一批写入共享同一个
// rev，分页就必须整组返回——而一台机器首次开启同步会一次推上来它的**全部**路由，
// 那个组可能远超单次响应预算，于是要么截断（游标推过去 = 永久丢数据），要么
// 硬发一个撑爆客户端读取上限的胖响应。逐条 rev 让每个条目自成边界，分页可以
// 停在任何一条上，两难消失。条件 upsert 未生效的条目留下 rev 空洞，对
// `rev > 游标` 的查询完全无害。

// ModelRouteSyncItem 是账本里的一行。Payload 是客户端的条目原文（路由/模型组
// 的 JSON），Hub 不解析它——里面有 API key，Hub 只做存取不做理解。
//
// ⚠️ Payload 的线格式是**裸 JSON 对象**，不是被引号包起来的 JSON 字符串。
// 这条不是风格选择，是与客户端唯一存在过的形态对齐：
// `apps/api/internal/modelroutes.SyncItem.Payload` 从 0.15.38 落地起就是
// `json.RawMessage`，它序列化出来永远是对象。这里曾经写成 `string`，后果是
// 两个方向同时坏掉，而且坏得一响一哑：
//
//   - 推方向：`{"payload":{…}}` 解不进 `string` 字段，
//     `json.NewDecoder(...).Decode(&req)` 整个请求失败 ⇒ 只要本机有任何一条
//     待推路由就必 400（用户看到的那句 `invalid request body`）。
//     `items` 为空的纯拉取反而能过，于是开关能开、状态行有数，
//     **推方向却从来没成功过一次**。
//   - 拉方向：Hub 会把 payload 回传成 JSON 字符串（`"{\"id\":…}"`）。客户端的
//     `json.RawMessage` 照单全收（那确实是合法 JSON），但 `MergeSynced` 拿它
//     去 `json.Unmarshal` 成 Route 必然失败，于是**每一条都被静默跳过**：
//     applied=0、err=nil、游标照常前进，同步显示成功而实际什么都没同步。
//
// 两侧统一成 `json.RawMessage` 是这条线唯一自洽的形态。DB 列仍是 TEXT，存的
// 是裸对象文本（读写处有显式的 string ⇄ RawMessage 转换，见下）。
type ModelRouteSyncItem struct {
	Kind          string          `json:"kind"` // "route" | "group"
	ItemID        string          `json:"id"`
	SourceMachine string          `json:"sourceMachine"`
	SyncSeq       int64           `json:"syncSeq"`
	Deleted       bool            `json:"deleted,omitempty"`
	Payload       json.RawMessage `json:"payload"`
	Rev           int64           `json:"rev,omitempty"`
	UpdatedAt     string          `json:"updatedAt,omitempty"`
}

// modelRouteSyncMaxBytes 是单次拉取的载荷预算（超出即分页）。单个条目超预算时
// 仍整条返回——宁可一次胖响应，也不能让某条路由永远同步不过去。
const modelRouteSyncMaxBytes = 2 << 20

// modelRouteSyncMaxItems 是单次拉取的条目上限（预算的第二道闸）。
const modelRouteSyncMaxItems = 200

// SyncModelRoutes 在**一个事务**里完成「合并上传 + 增量下发」：
//   - 每条上传项按 sync_seq 做条件 upsert（更旧的写入静默丢弃）；
//   - 返回 rev > since 的条目（按 rev 组切分分页）与客户端应记录的新游标。
//
// more=true 表示还有更多条目（客户端应立即再同步一次）。
func (s *Store) SyncModelRoutes(userID string, items []ModelRouteSyncItem, since int64) (cursor int64, out []ModelRouteSyncItem, more bool, err error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return 0, nil, false, fmt.Errorf("empty user id")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, nil, false, err
	}
	defer tx.Rollback()

	// 先一次性 bump 版本号（每条一个 + 1 个「本次同步」的水位）：这条 UPDATE
	// 立刻取到写锁，本用户的并发同步因此被串行化（后来者阻塞到前者提交，再读到
	// 已递增的值）。随后的 SELECT 读的是本事务自己未提交的值，不会与他人交错。
	if _, err = tx.Exec(
		`INSERT INTO model_route_sync_rev (user_id, rev) VALUES (?, 0) ON CONFLICT(user_id) DO NOTHING`, userID,
	); err != nil {
		return 0, nil, false, err
	}
	if _, err = tx.Exec(`UPDATE model_route_sync_rev SET rev = rev + ? WHERE user_id = ?`, int64(len(items))+1, userID); err != nil {
		return 0, nil, false, err
	}
	var endRev int64
	if err = tx.QueryRow(`SELECT rev FROM model_route_sync_rev WHERE user_id = ?`, userID).Scan(&endRev); err != nil {
		return 0, nil, false, err
	}
	itemRev := endRev - int64(len(items))

	for _, item := range items {
		itemRev++
		kind := strings.TrimSpace(item.Kind)
		id := strings.TrimSpace(item.ItemID)
		if kind == "" || id == "" {
			continue
		}
		// 载荷必须是一个合法 JSON 对象才准落库。API 层已经校验过一遍，这里
		// 再挡一次是因为**读回来的东西会被原样嵌进响应体**：writeJSON 是
		// 「先 WriteHeader 再 Encode」，一个非法的 json.RawMessage 会让响应
		// 在中途截断（200 + 半截 JSON），一条坏行足以毁掉该用户的整条同步链。
		// 不合格的行绝不写进来，坏数据就不可能从这里长出来。
		payload := strings.TrimSpace(string(item.Payload))
		if payload == "" || payload[0] != '{' || !json.Valid([]byte(payload)) {
			// 只报结构信息：payload 里带着渠道 API key，任何形式的内容回显都是泄露面。
			log.Printf("[routesync] 拒绝落库：载荷不是 JSON 对象 user=%s kind=%s id=%s（内容不打印：含渠道密钥）", userID, kind, id)
			continue
		}
		deleted := 0
		if item.Deleted {
			deleted = 1
		}
		if _, err = tx.Exec(
			`INSERT INTO model_route_sync
			   (user_id, kind, item_id, source_machine, sync_seq, deleted, payload, rev, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(user_id, kind, item_id, source_machine) DO UPDATE SET
			   sync_seq   = excluded.sync_seq,
			   deleted    = excluded.deleted,
			   payload    = excluded.payload,
			   rev        = excluded.rev,
			   updated_at = excluded.updated_at
			 WHERE excluded.sync_seq > model_route_sync.sync_seq`,
			userID, kind, id, strings.TrimSpace(item.SourceMachine), item.SyncSeq, deleted,
			// 显式转成 string：payload 列是 TEXT，而 json.RawMessage 底层是
			// []byte，直接传会被驱动当 BLOB 绑定（SQLite 的 TEXT 亲和性**不会**
			// 把 BLOB 转回 TEXT），存量行与新行的存储类型就此分家。
			payload, itemRev, strings.TrimSpace(item.UpdatedAt),
		); err != nil {
			return 0, nil, false, err
		}
	}

	// 多取一条用来判断是否还有下一页（并据此找到 rev 组边界）。
	rows, err := tx.Query(
		`SELECT kind, item_id, source_machine, sync_seq, deleted, payload, rev, updated_at
		   FROM model_route_sync
		  WHERE user_id = ? AND rev > ?
		  ORDER BY rev ASC, kind ASC, item_id ASC
		  LIMIT ?`,
		userID, since, modelRouteSyncMaxItems+1,
	)
	if err != nil {
		return 0, nil, false, err
	}
	var fetched []ModelRouteSyncItem
	bytesUsed := 0
	// scanned / lastScannedRev 记的是**扫过**的行（含被丢弃的坏行），与 fetched
	// （真正回传的行）分开。分页判据必须看 scanned：拿 fetched 去比上限，
	// 一页里只要丢掉一行就会把「还有下一页」误判成 false，后面的条目永远拉不到。
	scanned := 0
	lastScannedRev := int64(0)
	for rows.Next() {
		var item ModelRouteSyncItem
		var deleted int
		// payload 列扫进 string 再转 RawMessage：列是 TEXT，扫进 []byte 也能work，
		// 但走 string 让「DB 里是文本、线上是对象」这层转换留在明面上。
		var payload string
		if err = rows.Scan(&item.Kind, &item.ItemID, &item.SourceMachine, &item.SyncSeq, &deleted, &payload, &item.Rev, &item.UpdatedAt); err != nil {
			rows.Close()
			return 0, nil, false, err
		}
		scanned++
		lastScannedRev = item.Rev
		// 存量行的最后一道闸：写入口不可能放非法 JSON 进来，但直接改库（运维手
		// 工 UPDATE、外部工具）能。非法 RawMessage 会让整个响应体截断成半截
		// JSON，所以宁可丢这一条并留日志，也不能让它毒死该用户的全部同步。
		if !json.Valid([]byte(payload)) {
			log.Printf("[routesync] 跳过载荷非法的存量行 user=%s kind=%s id=%s rev=%d（内容不打印：含渠道密钥）", userID, item.Kind, item.ItemID, item.Rev)
			continue
		}
		item.Payload = json.RawMessage(payload)
		item.Deleted = deleted != 0
		fetched = append(fetched, item)
		bytesUsed += len(item.Payload)
		if bytesUsed > modelRouteSyncMaxBytes {
			break
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, nil, false, err
	}

	// rev 逐条分配 ⇒ 每个条目自成边界，游标停在最后一条上不会跳过任何东西。
	out = fetched
	more = scanned > modelRouteSyncMaxItems || bytesUsed > modelRouteSyncMaxBytes
	if more && len(out) > modelRouteSyncMaxItems {
		out = out[:modelRouteSyncMaxItems]
	}
	cursor = endRev
	if more {
		if len(out) > 0 {
			cursor = out[len(out)-1].Rev
		} else {
			// 整页都是坏行（全被上面丢掉）：游标必须推到已扫过的最后一条，
			// 否则下一轮原地重扫同一批坏行，后面真正的条目永远轮不到。
			cursor = lastScannedRev
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, nil, false, err
	}
	return cursor, out, more, nil
}

// PurgeModelRouteSync 删除某用户在云端的全部同步账本（关闭同步 / 清除云端副本）。
// 游标计数器一并清掉，重新开启时从零开始。
func (s *Store) PurgeModelRouteSync(userID string) (int64, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return 0, fmt.Errorf("empty user id")
	}
	res, err := s.db.Exec(`DELETE FROM model_route_sync WHERE user_id = ?`, userID)
	if err != nil {
		return 0, err
	}
	removed, _ := res.RowsAffected()
	if _, err := s.db.Exec(`DELETE FROM model_route_sync_rev WHERE user_id = ?`, userID); err != nil {
		return removed, err
	}
	return removed, nil
}

// ModelRouteSyncStats 汇报云端账本规模（前端展示「云端有多少条」）。
func (s *Store) ModelRouteSyncStats(userID string) (live int, tombstones int, rev int64, err error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return 0, 0, 0, fmt.Errorf("empty user id")
	}
	row := s.db.QueryRow(
		`SELECT COALESCE(SUM(CASE WHEN deleted = 0 THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN deleted = 1 THEN 1 ELSE 0 END), 0)
		   FROM model_route_sync WHERE user_id = ?`, userID)
	if err = row.Scan(&live, &tombstones); err != nil {
		return 0, 0, 0, err
	}
	err = s.db.QueryRow(`SELECT rev FROM model_route_sync_rev WHERE user_id = ?`, userID).Scan(&rev)
	if err == sql.ErrNoRows {
		return live, tombstones, 0, nil
	}
	return live, tombstones, rev, err
}
