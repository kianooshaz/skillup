package manager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
	"github.com/kianooshaz/skillup/internal/source"
)

// FoundSkill is a remote skill search hit from skills.sh.
type FoundSkill struct {
	Name        string
	Slug        string
	Description string
	Source      string
	Installs    int
}

var searchClient = &http.Client{Timeout: 15 * time.Second}

func searchAPIBase() string {
	if v := strings.TrimSpace(os.Getenv("SKILLS_API_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://skills.sh"
}

// SearchSkills queries the skills.sh search API.
func SearchSkills(ctx context.Context, query, owner string) ([]FoundSkill, error) {
	params := url.Values{"q": {query}}
	if owner != "" {
		params.Set("owner", owner)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchAPIBase()+"/api/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "skillup")
	resp, err := searchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("search API returned HTTP %d", resp.StatusCode)
	}
	var data struct {
		Skills []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Installs    int    `json:"installs"`
			Source      string `json:"source"`
			Description string `json:"description"`
		} `json:"skills"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&data); err != nil {
		return nil, err
	}
	out := make([]FoundSkill, 0, len(data.Skills))
	for _, s := range data.Skills {
		out = append(out, FoundSkill{
			Name:        agent.SanitizeMetadata(s.Name),
			Slug:        agent.SanitizeMetadata(s.ID),
			Description: agent.SanitizeMetadata(s.Description),
			Source:      agent.SanitizeMetadata(s.Source),
			Installs:    s.Installs,
		})
	}
	return out, nil
}

// Use fetches a skill source and returns its SKILL.md content without installing.
func Use(ctx context.Context, input, cwd string) (string, string, error) {
	fetched, err := ParseAndFetchSkillName(ctx, input, cwd)
	if err != nil {
		return "", "", err
	}
	defer fetched.Cleanup()
	if len(fetched.Skills) == 0 {
		return "", "", errors.New("no skill found")
	}
	var chosen source.FetchedSkill
	if len(fetched.Skills) == 1 {
		chosen = fetched.Skills[0]
	} else if fetched.Source.SkillName != "" {
		for _, s := range fetched.Skills {
			if strings.EqualFold(s.Name, fetched.Source.SkillName) {
				chosen = s
				break
			}
		}
	} else {
		return "", "", errors.New("multiple skills found; specify one as package@skill")
	}
	if chosen.Dir == "" {
		return "", "", errors.New("skill not found")
	}
	return chosen.Name, chosen.RawContent, nil
}

// InitSkill creates a new skill template under cwd.
func InitSkill(name, cwd string) (string, error) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	hasName := strings.TrimSpace(name) != ""
	skillName := name
	if !hasName {
		skillName = filepath.Base(cwd)
	}
	skillDir := cwd
	if hasName {
		skillDir = filepath.Join(cwd, name)
	}
	skillFile := filepath.Join(skillDir, "SKILL.md")
	if _, err := os.Stat(skillFile); err == nil {
		return "", fmt.Errorf("skill already exists at %s", skillFile)
	}
	if hasName {
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			return "", err
		}
	}
	fm := struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}{Name: skillName, Description: "A brief description of what this skill does"}
	var fmBuf bytes.Buffer
	enc := yaml.NewEncoder(&fmBuf)
	enc.SetIndent(2)
	if err := enc.Encode(fm); err != nil {
		return "", err
	}
	_ = enc.Close()
	content := fmt.Sprintf("---\n%s---\n\n# %s\n\nInstructions for the agent to follow when this skill is activated.\n\n## When to use\n\nDescribe when this skill should be used.\n\n## Instructions\n\n1. First step\n2. Second step\n3. Additional steps as needed\n", fmBuf.String(), skillName)
	if err := os.WriteFile(skillFile, []byte(content), 0o644); err != nil {
		return "", err
	}
	return skillFile, nil
}

// SyncOptions configures syncing skills shipped by node_modules packages.
type SyncOptions struct {
	Global bool
	Cwd    string
	Agents []agent.AgentType
	Copy   bool
}

// SyncResult reports an installed skill from node_modules.
type SyncResult struct {
	Name string
	Err  error
}

// Sync scans node_modules and package.json "skills" entries, installing shipped skills.
func Sync(ctx context.Context, opts SyncOptions) []SyncResult {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	nodeModules := filepath.Join(cwd, "node_modules")
	type skillEntry struct {
		name string
		dir  string
	}
	var entries []skillEntry
	seen := map[string]bool{}
	scanPkg := func(pkgDir string) {
		for _, rel := range []string{"skills", filepath.Join("dist", "skills")} {
			base := filepath.Join(pkgDir, rel)
			sub, err := os.ReadDir(base)
			if err != nil {
				continue
			}
			for _, e := range sub {
				if !e.IsDir() {
					continue
				}
				dir := filepath.Join(base, e.Name())
				if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
					continue
				}
				name := agent.SanitizeName(e.Name())
				if seen[name] {
					continue
				}
				seen[name] = true
				entries = append(entries, skillEntry{name: name, dir: dir})
			}
		}
	}
	scanAllNodeModules := func() {
		if top, err := os.ReadDir(nodeModules); err == nil {
			for _, e := range top {
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
					continue
				}
				if strings.HasPrefix(e.Name(), "@") {
					scoped := filepath.Join(nodeModules, e.Name())
					if subs, err := os.ReadDir(scoped); err == nil {
						for _, se := range subs {
							if se.IsDir() {
								scanPkg(filepath.Join(scoped, se.Name()))
							}
						}
					}
					continue
				}
				scanPkg(filepath.Join(nodeModules, e.Name()))
			}
		}
	}
	scanAllNodeModules()

	// Parse package.json "skills" field entries.
	type pkgSkillsDoc struct {
		Skills []json.RawMessage `json:"skills"`
	}
	var remoteSources []struct {
		source string
		ref    string
		skills []string
	}
	if raw, err := os.ReadFile(filepath.Join(cwd, "package.json")); err == nil {
		var doc pkgSkillsDoc
		if json.Unmarshal(raw, &doc) == nil {
			for _, item := range doc.Skills {
				var str string
				if json.Unmarshal(item, &str) == nil {
					if strings.HasPrefix(str, "npm:") {
						pkg := strings.TrimPrefix(str, "npm:")
						scanPkg(filepath.Join(nodeModules, filepath.FromSlash(pkg)))
					} else {
						remoteSources = append(remoteSources, struct {
							source string
							ref    string
							skills []string
						}{source: str})
					}
					continue
				}
				var obj struct {
					Source string   `json:"source"`
					Ref    string   `json:"ref"`
					Skills []string `json:"skills"`
				}
				if json.Unmarshal(item, &obj) == nil && obj.Source != "" {
					if strings.HasPrefix(obj.Source, "npm:") {
						pkg := strings.TrimPrefix(obj.Source, "npm:")
						scanPkg(filepath.Join(nodeModules, filepath.FromSlash(pkg)))
					} else {
						remoteSources = append(remoteSources, struct {
							source string
							ref    string
							skills []string
						}{source: obj.Source, ref: obj.Ref, skills: obj.Skills})
					}
				}
			}
		}
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	var results []SyncResult
	for _, en := range entries {
		fs := source.FetchedSkill{Name: en.name, Dir: en.dir}
		parsed, _ := ParseSkillDirForSync(en.dir)
		fs.Description = parsed
		fetched := &source.FetchedSource{
			Source: source.ParsedSource{Type: source.TypeLocal, LocalPath: en.dir, Raw: en.dir},
			Skills: []source.FetchedSkill{fs},
		}
		res := InstallFetched(ctx, fetched, InstallOptions{
			Global: opts.Global,
			Cwd:    cwd,
			Agents: opts.Agents,
			Copy:   opts.Copy,
		})
		if len(res) > 0 {
			results = append(results, SyncResult{Name: en.name, Err: res[0].Err})
		} else {
			results = append(results, SyncResult{Name: en.name})
		}
	}
	for _, rs := range remoteSources {
		parsed, err := source.ParseSource(rs.source, cwd)
		if err != nil {
			results = append(results, SyncResult{Name: rs.source, Err: err})
			continue
		}
		if rs.ref != "" {
			parsed.Ref = rs.ref
		}
		fetched, err := source.Fetch(ctx, parsed, true)
		if err != nil {
			results = append(results, SyncResult{Name: rs.source, Err: err})
			continue
		}
		res := InstallFetched(ctx, fetched, InstallOptions{
			Global:     opts.Global,
			Cwd:        cwd,
			Agents:     opts.Agents,
			Copy:       opts.Copy,
			SkillNames: rs.skills,
		})
		fetched.Cleanup()
		if len(res) == 0 {
			results = append(results, SyncResult{Name: rs.source})
		}
		for _, r := range res {
			results = append(results, SyncResult{Name: r.Name, Err: r.Err})
		}
	}
	if len(results) == 0 {
		return []SyncResult{{Err: errors.New("no skills found in node_modules or package.json")}}
	}
	return results
}

// ParseSkillDirForSync returns a short description for a skill directory.
func ParseSkillDirForSync(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return "", err
	}
	content := agent.StripTerminalEscapes(string(raw))
	// Use a minimal parse to avoid importing extra logic here.
	if idx := strings.Index(content, "description:"); idx >= 0 {
		rest := content[idx+len("description:"):]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[:nl]
		}
		return strings.Trim(strings.TrimSpace(rest), `"'`), nil
	}
	return "", nil
}

// ConfigGet returns the canonical directory configuration values.
func ConfigGet() (project, global string, err error) {
	cfg, err := lock.LoadConfig()
	if err != nil {
		return "", "", err
	}
	return cfg.CanonicalDir.Project, cfg.CanonicalDir.Global, nil
}

// ConfigSet updates one canonical directory setting.
func ConfigSet(key, value string) error {
	return lock.SetConfigKey(key, value)
}

var (
	popularAnchorRe = regexp.MustCompile(`href="(/[^"?#]+)"`)
)

var popularReservedPrefixes = map[string]bool{
	"_next": true, "agents": true, "docs": true, "api": true, "about": true,
	"brand": true, "rocket": true, "sponsor": true, "skills": true,
	"submit": true, "trending": true, "login": true, "privacy": true, "terms": true,
}

func parseCompactCount(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	mult := 1.0
	last := raw[len(raw)-1]
	switch last {
	case 'K':
		mult = 1_000
		raw = raw[:len(raw)-1]
	case 'M':
		mult = 1_000_000
		raw = raw[:len(raw)-1]
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0
	}
	return int(f * mult)
}

// PopularSkills fetches the most-installed skills listed on the skills.sh homepage.
func PopularSkills(ctx context.Context) ([]FoundSkill, error) {
	base := searchAPIBase()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "skillup")
	resp, err := searchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("skills.sh returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	html := string(body)
	locs := popularAnchorRe.FindAllStringSubmatchIndex(html, -1)
	var out []FoundSkill
	seen := map[string]bool{}
	for i, loc := range locs {
		path := html[loc[2]:loc[3]]
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) < 3 {
			continue
		}
		first := strings.ToLower(parts[0])
		if strings.HasPrefix(first, "_") || popularReservedPrefixes[first] {
			continue
		}
		slug := strings.Trim(path, "/")
		if seen[slug] {
			continue
		}
		seen[slug] = true
		nextStart := len(html)
		if i+1 < len(locs) {
			nextStart = locs[i+1][0]
		}
		window := html[loc[1]:min(nextStart, loc[1]+6000)]
		// Drop a trailing partial tag (the next anchor's opening tag is cut at href).
		if idx := strings.LastIndex(window, "<"); idx >= 0 && !strings.Contains(window[idx:], ">") {
			window = window[:idx]
		}
		// Strip SVG markup first so path coordinates are not mistaken for counts,
		// then read the row's visible text and take its installs badge.
		window = regexp.MustCompile(`(?s)<svg.*?</svg>`).ReplaceAllString(window, " ")
		window = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(window, " ")
		window = strings.Join(strings.Fields(window), " ")
		installs := 0
		if fields := strings.Fields(window); len(fields) > 0 {
			last := fields[len(fields)-1]
			if v := parseCompactCount(last); v > 0 {
				installs = v
			}
		}
		name := agent.SanitizeMetadata(parts[len(parts)-1])
		source := strings.Join(parts[:len(parts)-1], "/")
		out = append(out, FoundSkill{
			Name:     name,
			Slug:     agent.SanitizeMetadata(slug),
			Source:   agent.SanitizeMetadata(source),
			Installs: installs,
		})
		if len(out) >= 20 {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no popular skills found on skills.sh")
	}
	return out, nil
}

// PopularSource is an aggregated source repository from the popular skills list.
type PopularSource struct {
	Source   string
	Skills   int
	Installs int
}

// PopularSources aggregates the popular skills on skills.sh by source repository.
func PopularSources(ctx context.Context) ([]PopularSource, error) {
	skills, err := PopularSkills(ctx)
	if err != nil {
		return nil, err
	}
	bySource := map[string]*PopularSource{}
	for _, s := range skills {
		ps, ok := bySource[s.Source]
		if !ok {
			ps = &PopularSource{Source: s.Source}
			bySource[s.Source] = ps
		}
		ps.Skills++
		ps.Installs += s.Installs
	}
	out := make([]PopularSource, 0, len(bySource))
	for _, ps := range bySource {
		out = append(out, *ps)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Installs != out[j].Installs {
			return out[i].Installs > out[j].Installs
		}
		if out[i].Skills != out[j].Skills {
			return out[i].Skills > out[j].Skills
		}
		return out[i].Source < out[j].Source
	})
	return out, nil
}
