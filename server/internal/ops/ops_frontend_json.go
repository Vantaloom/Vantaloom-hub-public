package ops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) serveOpsFrontend() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cleanPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+r.URL.Path)), "/")
		if cleanPath == "" || cleanPath == "." {
			s.serveInjectedIndex(w)
			return
		}
		for _, seg := range strings.Split(cleanPath, "/") {
			if strings.HasPrefix(seg, ".") {
				http.NotFound(w, r)
				return
			}
		}

		// 1. 优先读磁盘 webRoot
		if s.opts.WebRoot != "" {
			diskTarget := filepath.Join(s.opts.WebRoot, filepath.FromSlash(cleanPath))
			if st, err := os.Stat(diskTarget); err == nil && !st.IsDir() {
				if strings.EqualFold(filepath.Base(diskTarget), "index.html") {
					s.serveInjectedIndex(w)
					return
				}
				http.ServeFile(w, r, diskTarget)
				return
			}
		}

		// 2. 回退内置静态资源 FS
		if s.opts.EmbeddedWeb != nil {
			if f, err := s.opts.EmbeddedWeb.Open(cleanPath); err == nil {
				defer f.Close()
				if st, serr := f.Stat(); serr == nil && !st.IsDir() {
					if strings.EqualFold(filepath.Base(cleanPath), "index.html") {
						s.serveInjectedIndex(w)
						return
					}
					if rs, ok := f.(io.ReadSeeker); ok {
						http.ServeContent(w, r, st.Name(), st.ModTime(), rs)
						return
					}
					data, _ := io.ReadAll(f)
					http.ServeContent(w, r, st.Name(), st.ModTime(), bytes.NewReader(data))
					return
				}
			}
		}

		if strings.Contains(filepath.Base(cleanPath), ".") {
			http.NotFound(w, r)
			return
		}
		s.serveInjectedIndex(w)
	}
}

func (s *Server) serveInjectedIndex(w http.ResponseWriter) {
	var raw []byte
	if s.opts.WebRoot != "" {
		raw, _ = os.ReadFile(filepath.Join(s.opts.WebRoot, "index.html"))
	}
	if len(raw) == 0 && s.opts.EmbeddedWeb != nil {
		if f, err := s.opts.EmbeddedWeb.Open("index.html"); err == nil {
			raw, _ = io.ReadAll(f)
			_ = f.Close()
		}
	}
	if len(raw) == 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<!doctype html><html><head><meta charset=\"utf-8\"><title>Vantaloom Hub Ops</title>" + opsModeScriptTag + "</head><body><p>Vantaloom Hub Ops API running on 127.0.0.1</p></body></html>"))
		return
	}
	htmlStr := string(raw)
	if idx := strings.Index(htmlStr, "</head>"); idx >= 0 {
		htmlStr = htmlStr[:idx] + opsModeScriptTag + htmlStr[idx:]
	} else {
		htmlStr = opsModeScriptTag + htmlStr
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(htmlStr))
}

func writeOpsJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		log.Printf("[ops] encode error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("{\"error\":\"encode failed\"}\n"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

func decodeOpsJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err != nil {
		return err
	}
	if len(body) >= 256<<10 {
		return fmt.Errorf("request body too large")
	}
	if strings.TrimSpace(string(body)) == "" {
		return nil
	}
	return json.Unmarshal(body, v)
}
