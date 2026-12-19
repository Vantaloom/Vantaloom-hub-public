package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type openSourceRegistryJSON struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Publisher      string            `json:"publisher"`
	Official       bool              `json:"official"`
	License        string            `json:"license"`
	RepositoryURL  string            `json:"repositoryUrl"`
	ReleaseTag     string            `json:"releaseTag"`
	Category       string            `json:"category"`
	Summary        string            `json:"summary"`
	Description    string            `json:"description"`
	Version        string            `json:"version"`
	UpdatedAt      string            `json:"updatedAt"`
	SizeKB         int64             `json:"sizeKb"`
	Permissions    []string          `json:"permissions"`
	FrontendEntry  string            `json:"frontendEntry"`
	DownloadURL    string            `json:"downloadUrl"`
	PlatformAssets map[string]string `json:"platformAssets"`
	PlatformSHA256 map[string]string `json:"platformSha256"`
	SHA256         string            `json:"sha256"`
}

func normalizeMarketCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "expert", "agent", "acp":
		return categoryExpert
	case "panel", "view", "shell", "ui":
		return categoryView
	case "channel", "model", "provider":
		return categoryModelChannel
	case "canvas":
		return categoryCanvas
	case "tool", "tools", "mcp":
		return categoryTools
	default:
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return categoryOther
		}
		return trimmed
	}
}

func parseManifestKeyList(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		out := make([]string, 0, len(arr))
		for _, v := range arr {
			if s := strings.TrimSpace(v); s != "" {
				out = append(out, s)
			}
		}
		sort.Strings(out)
		return out
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err == nil {
		return declaredKeys(obj)
	}
	return nil
}

func dedupValidPlatformSiblings(items []pluginCatalogItem) []pluginCatalogItem {
	if len(items) <= 1 {
		return items
	}
	out := make([]pluginCatalogItem, 0, len(items))
	idxByID := make(map[string]int, len(items))
	for _, it := range items {
		if it.Error != "" || strings.TrimSpace(it.ID) == "" {
			out = append(out, it)
			continue
		}
		if prevIdx, exists := idxByID[it.ID]; exists {
			prev := &out[prevIdx]
			if strings.Contains(it.File, "windows") && !strings.Contains(prev.File, "windows") {
				*prev = it
			}
			continue
		}
		idxByID[it.ID] = len(out)
		out = append(out, it)
	}
	return out
}

func resolveRegistryOpenSourceDir() string {
	for _, cand := range []string{
		strings.TrimSpace(os.Getenv("HUB_PLUGINS_REGISTRY_DIR")),
		filepath.Join("..", "..", "Vantaloom-plugins", "catalog", "open-source"),
		filepath.Join("..", "Vantaloom-plugins", "catalog", "open-source"),
	} {
		if cand == "" {
			continue
		}
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand
		}
	}
	return ""
}

func (s *Server) loadOpenSourceRegistryCatalog() []pluginCatalogItem {
	dir := strings.TrimSpace(os.Getenv("HUB_PLUGINS_REGISTRY_DIR"))
	if dir == "" {
		pClean := filepath.ToSlash(strings.ToLower(s.pluginsDir))
		if strings.Contains(pClean, "/testplugin") || strings.Contains(pClean, "/tmp") || strings.Contains(pClean, "/temp/") || strings.Contains(pClean, "appdata/local/temp") {
			return nil
		}
		dir = resolveRegistryOpenSourceDir()
	}
	if dir == "" {
		return nil
	}
	channel := filepath.Join(dir, "catalog", "open-source")
	if st, err := os.Stat(channel); err == nil && st.IsDir() {
		dir = channel
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]pluginCatalogItem, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		if rErr != nil {
			continue
		}
		var doc openSourceRegistryJSON
		if json.Unmarshal(raw, &doc) != nil || strings.TrimSpace(doc.ID) == "" {
			continue
		}
		out = append(out, pluginCatalogItem{
			ID:             doc.ID,
			Name:           doc.Name,
			Version:        doc.Version,
			Description:    doc.Description,
			Summary:        doc.Summary,
			Author:         firstNonEmpty(doc.Publisher, "Vantaloom"),
			Official:       doc.Official,
			License:        doc.License,
			RepositoryURL:  doc.RepositoryURL,
			ReleaseTag:     doc.ReleaseTag,
			Homepage:       strings.TrimSuffix(doc.RepositoryURL, ".git"),
			Category:       normalizeMarketCategory(doc.Category),
			Platforms:      []string{"windows", "darwin", "linux"},
			File:           doc.ID + ".vtlx",
			InstallURL:     doc.DownloadURL,
			PlatformAssets: doc.PlatformAssets,
			PlatformSHA256: doc.PlatformSHA256,
			Bytes:          doc.SizeKB * 1024,
			SHA256:         doc.SHA256,
			Permissions:    doc.Permissions,
			FrontendEntry:  doc.FrontendEntry,
			UpdatedAt:      doc.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
