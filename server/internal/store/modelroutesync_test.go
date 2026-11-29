package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

func syncTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := New(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func item(id string, seq int64, deleted bool) ModelRouteSyncItem {
	return ModelRouteSyncItem{
		Kind:          "route",
		ItemID:        id,
		SourceMachine: "local",
		SyncSeq:       seq,
		Deleted:       deleted,
		Payload:       json.RawMessage(fmt.Sprintf(`{"id":%q,"syncSeq":%d}`, id, seq)),
	}
}

// TestSyncModelRoutesRoundTrip: 推上去的条目能被另一台机器（另一个游标）拉下来。
func TestSyncModelRoutesRoundTrip(t *testing.T) {
	store := syncTestStore(t)

	cursorA, items, more, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 100, false)}, 0)
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if more {
		t.Fatalf("unexpected more=true")
	}
	if len(items) != 1 || items[0].ItemID != "r1" {
		t.Fatalf("push should echo the item back, got %+v", items)
	}

	// 第二台机器（游标 0）拉取，不推任何东西。
	_, pulled, _, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(pulled) != 1 || pulled[0].SyncSeq != 100 {
		t.Fatalf("second machine should pull r1@100, got %+v", pulled)
	}

	// 拿着 A 的游标再拉 —— 没有新东西。
	_, empty, _, err := store.SyncModelRoutes("u1", nil, cursorA)
	if err != nil {
		t.Fatalf("incremental pull: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("incremental pull should be empty, got %+v", empty)
	}
}

// TestSyncModelRoutesLWW: 旧版本永远盖不掉新版本，新版本一定盖旧版本。
func TestSyncModelRoutesLWW(t *testing.T) {
	store := syncTestStore(t)
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 200, false)}, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// 落后的写入者：被静默丢弃，云端仍是 200。
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 150, false)}, 0); err != nil {
		t.Fatalf("stale push: %v", err)
	}
	_, items, _, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(items) != 1 || items[0].SyncSeq != 200 {
		t.Fatalf("stale write must not clobber newer row, got %+v", items)
	}

	// 更新的写入者胜出。
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 300, false)}, 0); err != nil {
		t.Fatalf("newer push: %v", err)
	}
	_, items, _, err = store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(items) != 1 || items[0].SyncSeq != 300 {
		t.Fatalf("newer write should win, got %+v", items)
	}
}

// TestSyncModelRoutesNewMachineCannotWipeCloud 是本功能最关键的安全性质：
// 一台本地 0 条路由的新机器同步时，云端条目一条都不能少。
func TestSyncModelRoutesNewMachineCannotWipeCloud(t *testing.T) {
	store := syncTestStore(t)
	seed := []ModelRouteSyncItem{item("r1", 100, false), item("r2", 110, false), item("r3", 120, false)}
	if _, _, _, err := store.SyncModelRoutes("u1", seed, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// 新机器：空 items、游标 0。
	_, pulled, _, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("new machine sync: %v", err)
	}
	if len(pulled) != 3 {
		t.Fatalf("new machine should pull all 3, got %d", len(pulled))
	}
	live, tombstones, _, err := store.ModelRouteSyncStats("u1")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if live != 3 || tombstones != 0 {
		t.Fatalf("cloud must be untouched by an empty sync, got live=%d tombstones=%d", live, tombstones)
	}
}

// TestSyncModelRoutesTombstonePropagates: 删除必须靠墓碑传播（而不是缺席）。
func TestSyncModelRoutesTombstonePropagates(t *testing.T) {
	store := syncTestStore(t)
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 100, false)}, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 400, true)}, 0); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	_, pulled, _, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(pulled) != 1 || !pulled[0].Deleted {
		t.Fatalf("tombstone must be delivered to peers, got %+v", pulled)
	}
	live, tombstones, _, err := store.ModelRouteSyncStats("u1")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if live != 0 || tombstones != 1 {
		t.Fatalf("expected 0 live / 1 tombstone, got %d/%d", live, tombstones)
	}
}

// TestSyncModelRoutesUserIsolation: 账号之间彼此不可见。
func TestSyncModelRoutesUserIsolation(t *testing.T) {
	store := syncTestStore(t)
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 100, false)}, 0); err != nil {
		t.Fatalf("seed u1: %v", err)
	}
	_, items, _, err := store.SyncModelRoutes("u2", nil, 0)
	if err != nil {
		t.Fatalf("pull u2: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("u2 must not see u1 rows, got %+v", items)
	}
}

