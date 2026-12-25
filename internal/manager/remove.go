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
			removeCanonical := false
			for _, a := range opts.Agents {
				if _, ok := agent.Agents[a]; !ok {
					continue
				}
				base := agent.GetAgentBaseDir(a, global, cwd, "")
				if base == "" {
					continue
				}
				if filepath.Clean(base) == filepath.Clean(canonicalBase) {
					// Universal/read-canonical agents use the canonical copy directly.
					removeCanonical = true
					continue
				}
				removePath(filepath.Join(base, name))
			}
			if !removeCanonical {
				// Removing only specific agent links keeps the canonical copy and
				// lock entry intact.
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
