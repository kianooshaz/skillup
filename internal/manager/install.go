// Package manager implements skill installation, removal, updates and discovery actions.
package manager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
	"github.com/kianooshaz/skillup/internal/skill"
	"github.com/kianooshaz/skillup/internal/source"
)

// InstallOptions configures installing skills from a fetched source.
type InstallOptions struct {
	Global     bool
	Cwd        string
	Agents     []agent.AgentType
	SkillNames []string // empty means all skills in the source
	Copy       bool
	Rename     string
}

// InstallResult reports the outcome of installing one skill.
type InstallResult struct {
	Name        string
	Source      string
	Agents      []agent.AgentType
	InstallMode string
	Err         error
}

// FetchSource parses and fetches a source string.
func FetchSource(ctx context.Context, input string, cwd string, fullDepth bool) (*source.FetchedSource, error) {
	parsed, err := source.ParseSource(input, cwd)
	if err != nil {
		return nil, err
	}
	return source.Fetch(ctx, parsed, fullDepth)
}

// ParseAndFetchSkillName is a helper for the "use" action: a package@skill
// input selects a single skill from the source.
func ParseAndFetchSkillName(ctx context.Context, input, cwd string) (*source.FetchedSource, error) {
	base := input
	skillName := ""
	if idx := strings.LastIndex(input, "@"); idx > 0 {
		suffix := input[idx+1:]
		if !strings.HasPrefix(input, "git@") || idx > 0 && !strings.Contains(suffix, "/") {
			if !isVersionPin(suffix) {
				base = input[:idx]
				skillName = suffix
			}
		}
	}
	parsed, err := source.ParseSource(base, cwd)
	if err != nil {
		return nil, err
	}
	if skillName != "" {
		parsed.SkillName = skillName
	}
	return source.Fetch(ctx, parsed, false)
}

func isVersionPin(s string) bool {
	if len(s) == 40 {
		allHex := true
		for _, c := range s {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				allHex = false
				break
			}
		}
		if allHex {
			return true
		}
	}
	if len(s) > 1 && s[0] == 'v' {
		s = s[1:]
	}
	parts := strings.Split(s, ".")
	return len(parts) >= 2 && allDigits(parts[0]) && allDigits(parts[1])
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// InstallFetched installs selected skills from a fetched source.
func InstallFetched(ctx context.Context, fetched *source.FetchedSource, opts InstallOptions) []InstallResult {
	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if fetched == nil {
		return []InstallResult{{Err: errors.New("nothing to install")}}
	}
	targetAgents := opts.Agents
	if len(targetAgents) == 0 {
		targetAgents = agent.DetectInstalledAgents(cwd)
		if len(targetAgents) == 0 {
			targetAgents = []agent.AgentType{agent.AgentUniversal}
		}
	}

	selected := selectFetchedSkills(fetched.Skills, opts.SkillNames)
	if len(selected) == 0 {
		return []InstallResult{{Err: errors.New("no matching skills in source")}}
	}

	var results []InstallResult
	for i, fs := range selected {
		name := fs.Name
		if opts.Rename != "" && len(selected) == 1 {
			name = agent.SanitizeName(opts.Rename)
		}
		res := installOne(fetched, fs, name, opts, cwd, targetAgents)
		results = append(results, res)
		_ = i
	}
	return results
}

func selectFetchedSkills(all []source.FetchedSkill, names []string) []source.FetchedSkill {
	if len(names) == 0 {
		return all
	}
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[strings.ToLower(agent.SanitizeName(n))] = true
		wanted[strings.ToLower(n)] = true
	}
	var out []source.FetchedSkill
	for _, s := range all {
		if wanted[strings.ToLower(s.Name)] || wanted[strings.ToLower(agent.SanitizeName(filepath.Base(s.Dir)))] {
			out = append(out, s)
		}
	}
	return out
}

