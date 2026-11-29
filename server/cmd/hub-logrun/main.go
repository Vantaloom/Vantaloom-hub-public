// hub-logrun bounds child stdout/stderr without restarting production services.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

const maxLogBytes = 10 << 20

type rotating struct {
	mu   sync.Mutex
	path string
	f    *os.File
	n    int64
}

func (w *rotating) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, fmt.Errorf("log unavailable")
	}
	if w.n+int64(len(p)) > maxLogBytes {
		if err := w.f.Close(); err != nil {
			return 0, err
		}
		w.f = nil
		if err := os.Remove(w.path + ".5"); err != nil && !os.IsNotExist(err) {
			return 0, err
		}
		for i := 4; i >= 1; i-- {
			if err := os.Rename(fmt.Sprintf("%s.%d", w.path, i), fmt.Sprintf("%s.%d", w.path, i+1)); err != nil && !os.IsNotExist(err) {
				return 0, err
			}
		}
		if err := os.Rename(w.path, w.path+".1"); err != nil {
			return 0, err
		}
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return 0, err
		}
		w.f = f
		w.n = 0
	}
	n, err := w.f.Write(p)
	w.n += int64(n)
	return n, err
}

func main() {
	program := flag.String("exe", "", "Executable")
	dir := flag.String("dir", "", "Working directory")
	logfile := flag.String("log", "", "Log file")
	flag.Parse()
	if *program == "" || *logfile == "" {
		fmt.Fprintln(os.Stderr, "-exe and -log required")
		os.Exit(2)
	}
	if err := os.MkdirAll(filepath.Dir(*logfile), 0700); err != nil {
		panic(err)
	}
	f, err := os.OpenFile(*logfile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	st, err := f.Stat()
	if err != nil {
		panic(err)
	}
	w := &rotating{path: *logfile, f: f, n: st.Size()}
	cmd := exec.Command(*program, flag.Args()...)
	cmd.Dir = *dir
	cmd.Stdout = w
	cmd.Stderr = w
	err = cmd.Run()
	if w.f != nil {
		w.f.Close()
	}
	if err != nil {
		if x, ok := err.(*exec.ExitError); ok {
			os.Exit(x.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
