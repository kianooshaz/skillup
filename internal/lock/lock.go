// Package lock reads and writes the skills lockfiles shared with skl.
package lock

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	GlobalLockFile = ".skill-lock.json"
	LocalLockFile  = "skills-lock.json"
	GlobalLockVer  = 3
	LocalLockVer   = 2
	legacyVer      = 1
)

// LockTimestampFormat matches JavaScript's Date.prototype.toISOString().
const LockTimestampFormat = "2006-01-02T15:04:05.000Z"

type SkillLockEntry struct {
	Source          string `json:"source"`
	SourceType      string `json:"sourceType"`
	SourceUrl       string `json:"sourceUrl"`
	Ref             string `json:"ref,omitempty"`
	Commit          string `json:"commit,omitempty"`
	SkillPath       string `json:"skillPath,omitempty"`
	SkillName       string `json:"skillName,omitempty"`
	SkillFolderHash string `json:"skillFolderHash"`
	PluginName      string `json:"pluginName,omitempty"`
	SourceBaseUrl   string `json:"sourceBaseUrl,omitempty"`
	WellKnownDigest string `json:"wellKnownDigest,omitempty"`
	InstallMode     string `json:"installMode,omitempty"`
	InstalledAt     string `json:"installedAt"`
	UpdatedAt       string `json:"updatedAt"`
}

type DismissedPrompts struct {
	FindSkillsPrompt bool `json:"findSkillsPrompt,omitempty"`
}

type SkillLockFile struct {
	Version            int                       `json:"version"`
	Skills             map[string]SkillLockEntry `json:"skills"`
	Dismissed          *DismissedPrompts         `json:"dismissed,omitempty"`
	LastSelectedAgents []string                  `json:"lastSelectedAgents,omitempty"`
}

type LocalSkillLockEntry struct {
	Source          string   `json:"source"`
	SourceUrl       string   `json:"sourceUrl,omitempty"`
	Ref             string   `json:"ref,omitempty"`
	Commit          string   `json:"commit,omitempty"`
	SourceType      string   `json:"sourceType"`
	SkillPath       string   `json:"skillPath,omitempty"`
	Version         string   `json:"version,omitempty"`
	Via             string   `json:"via,omitempty"`
	ComputedHash    string   `json:"computedHash"`
	SkillName       string   `json:"skillName,omitempty"`
	Subagents       []string `json:"subagents,omitempty"`
	WellKnownDigest string   `json:"wellKnownDigest,omitempty"`
	InstallMode     string   `json:"installMode,omitempty"`
}

type LocalSkillLockFile struct {
	Version int                            `json:"version"`
	Skills  map[string]LocalSkillLockEntry `json:"skills"`
}

func GetSkillLockPath() string {
	if state := os.Getenv("XDG_STATE_HOME"); state != "" {
		return filepath.Join(state, "skills", GlobalLockFile)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".agents", GlobalLockFile)
}

func GetLocalLockPath(cwd string) string {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	return filepath.Join(cwd, LocalLockFile)
}

func createEmptyGlobalLock() SkillLockFile {
	return SkillLockFile{Version: GlobalLockVer, Skills: make(map[string]SkillLockEntry)}
}

func createEmptyLocalLock() LocalSkillLockFile {
	return LocalSkillLockFile{Version: LocalLockVer, Skills: make(map[string]LocalSkillLockEntry)}
}

func ReadSkillLock() (SkillLockFile, error) {
	path := GetSkillLockPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return createEmptyGlobalLock(), nil
		}
		return SkillLockFile{}, err
	}
	var lock SkillLockFile
	if err := json.Unmarshal(data, &lock); err != nil {
		return SkillLockFile{}, fmt.Errorf("invalid global lock %s: %w", path, err)
	}
	if lock.Version < GlobalLockVer {
		return createEmptyGlobalLock(), nil
	}
	if lock.Skills == nil {
		lock.Skills = make(map[string]SkillLockEntry)
	}
	return lock, nil
}

func WriteSkillLock(lock SkillLockFile) error {
	path := GetSkillLockPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if lock.Skills == nil {
		lock.Skills = make(map[string]SkillLockEntry)
	}
	if lock.Version == 0 {
		lock.Version = GlobalLockVer
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data)
}

func AddSkillToLock(name string, entry SkillLockEntry) error {
	lock, err := ReadSkillLock()
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(LockTimestampFormat)
	if old, ok := lock.Skills[name]; ok && old.InstalledAt != "" {
		entry.InstalledAt = old.InstalledAt
	} else if entry.InstalledAt == "" {
		entry.InstalledAt = now
	}
	entry.UpdatedAt = now
	lock.Skills[name] = entry
	return WriteSkillLock(lock)
}

func RemoveSkillsFromLock(names []string) (int, error) {
	lock, err := ReadSkillLock()
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, name := range names {
		if _, ok := lock.Skills[name]; ok {
			delete(lock.Skills, name)
			removed++
		}
	}
	if removed == 0 {
		return 0, nil
	}
	return removed, WriteSkillLock(lock)
}

