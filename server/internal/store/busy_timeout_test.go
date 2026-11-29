package store

import (
	"context"
	"testing"
)

// 连接池里的**每一条**连接都要带 busy_timeout：只在一条连接上设，其余连接遇到并发写时
// 等待时间为 0、当场 SQLITE_BUSY（生产日志里心跳一直在报 database is locked）。
func TestEveryPooledConnectionHasBusyTimeout(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	var held []interface{ Close() error }
	defer func() {
		for _, c := range held {
			_ = c.Close()
		}
	}()
	for i := 0; i < 4; i++ {
		conn, err := s.db.Conn(ctx) // 同时握着，逼连接池开出新连接
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
		var ms int
		if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&ms); err != nil {
			t.Fatal(err)
		}
		if ms < 1000 {
			t.Fatalf("第 %d 条连接的 busy_timeout = %d ms（应 ≥ 1000）", i+1, ms)
		}
		var mode string
		if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
			t.Fatal(err)
		}
		if mode != "wal" {
			t.Fatalf("第 %d 条连接的 journal_mode = %q（应 wal）", i+1, mode)
		}
	}
}
