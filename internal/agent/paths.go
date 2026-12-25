package agent

import (
	"os"
	"path/filepath"

	"github.com/kianooshaz/skillup/internal/lock"
)

// GetAgentBaseDir returns the directory an agent reads skills from.
func GetAgentBaseDir(agentType AgentType, global bool, cwd string, eveSubagent string) string {
	if agentType == AgentUniversal {
		return lock.GetCanonicalSkillsDir(global, cwd)
	}
	if global {
		if ReadsCanonicalGlobally(agentType) {
			return lock.GetCanonicalSkillsDir(true, cwd)
		}
	} else if IsUniversalAgent(agentType) {
		return lock.GetCanonicalSkillsDir(false, cwd)
	}
	if agentType == "eve" && eveSubagent != "" {
		return GetEveSubagentSkillsDir(eveSubagent, cwd)
	}
	cfg, ok := Agents[agentType]
	if !ok {
		return ""
	}
	if global {
		if cfg.GlobalSkillsDir == "" {
			home, _ := os.UserHomeDir()
			return filepath.Join(home, cfg.SkillsDir)
		}
		return lock.ResolvePath(cfg.GlobalSkillsDir, cwd)
	}
	return filepath.Join(cwd, cfg.SkillsDir)
}

// GetInstallPath returns the agent-specific install path for a skill name.
func GetInstallPath(skillName string, agentType AgentType, global bool, cwd string) string {
	return filepath.Join(GetAgentBaseDir(agentType, global, cwd, ""), SanitizeName(skillName))
}

// IsUniversalAgent reports whether the agent reads .agents/skills in projects.
func IsUniversalAgentType(t AgentType) bool {
	return IsUniversalAgent(t)
}
