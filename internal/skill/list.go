package skill

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
)

// ListOptions controls installed skill discovery.
type ListOptions struct {
	Global      bool
	Cwd         string
	AgentFilter []agent.AgentType
}

type lockInfo struct {
	source      string
	sourceType  string
	sourceURL   string
	installMode string
	hash        string
}

func lockEntries(global bool, cwd string) (map[string]lockInfo, error) {
	out := map[string]lockInfo{}
	if global {
		l, err := lock.ReadSkillLock()
		if err != nil {
			return out, err
		}
		for name, e := range l.Skills {
			out[name] = lockInfo{e.Source, e.SourceType, e.SourceUrl, e.InstallMode, e.SkillFolderHash}
		}
		return out, nil
	}
	l, err := lock.ReadLocalLock(cwd)
	if err != nil {
		return out, err
	}
	for name, e := range l.Skills {
		out[name] = lockInfo{e.Source, e.SourceType, e.SourceUrl, e.InstallMode, e.ComputedHash}
	}
	return out, nil
}

func hasSkillMD(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil && !st.IsDir()
}

// ListInstalled discovers installed skills for a scope, merges lock metadata and
// reports which agents reference each skill.
func ListInstalled(opts ListOptions) ([]InstalledSkill, error) {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	global := opts.Global
	canonicalBase := lock.GetCanonicalSkillsDir(global, cwd)
	locks, lockErr := lockEntries(global, cwd)
	if lockErr != nil {
		locks = map[string]lockInfo{}
	}

	filter := map[agent.AgentType]bool{}
	for _, a := range opts.AgentFilter {
		filter[a] = true
	}
	matchesFilter := func(a agent.AgentType) bool {
		return len(filter) == 0 || filter[a]
	}

	detected := agent.DetectInstalledAgents(cwd)
	detectedSet := map[agent.AgentType]bool{}
	for _, a := range detected {
		detectedSet[a] = true
	}

	skills := map[string]*InstalledSkill{}
	addDir := func(dir, canonical string) {
		// dir is the skill directory itself (already containing SKILL.md).
		parsed, err := ParseSkillDir(dir)
		if err != nil {
			return
		}
		key := filepath.Base(dir)
		if canonical != "" {
			key = filepath.Base(canonical)
		}
		key = agent.SanitizeName(key)
		existing, ok := skills[key]
		if !ok {
			existing = &InstalledSkill{
				Name:          key,
				Description:   parsed.Description,
				Path:          dir,
				CanonicalPath: canonical,
				Scope:         scopeName(global),
			}
			skills[key] = existing
		}
		if existing.Description == "" {
			existing.Description = parsed.Description
		}
		if canonical != "" {
			existing.CanonicalPath = canonical
			existing.Path = canonical
		}
	}

	// Canonical directory.
	if entries, err := os.ReadDir(canonicalBase); err == nil {
		for _, e := range entries {
			dir := filepath.Join(canonicalBase, e.Name())
			if !hasSkillMD(dir) {
				continue
			}
			addDir(dir, dir)
		}
	}

	// Agent-specific directories (detected agents and any existing agent dir).
	agentsToScan := make([]agent.AgentType, 0, len(agent.AllAgentTypes))
	seenScan := map[agent.AgentType]bool{}
	for _, a := range agent.AllAgentTypes {
		if a == agent.AgentUniversal || !matchesFilter(a) {
			continue
		}
		cfg, ok := agent.Agents[a]
		if !ok {
			continue
		}
		if global && cfg.GlobalSkillsDir == "" {
			continue
		}
		if !detectedSet[a] && !matchesFilter(a) {
			continue
		}
		seenScan[a] = true
		agentsToScan = append(agentsToScan, a)
	}

	for _, a := range agentsToScan {
		base := agent.GetAgentBaseDir(a, global, cwd, "")
		if base == "" || filepath.Clean(base) == filepath.Clean(canonicalBase) {
			continue
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(base, e.Name())
			if !hasSkillMD(dir) {
				continue
			}
			canonical := ""
			if info, err := os.Lstat(dir); err == nil && info.Mode()&os.ModeSymlink != 0 {
				if target, err := filepath.EvalSymlinks(dir); err == nil {
					if filepath.Dir(target) == canonicalBase {
						canonical = filepath.Join(canonicalBase, filepath.Base(dir))
					}
				}
			}
			addDir(dir, canonical)
		}
	}

	// Merge skills that only exist in lockfile (missing).
	for name, entry := range locks {
		key := agent.SanitizeName(name)
		if _, ok := skills[key]; !ok {
			canonical := filepath.Join(canonicalBase, key)
			skills[key] = &InstalledSkill{
				Name:          key,
				CanonicalPath: canonical,
				Path:          canonical,
				Scope:         scopeName(global),
				Missing:       true,
				Source:        entry.source,
				SourceType:    entry.sourceType,
				SourceURL:     entry.sourceURL,
				InstallMode:   entry.installMode,
			}
			// Still fall through to attach lock fields below.
		}
	}

	// Determine agents for each discovered skill.
	detectedUniversal := func(a agent.AgentType) bool {
		return detectedSet[a]
	}
	for key, s := range skills {
		if s.Missing {
			// Missing canonical directory: it may still be linked correctly.
			if info, err := os.Stat(filepath.Join(canonicalBase, key)); err == nil && info.IsDir() && !hasSkillMD(filepath.Join(canonicalBase, key)) {
				// exists but lacks SKILL.md
			}
		}
		agentSet := map[agent.AgentType]bool{}
		for _, a := range agent.AllAgentTypes {
			if a == agent.AgentUniversal || !matchesFilter(a) {
				continue
			}
			cfg, ok := agent.Agents[a]
			if !ok {
				continue
			}
			if global && cfg.GlobalSkillsDir == "" {
				continue
			}
			base := agent.GetAgentBaseDir(a, global, cwd, "")
			if base == "" {
				continue
			}
			if filepath.Clean(base) == filepath.Clean(canonicalBase) {
				if detectedUniversal(a) && !s.Missing {
					agentSet[a] = true
				}
				continue
			}
			if _, err := os.Lstat(filepath.Join(base, key)); err == nil {
				agentSet[a] = true
			}
		}
		for a := range agentSet {
			s.Agents = append(s.Agents, a)
		}
		sort.Slice(s.Agents, func(i, j int) bool { return s.Agents[i] < s.Agents[j] })

		if entry, ok := locks[key]; ok {
			s.Locked = true
			s.Source = entry.source
			s.SourceType = entry.sourceType
			s.SourceURL = entry.sourceURL
			s.InstallMode = entry.installMode
			dir := s.CanonicalPath
			if dir == "" {
				dir = s.Path
			}
			state := lock.GetLockedSkillState(dir, entry.hash)
			switch state {
			case "missing":
				s.Missing = true
			case "modified":
				s.Modified = true
			}
		} else if !s.Missing {
			s.Untracked = true
		}
	}

	out := make([]InstalledSkill, 0, len(skills))
	for _, s := range skills {
		// If the canonical folder disappeared but the lock lists it, mark missing.
		if s.Locked && !s.Missing && s.CanonicalPath != "" {
			if !hasSkillMD(s.CanonicalPath) {
				s.Missing = true
				s.Modified = false
			}
		}
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func scopeName(global bool) string {
	if global {
		return "global"
	}
	return "project"
}