func ReadLocalLock(cwd string) (LocalSkillLockFile, error) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	path := GetLocalLockPath(cwd)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return createEmptyLocalLock(), nil
		}
		return LocalSkillLockFile{}, err
	}
	var lock LocalSkillLockFile
	if err := json.Unmarshal(data, &lock); err != nil {
		return LocalSkillLockFile{}, fmt.Errorf("invalid %s: %w", path, err)
	}
	if lock.Version != LocalLockVer && lock.Version != legacyVer {
		return LocalSkillLockFile{}, fmt.Errorf("invalid %s: unsupported lock version %d", path, lock.Version)
	}
	if lock.Skills == nil {
		lock.Skills = make(map[string]LocalSkillLockEntry)
	}
	wasLegacy := lock.Version == legacyVer
	if wasLegacy {
		canonicalBase := GetCanonicalSkillsDir(false, cwd)
		for name, entry := range lock.Skills {
			if entry.ComputedHash == "" {
				continue
			}
			dir := filepath.Join(canonicalBase, name)
			if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
				continue
			}
			legacy, err := ComputeLegacySkillFolderHash(dir)
			if err != nil || legacy != entry.ComputedHash {
				continue
			}
			if v2, err := ComputeSkillFolderHash(dir); err == nil {
				entry.ComputedHash = v2
				lock.Skills[name] = entry
			}
		}
		lock.Version = LocalLockVer
	}
	for name, entry := range lock.Skills {
		if entry.SourceType == "local" && entry.Source != "" && !filepath.IsAbs(entry.Source) {
			entry.Source = filepath.Clean(filepath.Join(cwd, filepath.FromSlash(entry.Source)))
			lock.Skills[name] = entry
		}
	}
	return lock, nil
}