// TestSyncModelRoutesPagingLosesNothing：一次推上来 500 条（一台机器首次开启
// 同步就是这个形状）后分页拉取，必须一条不少。rev 逐条分配是这条性质的依据：
// 若一批共享同一个 rev，这一页要么被从组中间截断（游标推过去 = 永久丢数据），
// 要么必须整组返回而撑爆响应预算。
func TestSyncModelRoutesPagingLosesNothing(t *testing.T) {
	store := syncTestStore(t)
	var items []ModelRouteSyncItem
	for i := 0; i < 500; i++ {
		items = append(items, item(fmt.Sprintf("r%03d", i), int64(1000+i), false))
	}
	if _, _, _, err := store.SyncModelRoutes("u1", items, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}

	cursor, page, more, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if !more {
		t.Fatalf("expected more=true on the first page of 500 rows")
	}
	if len(page) > modelRouteSyncMaxItems {
		t.Fatalf("page must respect the item cap, got %d", len(page))
	}
	if cursor != page[len(page)-1].Rev {
		t.Fatalf("truncated page must set the cursor to its last row's rev (%d), got %d", page[len(page)-1].Rev, cursor)
	}

	seen := map[string]bool{}
	for _, entry := range page {
		seen[entry.ItemID] = true
	}
	for round := 0; round < 20 && more; round++ {
		cursor, page, more, err = store.SyncModelRoutes("u1", nil, cursor)
		if err != nil {
			t.Fatalf("page %d: %v", round+2, err)
		}
		for _, entry := range page {
			seen[entry.ItemID] = true
		}
	}
	if len(seen) != 500 {
		t.Fatalf("paging lost rows: saw %d distinct of 500", len(seen))
	}
}

// TestSyncModelRoutesRevIsPerItem 钉住上面那条性质的依据本身：同一批写入的
// 条目拿到的是**各不相同**的 rev。
func TestSyncModelRoutesRevIsPerItem(t *testing.T) {
	store := syncTestStore(t)
	batch := []ModelRouteSyncItem{item("a", 1, false), item("b", 2, false), item("c", 3, false)}
	if _, _, _, err := store.SyncModelRoutes("u1", batch, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_, rows, _, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	revs := map[int64]bool{}
	for _, row := range rows {
		if revs[row.Rev] {
			t.Fatalf("rev must be allocated per item, saw a duplicate: %+v", rows)
		}
		revs[row.Rev] = true
	}
	if len(revs) != 3 {
		t.Fatalf("expected 3 distinct revs, got %d", len(revs))
	}
}

// TestPurgeModelRouteSync 清空账本与游标。
func TestPurgeModelRouteSync(t *testing.T) {
	store := syncTestStore(t)
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 100, false)}, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	removed, err := store.PurgeModelRouteSync("u1")
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}
	live, tombstones, rev, err := store.ModelRouteSyncStats("u1")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if live != 0 || tombstones != 0 || rev != 0 {
		t.Fatalf("purge should reset everything, got live=%d tombstones=%d rev=%d", live, tombstones, rev)
	}
}

// TestSyncModelRoutesPayloadStoredAsText：payload 列是 TEXT，存进去的必须还是
// TEXT。Payload 的 Go 类型是 json.RawMessage（底层 []byte），直接把它绑给驱动
// 会当 BLOB 写入——而 SQLite 的 TEXT 亲和性**不会**把 BLOB 转回 TEXT，于是新行
// 与存量行的存储类型就此分家（`payload = ?` 之类的比较、外部工具导出都会开始
// 出怪事）。写入处那个显式的 string(...) 转换就是为了这条。
func TestSyncModelRoutesPayloadStoredAsText(t *testing.T) {
	store := syncTestStore(t)
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{item("r1", 100, false)}, 0); err != nil {
		t.Fatalf("sync: %v", err)
	}
	var kind string
	if err := store.db.QueryRow(`SELECT typeof(payload) FROM model_route_sync WHERE user_id = 'u1'`).Scan(&kind); err != nil {
		t.Fatalf("typeof: %v", err)
	}
	if kind != "text" {
		t.Fatalf("payload 必须以 TEXT 落库，实际存储类型是 %q", kind)
	}
}

