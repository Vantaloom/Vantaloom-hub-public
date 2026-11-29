package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRotationRetention(t *testing.T) {
	p := filepath.Join(t.TempDir(), "app.log")
	f, e := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	w := &rotating{path: p, f: f}
	chunk := bytes.Repeat([]byte("x"), 1<<20)
	for i := 0; i < 72; i++ {
		if _, e = w.Write(chunk); e != nil {
			t.Fatal(e)
		}
	}
	w.f.Close()
	files, e := filepath.Glob(p + "*")
	if e != nil {
		t.Fatal(e)
	}
	if len(files) != 6 {
		t.Fatalf("files=%d", len(files))
	}
	for _, path := range files {
		s, e := os.Stat(path)
		if e != nil {
			t.Fatal(e)
		}
		if s.Size() > maxLogBytes {
			t.Fatalf("unbounded log %s", path)
		}
	}
}
