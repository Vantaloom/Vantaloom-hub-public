package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const portableVersion = "1.0.0"

var seedNames = map[string]string{
	"windows-amd64": "vantaloom-seed-windows-amd64.zip",
	"windows-arm64": "vantaloom-seed-windows-arm64.zip",
	"darwin-amd64":  "vantaloom-seed-darwin-amd64.tar.gz",
	"darwin-arm64":  "vantaloom-seed-darwin-arm64.tar.gz",
	"linux-amd64":   "vantaloom-seed-linux-amd64.tar.gz",
	"linux-arm64":   "vantaloom-seed-linux-arm64.tar.gz",
}

var npmDigest = regexp.MustCompile(`^seed-(win32|linux|darwin)-(x64|arm64)-([0-9.]+)[.]tgz[.]sha256$`)
var releaseVersion = regexp.MustCompile(`^v[1-9][0-9]*\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

var componentName = regexp.MustCompile(`^(windows|linux|darwin)-(amd64|arm64)-(vtl|vantaloom-[a-z0-9_-]+)(\.exe)?$`)

// A single atomic rename switches the download list and both installers.
// Existing installations keep fetching components from their versioned URLs.
func stableVersion() (string, error) {
	root := strings.TrimSpace(os.Getenv("HUB_RELEASES_DIR"))
	if root == "" {
		return portableVersion, nil
	}
	raw, err := os.ReadFile(filepath.Join(root, "stable"))
	if errors.Is(err, os.ErrNotExist) {
		// Old single-version servers had no stable pointer.
		return portableVersion, nil
	}
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(raw))
	if value == "off" {
		return "", nil
	}
	if !releaseVersion.MatchString(value) {
		return "", errors.New("invalid desktop release pointer")
	}
	return value[1:], nil
}

func releaseFile(tag, name string) string {
	root := strings.TrimSpace(os.Getenv("HUB_RELEASES_DIR"))
	if root == "" || !releaseVersion.MatchString(tag) {
		return ""
	}
	return filepath.Join(root, tag, name)
}

func servePortableRelease(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("asset")
	tag := r.PathValue("version")
	asset := strings.TrimSuffix(name, ".sha256")
	digest := npmDigest.FindStringSubmatch(name)
	allowed := componentName.MatchString(asset) || (digest != nil && "v"+digest[3] == tag)
	for _, seed := range seedNames {
		if asset == seed {
			allowed = true
			break
		}
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	path := releaseFile(tag, name)
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, path)
}

func withLocalSeeds(info downloadsInfo, version string) downloadsInfo {
	if strings.TrimSpace(os.Getenv("HUB_RELEASES_DIR")) == "" {
		return info
	}
	seeds := make(map[string]*downloadAsset)
	info.Version = ""
	tag := "v" + version
	for platform, name := range seedNames {
		st, err := os.Lstat(releaseFile(tag, name))
		if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			continue
		}
		info.Version = version
		url := "/releases/" + tag + "/" + name
		seeds[platform] = &downloadAsset{Name: name, URL: url, Page: url, Size: st.Size(), Tag: tag}
	}
	info.Seeds = seeds
	info.Windows, info.MacOS = seeds["windows-amd64"], seeds["darwin-arm64"]
	return info
}
