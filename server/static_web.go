package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vantaloom/hub/internal/api"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/ops"
	"github.com/vantaloom/hub/internal/store"
	"github.com/vantaloom/hub/internal/webembed"
)

func splitListenHostPort(addr string) (string, int) {
	raw := strings.TrimSpace(addr)
	if raw == "" {
		return ops.DefaultPublicHost, ops.DefaultPublicPort
	}
	if h, pStr, err := net.SplitHostPort(raw); err == nil {
		p, perr := strconv.Atoi(pStr)
		if perr == nil && p > 0 && p <= 65535 {
			if strings.TrimSpace(h) == "" {
				return ops.DefaultPublicHost, p
			}
			return strings.TrimSpace(h), p
		}
	}
	return ops.DefaultPublicHost, ops.DefaultPublicPort
}

func resolveLegacyOpsPort() int {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("HUB_OPS_PORT")))
	switch raw {
	case "":
		return ops.DefaultOpsPort
	case "0", "off", "false", "none", "disable", "disabled":
		return 0
	default:
		if p, err := strconv.Atoi(raw); err == nil && p > 0 && p <= 65535 {
			return p
		}
		return ops.DefaultOpsPort
	}
}

func resolveLegacyLogFilePath(dataDir string) string {
	if envLog := strings.TrimSpace(os.Getenv("HUB_LOG_FILE")); envLog != "" {
		return envLog
	}
	if dataDir == "" {
		return ""
	}
	parentLog := filepath.Join(filepath.Dir(dataDir), "logs", "hub.log")
	if _, err := os.Stat(parentLog); err == nil {
		return parentLog
	}
	return filepath.Join(dataDir, "logs", "hub.log")
}

// newTopMux routes API paths and 1.0.0 one-line bootstrap scripts to apiSrv before SPA static fallback.
func newTopMux(apiSrv http.Handler, webRoot string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/api/", apiSrv)
	mux.Handle("/v1/", apiSrv)
	mux.Handle("/install.ps1", apiSrv)
	mux.Handle("/install.sh", apiSrv)
	mux.Handle("/releases/", apiSrv)
	mux.HandleFunc("/", staticWebHandler(webRoot))
	return mux
}

func registrationConfigFromEnv() api.RegistrationConfig {
	cfg := api.RegistrationConfig{VerifyEmail: true}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("HUB_REGISTER_EMAIL_VERIFY"))) {
	case "off", "0", "false", "no":
		cfg.VerifyEmail = false
	}
	if v := strings.TrimSpace(os.Getenv("HUB_MAIL_DAILY_LIMIT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.DailyMailLimit = n
		} else {
			log.Printf("  Register: ignoring invalid HUB_MAIL_DAILY_LIMIT=%q", v)
		}
	}
	mcfg, err := mailer.FromEnv()
	switch {
	case errors.Is(err, mailer.ErrNotConfigured):
		log.Printf("  Mailer:   not configured (HUB_SMTP_HOST empty)")
	case err != nil:
		log.Printf("  Mailer:   MISCONFIGURED, mail disabled: %v", err)
	default:
		sender, err := mailer.NewSMTPSender(mcfg)
		if err != nil {
			log.Printf("  Mailer:   MISCONFIGURED, mail disabled: %v", err)
		} else {
			cfg.Mailer = sender
			log.Printf("  Mailer:   %s", mcfg.Describe())
		}
	}
	return cfg
}

func runGC(ctx context.Context, st *store.Store) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := st.DeleteExpiredTempKeys(); err != nil {
				log.Printf("[gc] delete expired temp keys: %v", err)
			} else if n > 0 {
				log.Printf("[gc] removed %d expired temp keys", n)
			}
			cutoff := time.Now().Add(-usageRetention)
			if n, err := st.DeleteUsageRecordsOlderThan(cutoff); err != nil {
				log.Printf("[gc] delete old usage records: %v", err)
			} else if n > 0 {
				log.Printf("[gc] removed %d usage records older than %s", n, cutoff.Format(time.RFC3339))
			}
		}
	}
}