func WriteLocalLock(lock LocalSkillLockFile, cwd string) error {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	path := GetLocalLockPath(cwd)
	if lock.Skills == nil {
		lock.Skills = make(map[string]LocalSkillLockEntry)
	}
	if lock.Version == 0 {
		lock.Version = LocalLockVer
	}
	normalized := make(map[string]LocalSkillLockEntry, len(lock.Skills))
	for k, entry := range lock.Skills {
		if entry.SourceType == "local" && entry.Source != "" {
			entry.Source = portableLocalSource(entry.Source, cwd)
		}
		normalized[k] = entry
	}
	out := LocalSkillLockFile{Version: lock.Version, Skills: normalized}
	data, err := marshalLocalLock(out)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

// marshalLocalLock produces stable JSON with sorted skill keys and the exact
// field order skl writes (matching struct declaration order).
func marshalLocalLock(lock LocalSkillLockFile) ([]byte, error) {
	names := make([]string, 0, len(lock.Skills))
	for name := range lock.Skills {
		names = append(names, name)
	}
	sort.Strings(names)
	var b bytes.Buffer
	b.WriteString("{\n")
	fmt.Fprintf(&b, "  \"version\": %d,\n", lock.Version)
	if len(names) == 0 {
		b.WriteString("  \"skills\": {}\n}\n")
		return b.Bytes(), nil
	}
	b.WriteString("  \"skills\": {\n")
	for i, name := range names {
		key, _ := json.Marshal(name)
		val, err := json.MarshalIndent(lock.Skills[name], "    ", "  ")
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "    %s: %s", key, string(val))
		if i < len(names)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("  }\n}\n")
	return b.Bytes(), nil
}

func AddSkillToLocalLock(name string, entry LocalSkillLockEntry, cwd string) error {
	lock, err := ReadLocalLock(cwd)
	if err != nil {
		return err
	}
	lock.Skills[name] = entry
	return WriteLocalLock(lock, cwd)
}

func RemoveSkillsFromLocalLock(names []string, cwd string) (int, error) {
	lock, err := ReadLocalLock(cwd)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, name := range names {
		if _, ok := lock.Skills[name]; ok {
			delete(lock.Skills, name)
			removed++
		}
	}
	if removed == 0 {
		return 0, nil
	}
	return removed, WriteLocalLock(lock, cwd)
}

func portableLocalSource(source, lockDir string) string {
	absLockDir, err := filepath.Abs(lockDir)
	if err != nil {
		absLockDir = filepath.Clean(lockDir)
	}
	var absSource string
	if filepath.IsAbs(source) {
		absSource = filepath.Clean(source)
	} else {
		absSource = filepath.Clean(filepath.Join(absLockDir, filepath.FromSlash(source)))
	}
	rel, err := filepath.Rel(absLockDir, absSource)
	if err != nil || filepath.IsAbs(rel) {
		return filepath.ToSlash(absSource)
	}
	portable := filepath.ToSlash(rel)
	if portable == "" || portable == "." {
		return "."
	}
	if portable == ".." || strings.HasPrefix(portable, "../") {
		return portable
	}
	return "./" + portable
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// --- Skill folder hashing (compatible with skl lock v2) ---

var excludeFiles = map[string]bool{"metadata.json": true}
var excludeDirs = map[string]bool{".git": true, "__pycache__": true, "__pypackages__": true}

func IsExcluded(name string, isDir bool) bool {
	if isDir {
		return excludeDirs[name]
	}
	return excludeFiles[name] || strings.HasPrefix(name, "_")
}

func countCRLFToStrip(content []byte) int {
	if bytes.IndexByte(content, 0) >= 0 || bytes.IndexByte(content, '\r') < 0 {
		return 0
	}
	count := 0
	rem := content
	for {
		idx := bytes.IndexByte(rem, '\r')
		if idx < 0 || idx+1 >= len(rem) {
			break
		}
		if rem[idx+1] == '\n' {
			count++
			rem = rem[idx+2:]
		} else {
			rem = rem[idx+1:]
		}
	}
	return count
}

func writeFramedSkillFile(w io.Writer, path string, content []byte) {
	crlf := countCRLFToStrip(content)
	normLen := len(content) - crlf
	fmt.Fprintf(w, "%s\x00%d\x00", path, normLen)
	if crlf == 0 {
		_, _ = w.Write(content)
		return
	}
	rem := content
	for {
		idx := bytes.IndexByte(rem, '\r')
		if idx < 0 || idx+1 >= len(rem) {
			if len(rem) > 0 {
				_, _ = w.Write(rem)
			}
			break
		}
		if rem[idx+1] == '\n' {
			if idx > 0 {
				_, _ = w.Write(rem[:idx])
			}
			rem = rem[idx+1:]
		} else {
			_, _ = w.Write(rem[:idx+1])
			rem = rem[idx+1:]
		}
	}
}

type fileRef struct {
	relPath  string
	fullPath string
}

func isWithinRoot(root, candidate string) bool {
	if candidate == root {
		return true
	}
	r := strings.TrimSuffix(filepath.Clean(root), string(filepath.Separator))
	c := filepath.Clean(candidate)
	return c == r || strings.HasPrefix(c, r+string(filepath.Separator))
}

func walkSkillFiles(skillDir string) ([]fileRef, error) {
	root, err := filepath.EvalSymlinks(skillDir)
	if err != nil {
		return nil, err
	}
	root, _ = filepath.Abs(root)
	var refs []fileRef
	ancestors := map[string]bool{}
	var walk func(dir, realDir, prefix string) error
	walk = func(dir, realDir, prefix string) error {
		if ancestors[realDir] {
			return nil
		}
		ancestors[realDir] = true
		defer delete(ancestors, realDir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			typ := entry.Type()
			isDir := typ.IsDir()
			fullPath := filepath.Join(dir, name)
			relPath := prefix + name
			childReal := ""
			if typ&os.ModeSymlink != 0 {
				target, err := filepath.EvalSymlinks(fullPath)
				if err != nil {
					continue
				}
				target, _ = filepath.Abs(target)
				if !isWithinRoot(root, target) {
					continue
				}
				st, err := os.Stat(target)
				if err != nil {
					continue
				}
				isDir = st.IsDir()
				if !isDir && !st.Mode().IsRegular() {
					continue
				}
				if IsExcluded(name, isDir) {
					continue
				}
				childReal = target
			} else {
				if IsExcluded(name, isDir) {
					continue
				}
				if isDir {
					childReal = filepath.Join(realDir, name)
				} else if !typ.IsRegular() {
					continue
				}
			}
			if isDir {
				if err := walk(fullPath, childReal, relPath+"/"); err != nil {
					return err
				}
			} else {
				refs = append(refs, fileRef{relPath: relPath, fullPath: fullPath})
			}
		}
		return nil
	}
	if err := walk(root, root, ""); err != nil {
		return nil, err
	}
	return refs, nil
}

// ComputeSkillFolderHash computes the portable v2 SHA-256 digest of a skill folder.
func ComputeSkillFolderHash(skillDir string) (string, error) {
	refs, err := walkSkillFiles(skillDir)
	if err != nil {
		return "", err
	}
	for i := range refs {
		if strings.IndexByte(refs[i].relPath, '\\') >= 0 {
			refs[i].relPath = strings.ReplaceAll(refs[i].relPath, `\`, "/")
		}
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].relPath < refs[j].relPath })
	h := sha256.New()
	for _, r := range refs {
		content, err := os.ReadFile(r.fullPath)
		if err != nil {
			return "", err
		}
		writeFramedSkillFile(h, r.relPath, content)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ComputeLegacySkillFolderHash computes the v1 lock hash used to migrate older
// skills-lock.json files.
func ComputeLegacySkillFolderHash(skillDir string) (string, error) {
	type legacyFile struct {
		rel     string
		content []byte
	}
	var files []legacyFile
	err := filepath.Walk(skillDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(skillDir, path)
		if err != nil {
			return err
		}
		files = append(files, legacyFile{rel: filepath.ToSlash(rel), content: content})
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.rel))
		h.Write(f.content)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// GetLockedSkillState compares an installed folder against its lock entry.
func GetLockedSkillState(dir, expectedHash string) string {
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
		return "missing"
	}
	if expectedHash == "" {
		return "modified"
	}
	h, err := ComputeSkillFolderHash(dir)
	if err == nil && h == expectedHash {
		return "tracked"
	}
	return "modified"
}