// TestSyncModelRoutesPayloadRoundTripsAsObject：存进去什么对象，拉出来还是同一个
// 对象——不多一层引号，也不少内容。回传方向的线格式全靠这一条。
func TestSyncModelRoutesPayloadRoundTripsAsObject(t *testing.T) {
	store := syncTestStore(t)
	payload := json.RawMessage(`{"id":"r1","apiKey":"sk-x","models":[{"id":"m"}]}`)
	in := ModelRouteSyncItem{Kind: "route", ItemID: "r1", SourceMachine: "local", SyncSeq: 1, Payload: payload}
	if _, _, _, err := store.SyncModelRoutes("u1", []ModelRouteSyncItem{in}, 0); err != nil {
		t.Fatalf("sync: %v", err)
	}
	_, out, _, err := store.SyncModelRoutes("u1", nil, 0)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("want 1 item, got %d", len(out))
	}
	if string(out[0].Payload) != string(payload) {
		t.Fatalf("payload 必须原样往返：\n发出 %s\n收回 %s", payload, out[0].Payload)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out[0].Payload, &decoded); err != nil {
		t.Fatalf("拉回来的 payload 必须能直接解成对象（客户端 MergeSynced 依赖这一点）：%v", err)
	}
}

// TestSyncModelRoutesRejectsNonObjectPayload：非对象载荷不准落库。它是回传方向
// 的最后一道闸——writeJSON 先 WriteHeader 再 Encode，一个非法 RawMessage 会让
// 响应体截断成半截 JSON，一条坏行足以毁掉该用户的整条同步链。
func TestSyncModelRoutesRejectsNonObjectPayload(t *testing.T) {
	store := syncTestStore(t)
	bad := []ModelRouteSyncItem{
		{Kind: "route", ItemID: "a", SyncSeq: 1, Payload: json.RawMessage(`"just a string"`)},
		{Kind: "route", ItemID: "b", SyncSeq: 1, Payload: json.RawMessage(`{"broken":`)},
		{Kind: "route", ItemID: "c", SyncSeq: 1, Payload: nil},
	}
	if _, _, _, err := store.SyncModelRoutes("u1", bad, 0); err != nil {
		t.Fatalf("坏行应当被丢弃而不是让整次同步报错：%v", err)
	}
	live, tombs, _, err := store.ModelRouteSyncStats("u1")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if live != 0 || tombs != 0 {
		t.Fatalf("非对象载荷一条都不该落库，live=%d tombstones=%d", live, tombs)
	}
}

// TestSyncModelRoutesSkippedRowsDoNotBreakPaging：读路径丢掉坏行时，分页判据必须
// 仍然看**扫过的行数**。拿「回传的行数」去比上限的话，一页里只要丢掉一行就会把
// more 误判成 false，游标一步跨到底，后面的条目永远拉不到。
func TestSyncModelRoutesSkippedRowsDoNotBreakPaging(t *testing.T) {
	store := syncTestStore(t)
	total := modelRouteSyncMaxItems * 2
	var items []ModelRouteSyncItem
	for i := 0; i < total; i++ {
		items = append(items, item(fmt.Sprintf("r%04d", i), int64(1000+i), false))
	}
	if _, _, _, err := store.SyncModelRoutes("u1", items, 0); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// 直接改库，模拟「存量坏行」（正常写入口不可能产生它）。第一页里放一条。
	if _, err := store.db.Exec(
		`UPDATE model_route_sync SET payload = 'not json' WHERE user_id = 'u1' AND item_id = 'r0005'`,
	); err != nil {
		t.Fatalf("corrupt row: %v", err)
	}

	seen := map[string]bool{}
	cursor := int64(0)
	for round := 0; round < 20; round++ {
		next, page, more, err := store.SyncModelRoutes("u1", nil, cursor)
		if err != nil {
			t.Fatalf("page %d: %v", round, err)
		}
		for _, got := range page {
			seen[got.ItemID] = true
		}
		cursor = next
		if !more {
			break
		}
	}
	if len(seen) != total-1 {
		t.Fatalf("除了那条坏行，其余条目一条都不能丢：拿到 %d，期望 %d", len(seen), total-1)
	}
	if seen["r0005"] {
		t.Fatalf("坏行不该被回传（它会把响应体毁掉）")
	}
}
