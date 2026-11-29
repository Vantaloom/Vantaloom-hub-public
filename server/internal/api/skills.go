package api

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Official skills (read-only source for the local app's skills.NewHubSource).
//
// Skill content lives on the hub box in a plain directory (default ~/hub/skills,
// configurable via the -skills flag / HUB_SKILLS_DIR env in main.go). Each skill
// is a sub-directory containing a SKILL.md file with CC-compatible YAML
// frontmatter:
//
//	skills/
//	  official-readme/
//	    SKILL.md
//
// The local hub source contract (apps/api internal/skills) is:
//   - List  = GET /api/skills        → JSON [{name, description, version}]
//   - Fetch = GET /api/skills/{name} → raw SKILL.md bytes (text/markdown)
//
// This source is strictly read-only: there are no write/delete routes and no
// auth is required (official skills are public catalog content).

// skillListItem is one entry in the GET /api/skills JSON array. The shape mirrors
// the local app's RemoteSkill contract: {name, description, version}.
type skillListItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
}

// handleListSkills enumerates official skills under the hub skills dir. It scans
// each immediate sub-directory for a SKILL.md, parses its frontmatter, and
// returns name/description/version. Missing/unreadable dir → empty array.
func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	out := make([]skillListItem, 0)

	entries, err := os.ReadDir(s.skillsDir)
	if err != nil {
		// No skills dir (or unreadable) → behave as an empty catalog rather than
		// erroring, so the local app's List just returns nothing.
		writeJSON(w, http.StatusOK, out)
		return
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		mdPath := filepath.Join(s.skillsDir, name, "SKILL.md")
		data, rerr := os.ReadFile(mdPath)
		if rerr != nil {
			continue // a sub-dir without SKILL.md is not a skill
		}
		fm := parseFrontmatter(data)
		// Frontmatter name wins; fall back to the directory name.
		skillName := fm["name"]
		if skillName == "" {
			skillName = name
		}
		out = append(out, skillListItem{
			Name:        skillName,
			Description: fm["description"],
			Version:     fm["version"],
		})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, http.StatusOK, out)
}

// handleGetSkill returns the raw SKILL.md text for one official skill. The {name}
// path value is matched against both the directory name and the frontmatter
// `name`. Served as text/markdown so the local app's Fetch gets raw bytes.
func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" || !safeSkillName(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid skill name"})
		return
	}

	// Fast path: directory named exactly {name}.
	mdPath := filepath.Join(s.skillsDir, name, "SKILL.md")
	data, err := os.ReadFile(mdPath)
	if err != nil {
		// Slow path: a skill whose frontmatter name differs from its dir name.
		if found, fdata, ok := s.findSkillByFrontmatterName(name); ok {
			data, mdPath = fdata, found
		} else {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "skill not found"})
			return
		}
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// findSkillByFrontmatterName scans the skills dir for a SKILL.md whose
// frontmatter `name` equals the requested name.
func (s *Server) findSkillByFrontmatterName(name string) (path string, data []byte, ok bool) {
	entries, err := os.ReadDir(s.skillsDir)
	if err != nil {
		return "", nil, false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		mdPath := filepath.Join(s.skillsDir, e.Name(), "SKILL.md")
		d, rerr := os.ReadFile(mdPath)
		if rerr != nil {
			continue
		}
		if parseFrontmatter(d)["name"] == name {
			return mdPath, d, true
		}
	}
	return "", nil, false
}

// safeSkillName rejects path-traversal and separators so a malicious {name}
// cannot escape the skills dir. Skill names are kebab-case identifiers.
func safeSkillName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return false
	}
	return true
}

// parseFrontmatter is a tiny zero-dependency YAML-frontmatter reader. It only
// extracts top-level scalar `key: value` pairs from the leading `---`…`---`
// block — enough for name/description/version. Anything fancier (nested maps,
// multiline scalars) is ignored, which is fine for the listing index. Values
// may be optionally wrapped in matching single or double quotes.
func parseFrontmatter(data []byte) map[string]string {
	out := map[string]string{}
	text := string(data)
	// Tolerate a leading UTF-8 BOM / whitespace before the opening fence.
	text = strings.TrimPrefix(text, "\ufeff")
	trimmed := strings.TrimLeft(text, " \t\r\n")
	if !strings.HasPrefix(trimmed, "---") {
		return out
	}
	// Work on the original (pre-TrimLeft) lines but locate the first fence.
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	// Find opening fence.
	start := -1
	for i, ln := range lines {
		if strings.TrimSpace(ln) == "---" {
			start = i
			break
		}
		if strings.TrimSpace(ln) != "" {
			// Non-empty, non-fence line before any fence → no frontmatter.
			return out
		}
	}
	if start < 0 {
		return out
	}

	for i := start + 1; i < len(lines); i++ {
		ln := lines[i]
		if strings.TrimSpace(ln) == "---" {
			break // closing fence
		}
		idx := strings.Index(ln, ":")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(ln[:idx])
		val := strings.TrimSpace(ln[idx+1:])
		if key == "" {
			continue
		}
		// Strip a trailing inline comment only when the value is unquoted.
		val = stripFrontmatterValue(val)
		out[strings.ToLower(key)] = val
	}
	return out
}

// stripFrontmatterValue unquotes a scalar value. Quoted values are returned
// verbatim (minus the quotes); unquoted values have a trailing ` #comment`
// stripped.
func stripFrontmatterValue(val string) string {
	if len(val) >= 2 {
		if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
			return val[1 : len(val)-1]
		}
	}
	if i := strings.Index(val, " #"); i >= 0 {
		val = strings.TrimSpace(val[:i])
	}
	return val
}
