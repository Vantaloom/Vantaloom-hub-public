package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwitchPortableRelease(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HUB_RELEASES_DIR", root)
	t.Setenv("HUB_INSTALL_PS1_PATH", "")
	t.Setenv("HUB_INSTALL_SH_PATH", "")
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	name := seedNames["windows-amd64"]
	for _, tag := range []string{"v1.0.0", "v1.0.1"} {
		if err := os.Mkdir(filepath.Join(root, tag), 0755); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(tag, name), tag)
		write("stable", tag+"\n")
		v, err := stableVersion()
		if err != nil || "v"+v != tag {
			t.Fatal(v, err)
		}
		info := withLocalSeeds(downloadsInfo{Seeds: map[string]*downloadAsset{"linux-amd64": {Tag: "old"}}}, v)
		if info.Version != v || len(info.Seeds) != 1 || info.Windows == nil || info.Windows.Tag != tag {
			t.Fatal(info)
		}
		for _, script := range [][]byte{embeddedInstallSH, embeddedInstallPS1} {
			recorder := httptest.NewRecorder()
			(&Server{}).serveInstaller(recorder, httptest.NewRequest("GET", "/", nil), script, "")
			if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), v) {
				t.Fatal("wrong installer version", tag)
			}
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /releases/{version}/{asset}", servePortableRelease)
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest("GET", "/releases/"+path, nil))
		return recorder
	}
	if get("v1.0.0/"+name).Body.String() != "v1.0.0" {
		t.Fatal("old component unavailable")
	}
	digest := "seed-win32-x64-1.0.1.tgz.sha256"
	write("v1.0.1/"+digest, "new")
	write("v1.0.0/"+digest, "wrong")
	if get("v1.0.1/"+digest).Code != 200 || get("v1.0.0/"+digest).Code != 404 || get("v1.0.1/release.json").Code != 404 {
		t.Fatal("release allowlist")
	}
	write("stable", "off")
	recorder := httptest.NewRecorder()
	(&Server{}).serveInstaller(recorder, httptest.NewRequest("GET", "/", nil), embeddedInstallSH, "")
	if recorder.Code != 503 {
		t.Fatal("installer enabled while off")
	}
	write("stable", "../other")
	if _, err := stableVersion(); err == nil {
		t.Fatal("accepted invalid pointer")
	}
}