func installOne(fetched *source.FetchedSource, fs source.FetchedSkill, name string, opts InstallOptions, cwd string, targetAgents []agent.AgentType) InstallResult {
	res := InstallResult{Name: name, Source: sourceLabel(fetched.Source)}
	global := opts.Global
	canonicalBase := lock.GetCanonicalSkillsDir(global, cwd)
	canonicalTarget := filepath.Join(canonicalBase, name)
	if err := os.MkdirAll(canonicalBase, 0o755); err != nil {
		res.Err = err
		return res
	}
	// Make canonical directory writable and remove any stale entry.
	if info, err := os.Lstat(canonicalTarget); err == nil {
		if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			_ = os.RemoveAll(canonicalTarget)
		} else {
			_ = os.Remove(canonicalTarget)
		}
	}
	if err := copyTree(fs.Dir, canonicalTarget); err != nil {
		res.Err = fmt.Errorf("copy skill files: %w", err)
		return res
	}

	mode := "symlink"
	if opts.Copy {
		mode = "copy"
	}
	linked := []agent.AgentType{}
	for _, a := range targetAgents {
		if a == "" {
			continue
		}
		if _, ok := agent.Agents[a]; !ok {
			continue
		}
		base := agent.GetAgentBaseDir(a, global, cwd, "")
		if base == "" {
			continue
		}
		if filepath.Clean(base) == filepath.Clean(canonicalBase) {
			linked = append(linked, a)
			continue
		}
		linkPath := filepath.Join(base, name)
		if err := os.MkdirAll(base, 0o755); err != nil {
			res.Err = err
			return res
		}
		removePath(linkPath)
		if mode == "copy" {
			if err := copyTree(canonicalTarget, linkPath); err != nil {
				res.Err = fmt.Errorf("copy to %s: %w", a, err)
				return res
			}
		} else {
			if err := createSymlink(canonicalTarget, linkPath); err != nil {
				// Fall back to copying if symlinks are unavailable.
				if cerr := copyTree(canonicalTarget, linkPath); cerr != nil {
					res.Err = fmt.Errorf("link to %s: %w", a, err)
					return res
				}
			}
		}
		linked = append(linked, a)
	}
	res.Agents = linked
	res.InstallMode = mode

	hash, err := lock.ComputeSkillFolderHash(canonicalTarget)
	if err != nil {
		res.Err = fmt.Errorf("hash skill: %w", err)
		return res
	}
	if global {
		entry := lock.SkillLockEntry{
			Source:          res.Source,
			SourceType:      fetched.Source.Type,
			SourceUrl:       fetched.Source.URL,
			Ref:             fetched.Ref,
			Commit:          fetched.Commit,
			SkillPath:       fs.RelPath,
			SkillName:       fs.Name,
			SkillFolderHash: hash,
			InstallMode:     mode,
			SourceBaseUrl:   fetched.Source.URL,
			WellKnownDigest: fetched.Digest,
		}
		if err := lock.AddSkillToLock(name, entry); err != nil {
			res.Err = fmt.Errorf("update global lock: %w", err)
			return res
		}
	} else {
		entry := lock.LocalSkillLockEntry{
			Source:          res.Source,
			SourceUrl:       fetched.Source.URL,
			Ref:             fetched.Ref,
			Commit:          fetched.Commit,
			SourceType:      fetched.Source.Type,
			SkillPath:       fs.RelPath,
			ComputedHash:    hash,
			SkillName:       fs.Name,
			InstallMode:     mode,
			WellKnownDigest: fetched.Digest,
		}
		if err := lock.AddSkillToLocalLock(name, entry, cwd); err != nil {
			res.Err = fmt.Errorf("update skills-lock.json: %w", err)
			return res
		}
	}
	return res
}

func sourceLabel(src source.ParsedSource) string {
	switch src.Type {
	case source.TypeLocal:
		return src.LocalPath
	case source.TypeGitHub, source.TypeGitLab:
		if u, err := url.Parse(src.URL); err == nil {
			path := strings.Trim(u.Path, "/")
			path = strings.TrimSuffix(path, ".git")
			if len(path) > 0 {
				return path
			}
		}
		return src.URL
	default:
		if src.Raw != "" {
			return src.Raw
		}
		return src.URL
	}
}

func removePath(path string) {
	info, err := os.Lstat(path)
	if err != nil {
		return
	}
	if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		_ = os.RemoveAll(path)
		return
	}
	_ = os.Remove(path)
}

func createSymlink(target, linkPath string) error {
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		targetAbs = target
	}
	rel, err := filepath.Rel(filepath.Dir(linkPath), targetAbs)
	if err != nil {
		rel = targetAbs
	}
	return os.Symlink(rel, linkPath)
}

// copyTree copies a skill folder, excluding files/dirs ignored by skl and
// refusing symlinks that escape the source tree.
func copyTree(src, dst string) error {
	root, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	var walk func(dir, outDir string) error
	walk = func(dir, outDir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			srcPath := filepath.Join(dir, name)
			isDir := e.IsDir()
			if e.Type()&os.ModeSymlink != 0 {
				target, err := filepath.EvalSymlinks(srcPath)
				if err != nil {
					continue
				}
				targetAbs, _ := filepath.Abs(target)
				rel, err := filepath.Rel(root, targetAbs)
				if err != nil || strings.HasPrefix(rel, "..") {
					continue
				}
				st, err := os.Stat(target)
				if err != nil {
					continue
				}
				isDir = st.IsDir()
			}
			if lock.IsExcluded(name, isDir) {
				continue
			}
			dstPath := filepath.Join(outDir, name)
			if isDir {
				if err := os.MkdirAll(dstPath, 0o755); err != nil {
					return err
				}
				if err := walk(srcPath, dstPath); err != nil {
					return err
				}
				continue
			}
			if err := copyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// SaveSelectedAgents stores agent choices in the global lock's preferences.
func SaveSelectedAgents(names []string) error {
	lockFile, err := lock.ReadSkillLock()
	if err != nil {
		return err
	}
	lockFile.LastSelectedAgents = names
	return lock.WriteSkillLock(lockFile)
}

// SkillContent reads the SKILL.md content of an installed skill.
func SkillContent(s InstalledSkillRef) string {
	dir := s.Path
	if s.CanonicalPath != "" {
		dir = s.CanonicalPath
	}
	parsed, err := skill.ParseSkillDir(dir)
	if err != nil {
		return ""
	}
	return parsed.RawContent
}

// InstalledSkillRef is a minimal reference used by SkillContent.
type InstalledSkillRef struct {
	Path          string
	CanonicalPath string
}

// TimeNow returns the current UTC timestamp formatted for lock entries.
func TimeNow() string {
	return time.Now().UTC().Format(lock.LockTimestampFormat)
}