func incrementPort(addr string) string {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return addr
	}
	port, err := strconv.Atoi(addr[i+1:])
	if err != nil {
		return addr
	}
	port++
	if port > 65535 {
		port = 1
	}
	return addr[:i+1] + strconv.Itoa(port)
}

func staticWebHandler(webRoot string) http.HandlerFunc {
	embedded := webembed.FS()
	hasDisk := webRoot != "" && fileExists(filepath.Join(webRoot, "index.html"))
	var fileServer http.Handler
	if webRoot != "" {
		fileServer = http.FileServer(http.Dir(webRoot))
	}

	serveEmbeddedFile := func(w http.ResponseWriter, r *http.Request, slashPath string) bool {
		if embedded == nil {
			return false
		}
		f, err := embedded.Open(slashPath)
		if err != nil {
			return false
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			return false
		}
		if strings.HasSuffix(strings.ToLower(st.Name()), ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		} else if strings.HasPrefix(slashPath, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		if rs, ok := f.(io.ReadSeeker); ok {
			http.ServeContent(w, r, st.Name(), st.ModTime(), rs)
			return true
		}
		data, err := io.ReadAll(f)
		if err != nil {
			return false
		}
		http.ServeContent(w, r, st.Name(), st.ModTime(), bytes.NewReader(data))
		return true
	}

	serveHTMLFile := func(w http.ResponseWriter, r *http.Request, path string) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, path)
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if hasDisk {
				serveHTMLFile(w, r, filepath.Join(webRoot, "index.html"))
				return
			}
			if serveEmbeddedFile(w, r, "index.html") {
				return
			}
			http.NotFound(w, r)
			return
		}

		cleanPath := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if cleanPath == "." || strings.HasPrefix(cleanPath, "..") {
			http.NotFound(w, r)
			return
		}

		for _, seg := range strings.Split(cleanPath, string(filepath.Separator)) {
			if strings.HasPrefix(seg, ".") {
				http.NotFound(w, r)
				return
			}
		}

		if webRoot != "" && fileServer != nil {
			target := filepath.Join(webRoot, filepath.FromSlash(cleanPath))
			info, err := os.Stat(target)

			if err == nil && !info.IsDir() {
				slashClean := filepath.ToSlash(cleanPath)
				if strings.HasSuffix(strings.ToLower(slashClean), ".html") {
					w.Header().Set("Cache-Control", "no-cache")
				} else if strings.HasPrefix(slashClean, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}

			if err == nil && info.IsDir() {
				indexPath := filepath.Join(target, "index.html")
				if _, indexErr := os.Stat(indexPath); indexErr == nil {
					serveHTMLFile(w, r, indexPath)
					return
				}
			}

			htmlPath := target + ".html"
			if _, htmlErr := os.Stat(htmlPath); htmlErr == nil {
				serveHTMLFile(w, r, htmlPath)
				return
			}

			if hasDisk {
				if hasFileExtension(r.URL.Path) {
					http.NotFound(w, r)
					return
				}
				parentDir := filepath.Dir(target)
				dynamicPage := filepath.Join(parentDir, "_.html")
				if fileExists(dynamicPage) {
					serveHTMLFile(w, r, dynamicPage)
					return
				}
				serveHTMLFile(w, r, filepath.Join(webRoot, "index.html"))
				return
			}
		}

		slashPath := filepath.ToSlash(cleanPath)
		if serveEmbeddedFile(w, r, slashPath) {
			return
		}
		if hasFileExtension(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if serveEmbeddedFile(w, r, "index.html") {
			return
		}
		http.NotFound(w, r)
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasFileExtension(urlPath string) bool {
	lastSegment := urlPath
	if i := strings.LastIndex(urlPath, "/"); i >= 0 {
		lastSegment = urlPath[i+1:]
	}
	return strings.Contains(lastSegment, ".")
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/v1/") {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
		next.ServeHTTP(w, r)
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
