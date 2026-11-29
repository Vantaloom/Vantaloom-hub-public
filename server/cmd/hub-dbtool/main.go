// hub-dbtool creates transactionally consistent online SQLite backups.
// Never copy hub.db alone while the Hub is running (WAL may hold newer data).
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"time"
)

func run() error {
	source := flag.String("source", "", "Existing SQLite database")
	dest := flag.String("dest", "", "New snapshot file; omit to verify source only")
	flag.Parse()
	if *source == "" {
		return fmt.Errorf("-source required")
	}
	info, err := os.Stat(*source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source is not regular")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := sql.Open("sqlite", filepath.ToSlash(*source))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA busy_timeout=10000"); err != nil {
		return err
	}
	target := db
	if *dest != "" {
		if _, err = os.Stat(*dest); !os.IsNotExist(err) {
			return fmt.Errorf("destination must not exist")
		}
		if _, err = db.ExecContext(ctx, "VACUUM INTO ?", filepath.ToSlash(*dest)); err != nil {
			os.Remove(*dest)
			return err
		}
		target, err = sql.Open("sqlite", filepath.ToSlash(*dest))
		if err != nil {
			return err
		}
		defer target.Close()
	}
	rows, err := target.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		var result string
		if err = rows.Scan(&result); err != nil {
			rows.Close()
			return err
		}
		if result != "ok" {
			rows.Close()
			return fmt.Errorf("integrity check failed: %s", result)
		}
		count++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("unexpected integrity result")
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"integrity": "ok", "snapshot": *dest, "verifiedAt": time.Now().UTC().Format(time.RFC3339)})
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
