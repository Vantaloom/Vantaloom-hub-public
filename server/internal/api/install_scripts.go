package api

import (
	"bytes"
	_ "embed"
	"net/http"
	"os"
	"regexp"
)

//go:embed installers/install.ps1
var embeddedInstallPS1 []byte

//go:embed installers/install.sh
var embeddedInstallSH []byte

// Only the operator may supply an installer origin. Never interpolate a request Host into shell code.
var desktopOrigin = regexp.MustCompile(`^https://[a-zA-Z0-9.-]+(:[0-9]{1,5})?$`)

func (s *Server) handleInstallPS1(w http.ResponseWriter, r *http.Request) {
	s.serveInstaller(w, r, embeddedInstallPS1, os.Getenv("HUB_INSTALL_PS1_PATH"))
}

func (s *Server) handleInstallSH(w http.ResponseWriter, r *http.Request) {
	s.serveInstaller(w, r, embeddedInstallSH, os.Getenv("HUB_INSTALL_SH_PATH"))
}

func (s *Server) serveInstaller(w http.ResponseWriter, r *http.Request, embedded []byte, custom string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	info, err := s.desktopDownloads(r)
	version := info.Version
	if err != nil || version == "" {
		http.Error(w, "desktop release unavailable", http.StatusServiceUnavailable)
		return
	}
	if custom != "" {
		raw, err := os.ReadFile(custom)
		if err != nil || len(raw) == 0 {
			http.Error(w, "custom installer unavailable", http.StatusServiceUnavailable)
			return
		}
		embedded = raw
	}
	if origin := os.Getenv("HUB_DESKTOP_ORIGIN"); origin != "" {
		if !desktopOrigin.MatchString(origin) {
			http.Error(w, "invalid desktop origin", http.StatusServiceUnavailable)
			return
		}
		embedded = bytes.ReplaceAll(embedded, []byte("https://github.com/Vantaloom/Vantaloom-releases/releases/download/"), []byte(origin+"/releases/"))
	}
	_, _ = w.Write(bytes.ReplaceAll(embedded, []byte(portableVersion), []byte(version)))
}
