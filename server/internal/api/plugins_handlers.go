package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"archive/zip"
)

func normalizePlatforms(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range in {
		p = strings.ToLower(strings.TrimSpace(p))
		switch p {
		case "windows", "darwin", "linux":
		default:
			continue
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func declaredKeys(block map[string]json.RawMessage) []string {
	if len(block) == 0 {
		return nil
	}
	keys := make([]string, 0, len(block))
	for k, v := range block {
		switch strings.TrimSpace(string(v)) {
		case "false", "null", "":
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return nil
	}
	return keys
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readVtlxEntries(path string) (manifest []byte, market []byte, err error) {
	manifest, err = readVtlxManifest(path)
	if err != nil {
		return nil, nil, err
	}
	market, _ = readVtlxRootFile(path, "market.json")
	return manifest, market, nil
}

func readVtlxRootFile(path, file string) ([]byte, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != file {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		raw, err := io.ReadAll(io.LimitReader(rc, maxManifestBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(raw)) > maxManifestBytes {
			return nil, errors.New(file + " 超过大小上限")
		}
		return raw, nil
	}
	return nil, nil
}

func readVtlxManifest(path string) ([]byte, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, errors.New("不是合法的 .vtlx（zip 打不开）: " + err.Error())
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "plugin.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, errors.New("plugin.json 无法读取: " + err.Error())
		}
		defer rc.Close()
		raw, err := io.ReadAll(io.LimitReader(rc, maxManifestBytes+1))
		if err != nil {
			return nil, errors.New("plugin.json 无法读取: " + err.Error())
		}
		if int64(len(raw)) > maxManifestBytes {
			return nil, errors.New("plugin.json 超过大小上限")
		}
		return raw, nil
	}
	return nil, errors.New("包里没有根部 plugin.json")
}

func publicBaseURL(r *http.Request) string {
	if r.TLS == nil && (strings.HasPrefix(r.Host, "127.0.0.1") || strings.HasPrefix(r.Host, "localhost")) {
		return "http://" + r.Host
	}
	return "https://" + r.Host
}

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	items := s.buildPluginCatalog(publicBaseURL(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"count":          len(items),
		"registrySource": "https://github.com/Vantaloom/Vantaloom-plugins",
		"plugins":        items,
		"install":        "在 Vantaloom 1.0「设置 / 插件 / 插件市场」默认已启用 Vantaloom-plugins 官方开源索引源，一键点击即可按当前系统平台校验 SHA-256 并安装。",
	})
}

func (s *Server) handleGetPluginByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少插件 id"})
		return
	}
	for _, item := range s.buildPluginCatalog(publicBaseURL(r)) {
		if item.ID == id {
			writeJSON(w, http.StatusOK, item)
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "官方市场里没有这个插件"})
}

func (s *Server) handleGetPlugin(w http.ResponseWriter, r *http.Request) {
	s.servePackage(w, r, s.pluginsDir)
}

func (s *Server) handleListPluginExamples(w http.ResponseWriter, r *http.Request) {
	items := s.buildCatalogFrom(s.examplesDir(), publicBaseURL(r)+"/api/plugin-examples/")
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(items),
		"plugins": items,
		"install": "这些是供插件开发者参考的 GPL-3.0 示例包。",
	})
}

func (s *Server) handleGetPluginExample(w http.ResponseWriter, r *http.Request) {
	s.servePackage(w, r, s.examplesDir())
}

func (s *Server) servePackage(w http.ResponseWriter, r *http.Request, dir string) {
	name := r.PathValue("file")
	if !isVtlxName(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "插件包名非法（应形如 <id>.vtlx）"})
		return
	}
	if strings.TrimSpace(dir) == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "插件包不存在"})
		return
	}
	path := filepath.Join(dir, name)
	f, err := os.Open(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "插件包不存在"})
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "插件包不存在"})
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if item := s.pluginItemIn(dir, name, info); item.SHA256 != "" {
		w.Header().Set("ETag", `"sha256-`+item.SHA256+`"`)
	}
	http.ServeContent(w, r, name, info.ModTime(), f)
}
