// Package skill models Agent Skills and discovers installed skills.
package skill

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kianooshaz/skillup/internal/agent"
)

// Skill is a skill definition parsed from a SKILL.md file.
type Skill struct {
	Name        string
	Description string
	Path        string
	RawContent  string
}

// InstalledSkill is a skill discovered in a project or global scope.
type InstalledSkill struct {
	Name          string
	Description   string
	Path          string
	CanonicalPath string
	Scope         string // "project" or "global"
	Agents        []agent.AgentType
	Source        string
	SourceType    string
	SourceURL     string
	InstallMode   string
	Locked        bool
	Missing       bool
	Modified      bool
	Untracked     bool

	// Update check data filled in by the pipeline.
	UpdateAvailable bool
	LatestRef       string
	LatestHash      string
	UpdateError     string
	UpdateChecked   bool
}

// Status returns the display status of an installed skill.
func (s InstalledSkill) Status() string {
	switch {
	case s.Missing:
		return "missing"
	case s.Untracked:
		return "untracked"
	case s.Modified:
		return "modified"
	default:
		return "tracked"
	}
}

var frontmatterRe = regexp.MustCompile(`(?s)\A---\s*\n(.*?)\n---\s*(?:\n|$)`)

// ParseSkillDir reads a skill directory and parses its SKILL.md frontmatter.
func ParseSkillDir(dir string) (Skill, error) {
	path := filepath.Join(dir, "SKILL.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	content := agent.StripTerminalEscapes(string(raw))
	skill := Skill{
		Name:        agent.SanitizeName(filepath.Base(dir)),
		Description: "",
		Path:        dir,
		RawContent:  content,
	}
	if m := frontmatterRe.FindStringSubmatch(content); len(m) == 2 {
		var fm struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		if err := yaml.Unmarshal([]byte(m[1]), &fm); err == nil {
			if strings.TrimSpace(fm.Name) != "" {
				skill.Name = strings.TrimSpace(fm.Name)
			}
			if strings.TrimSpace(fm.Description) != "" {
				skill.Description = strings.TrimSpace(fm.Description)
			}
		}
	}
	if skill.Description == "" {
		skill.Description = firstParagraph(content)
	}
	return skill, nil
}

// ParseSkillFile parses a raw SKILL.md document.
func ParseSkillFile(raw string) Skill {
	content := agent.StripTerminalEscapes(raw)
	skill := Skill{RawContent: content}
	if m := frontmatterRe.FindStringSubmatch(content); len(m) == 2 {
		var fm struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		if err := yaml.Unmarshal([]byte(m[1]), &fm); err == nil {
			skill.Name = strings.TrimSpace(fm.Name)
			skill.Description = strings.TrimSpace(fm.Description)
		}
	}
	if skill.Description == "" {
		skill.Description = firstParagraph(content)
	}
	return skill
}

func firstParagraph(content string) string {
	body := content
	if m := frontmatterRe.FindStringIndex(content); m != nil {
		body = content[m[1]:]
	}
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return t
	}
	return ""
}

// ErrNotSkill is returned when a directory does not contain a SKILL.md.
var ErrNotSkill = errors.New("not a skill directory")
