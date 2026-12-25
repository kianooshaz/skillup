package manager

import (
	"os"
	"path/filepath"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
)

// RemoveOptions configures skill removal.
type RemoveOptions struct {
	Global bool
	Cwd    string
	// Agents, when non-empty, removes only these agent links and keeps the
	// canonical copy if other agents still reference it.
	Agents []agent.AgentType
}

// RemoveResult reports the outcome of removing one skill.
type RemoveResult struct {
	Name string
	Err  error
}

// Remove deletes installed skills, their agent links and lock entries.
func Remove(names []string, opts RemoveOptions) []RemoveResult {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	global := opts.Global
	canonicalBase := lock.GetCanonicalSkillsDir(global, cwd)
	var results []RemoveResult
	for _, rawName := range names {
		name := agent.SanitizeName(rawName)
		res := RemoveResult{Name: name}
		canonical := filepath.Join(canonicalBase, name)

		if len(opts.Agents) > 0 {
			for _, a := range opts.Agents {
				if _, ok := agent.Agents[a]; !ok {
					continue
				}
				base := agent.GetAgentBaseDir(a, global, cwd, "")
				if base == "" || filepath.Clean(base) == filepath.Clean(canonicalBase) {
					continue
				}
				removePath(filepath.Join(base, name))
			}
			// If no other agent still references the canonical copy, remove it.
			stillReferenced := false
			for _, a := range agent.AllAgentTypes {
				if a == agent.AgentUniversal {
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
				if base == "" || filepath.Clean(base) == filepath.Clean(canonicalBase) {
					continue
				}
				if _, err := os.Lstat(filepath.Join(base, name)); err == nil {
					stillReferenced = true
					break
				}
			}
			if stillReferenced {
				results = append(results, res)
				continue
			}
		} else {
			// Remove links from every configured agent directory.
			for _, a := range agent.AllAgentTypes {
				if a == agent.AgentUniversal {
					continue
				}
				base := agent.GetAgentBaseDir(a, global, cwd, "")
				if base == "" || filepath.Clean(base) == filepath.Clean(canonicalBase) {
					continue
				}
				removePath(filepath.Join(base, name))
			}
		}
		removePath(canonical)
		if global {
			if _, err := lock.RemoveSkillsFromLock([]string{name}); err != nil {
				res.Err = err
			}
		} else {
			if _, err := lock.RemoveSkillsFromLocalLock([]string{name}, cwd); err != nil {
				res.Err = err
			}
		}
		results = append(results, res)
	}
	return results
}
