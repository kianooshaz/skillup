package source

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/skill"
)

// FetchedSkill is one skill discovered in a fetched source.
type FetchedSkill struct {
	Name        string
	Description string
	Dir         string
	RelPath     string
	RawContent  string
}

// FetchedSource is a materialized source ready for installation.
type FetchedSource struct {
	Source  ParsedSource
	TempDir string
	Commit  string
	Ref     string
	Skills  []FetchedSkill
	Digest  string
	cleanup func()
}

// Cleanup removes temporary files created while fetching.
func (f *FetchedSource) Cleanup() {
	if f != nil && f.cleanup != nil {
		f.cleanup()
	}
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func isExcludedDir(name string) bool {
	switch name {
	case ".git", "node_modules", "__pycache__", ".venv", "venv", ".next", "dist", "build":
		return true
	}
	return false
}

// DiscoverSkills finds SKILL.md files under root.
func DiscoverSkills(root string, fullDepth bool) ([]FetchedSkill, error) {
	root = filepath.Clean(root)
	rootHas := hasSkillMD(root)
	var dirs []string
	if rootHas && !fullDepth {
		dirs = []string{root}
	} else {
		if rootHas {
			dirs = append(dirs, root)
		}
		var walk func(dir string, depth int)
		walk = func(dir string, depth int) {
			if depth > 6 {
				return
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				return
			}
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				name := e.Name()
				if isExcludedDir(name) {
					continue
				}
				child := filepath.Join(dir, name)
				if hasSkillMD(child) {
					dirs = append(dirs, child)
					if !fullDepth {
						continue
					}
				}
				walk(child, depth+1)
			}
		}
		walk(root, 0)
	}
	sort.Strings(dirs)
	seen := map[string]bool{}
	var out []FetchedSkill
	for _, dir := range dirs {
		parsed, err := skill.ParseSkillDir(dir)
		if err != nil {
			continue
		}
		name := parsed.Name
		if name == "" || name == "." {
			name = filepath.Base(dir)
		}
		name = agent.SanitizeName(name)
		if seen[name] {
			// Disambiguate duplicate skill names by directory path.
			base := agent.SanitizeName(filepath.Base(dir))
			name = base
			for seen[name] {
				name = name + "-skill"
			}
		}
		seen[name] = true
		rel, _ := filepath.Rel(root, dir)
		if rel == "." {
			rel = ""
		}
		out = append(out, FetchedSkill{
			Name:        name,
			Description: parsed.Description,
			Dir:         dir,
			RelPath:     filepath.ToSlash(rel),
			RawContent:  parsed.RawContent,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("no skills found in source")
	}
	return out, nil
}

func hasSkillMD(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil && !st.IsDir()
}

// Fetch materializes a ParsedSource and discovers its skills.
func Fetch(ctx context.Context, src ParsedSource, fullDepth bool) (*FetchedSource, error) {
	switch src.Type {
	case TypeLocal:
		if src.Subpath != "" {
			p := filepath.Join(src.LocalPath, filepath.FromSlash(src.Subpath))
			if _, err := os.Stat(p); err == nil {
				src.LocalPath = p
			}
		}
		skills, err := DiscoverSkills(src.LocalPath, fullDepth)
		if err != nil {
			return nil, err
		}
		return &FetchedSource{Source: src, Skills: filterSkills(skills, src.SkillName)}, nil
	case TypeGitHub, TypeGitLab, TypeGit:
		return fetchGit(ctx, src, fullDepth)
	case TypeDownload:
		return fetchDownload(ctx, src, fullDepth)
	case TypeWellKnown:
		return fetchWellKnown(ctx, src)
	default:
		return nil, fmt.Errorf("unsupported source type %q", src.Type)
	}
}

func filterSkills(skills []FetchedSkill, name string) []FetchedSkill {
	if name == "" {
		return skills
	}
	for _, s := range skills {
		if strings.EqualFold(s.Name, name) || strings.EqualFold(agent.SanitizeName(filepath.Base(s.Dir)), agent.SanitizeName(name)) {
			return []FetchedSkill{s}
		}
	}
	return skills
}

func fetchGit(ctx context.Context, src ParsedSource, fullDepth bool) (*FetchedSource, error) {
	tmp, err := os.MkdirTemp("", "skillup-src-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	repoDir := filepath.Join(tmp, "repo")
	args := []string{"clone", "--depth", "1"}
	if src.Ref != "" {
		args = append(args, "--branch", src.Ref)
	}
	args = append(args, "--", src.URL, repoDir)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		// Fall back to ZIP archive for public GitHub HTTPS sources.
		if src.Type == TypeGitHub && strings.HasPrefix(src.URL, "https://github.com/") {
			os.RemoveAll(tmp)
			if zres, zerr := fetchGitHubZip(ctx, src, fullDepth); zerr == nil {
				return zres, nil
			}
		}
		cleanup()
		return nil, fmt.Errorf("git clone failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	commit := ""
	if out, err := exec.CommandContext(ctx, "git", "-C", repoDir, "rev-parse", "HEAD").Output(); err == nil {
		commit = strings.TrimSpace(string(out))
	}
	root := repoDir
	if src.Subpath != "" {
		root = filepath.Join(repoDir, filepath.FromSlash(src.Subpath))
		if _, err := os.Stat(root); err != nil {
			// Subpath may not exist in source; fall back to repo root.
			root = repoDir
		}
	}
	skills, err := DiscoverSkills(root, fullDepth)
	if err != nil {
		cleanup()
		return nil, err
	}
	return &FetchedSource{
		Source:  src,
		TempDir: tmp,
		Commit:  commit,
		Ref:     src.Ref,
		Skills:  filterSkills(skills, src.SkillName),
		cleanup: cleanup,
	}, nil
}

func fetchGitHubZip(ctx context.Context, src ParsedSource, fullDepth bool) (*FetchedSource, error) {
	tmp, err := os.MkdirTemp("", "skillup-src-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	u, _ := url.Parse(src.URL)
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		cleanup()
		return nil, errors.New("invalid github url")
	}
	owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
	ref := src.Ref
	var lastErr error
	candidates := []string{}
	if ref != "" {
		candidates = append(candidates, ref)
	} else {
		candidates = append(candidates, "main", "master")
	}
	for _, r := range candidates {
		zipURL := fmt.Sprintf("https://codeload.github.com/%s/%s/zip/refs/heads/%s", owner, repo, r)
		if shaRe.MatchString(r) {
			zipURL = fmt.Sprintf("https://codeload.github.com/%s/%s/zip/%s", owner, repo, r)
		}
		data, err := httpGet(ctx, zipURL)
		if err != nil {
			lastErr = err
			continue
		}
		dst := filepath.Join(tmp, "repo")
		if err := extractZipBytes(data, dst); err != nil {
			lastErr = err
			continue
		}
		// Find extracted root (single top dir).
		root := dst
		if entries, err := os.ReadDir(dst); err == nil && len(entries) == 1 && entries[0].IsDir() {
			root = filepath.Join(dst, entries[0].Name())
		}
		if src.Subpath != "" {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(src.Subpath))); err == nil {
				root = filepath.Join(root, filepath.FromSlash(src.Subpath))
			}
		}
		skills, err := DiscoverSkills(root, fullDepth)
		if err != nil {
			lastErr = err
			continue
		}
		return &FetchedSource{Source: src, TempDir: tmp, Ref: r, Skills: filterSkills(skills, src.SkillName), cleanup: cleanup}, nil
	}
	cleanup()
	if lastErr == nil {
		lastErr = errors.New("download failed")
	}
	return nil, fmt.Errorf("github archive download failed: %w", lastErr)
}

func fetchDownload(ctx context.Context, src ParsedSource, fullDepth bool) (*FetchedSource, error) {
	data, err := httpGet(ctx, src.URL)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "skillup-src-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	lower := strings.ToLower(strings.SplitN(src.URL, "?", 2)[0])
	switch {
	case strings.HasSuffix(lower, ".zip"):
		if err := extractZipBytes(data, tmp); err != nil {
			cleanup()
			return nil, err
		}
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		if err := extractTarGzBytes(data, tmp); err != nil {
			cleanup()
			return nil, err
		}
	case strings.HasSuffix(lower, "skill.md"):
		if err := os.WriteFile(filepath.Join(tmp, "SKILL.md"), data, 0o644); err != nil {
			cleanup()
			return nil, err
		}
	default:
		if err := os.WriteFile(filepath.Join(tmp, "SKILL.md"), data, 0o644); err != nil {
			cleanup()
			return nil, err
		}
	}
	root := tmp
	if entries, err := os.ReadDir(tmp); err == nil && len(entries) == 1 && entries[0].IsDir() {
		root = filepath.Join(tmp, entries[0].Name())
	}
	skills, err := DiscoverSkills(root, fullDepth)
	if err != nil {
		cleanup()
		return nil, err
	}
	return &FetchedSource{Source: src, TempDir: tmp, Skills: filterSkills(skills, src.SkillName), cleanup: cleanup}, nil
}

func fetchWellKnown(ctx context.Context, src ParsedSource) (*FetchedSource, error) {
	base := strings.TrimRight(src.URL, "/")
	type indexDoc struct {
		Schema string `json:"$schema"`
		Skills []struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Files       []string `json:"files"`
			Type        string   `json:"type"`
			URL         string   `json:"url"`
			Digest      string   `json:"digest"`
		} `json:"skills"`
	}
	var doc indexDoc
	var wkPath, indexURL string
	var data []byte
	for _, path := range []string{".well-known/agent-skills", ".well-known/skills"} {
		u := base + "/" + path + "/index.json"
		d, err := httpGet(ctx, u)
		if err == nil {
			if json.Unmarshal(d, &doc) == nil && len(doc.Skills) > 0 {
				wkPath = path
				indexURL = u
				data = d
				break
			}
		}
	}
	_ = indexURL
	if len(doc.Skills) == 0 {
		return nil, fmt.Errorf("no well-known skills index found at %s", base)
	}
	tmp, err := os.MkdirTemp("", "skillup-src-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	var skills []FetchedSkill
	isV2 := strings.Contains(doc.Schema, "0.2.0")
	for _, entry := range doc.Skills {
		name := agent.SanitizeName(entry.Name)
		dir := filepath.Join(tmp, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			cleanup()
			return nil, err
		}
		if isV2 {
			entryURL := entry.URL
			if !strings.HasPrefix(entryURL, "http") {
				ref, err := url.Parse(indexURL)
				if err == nil {
					if rel, err := url.Parse(entryURL); err == nil {
						entryURL = ref.ResolveReference(rel).String()
					}
				}
			}
			content, err := httpGet(ctx, entryURL)
			if err != nil {
				cleanup()
				return nil, err
			}
			if entry.Type == "archive" {
				if strings.HasSuffix(strings.ToLower(entryURL), ".zip") {
					if err := extractZipBytes(content, dir); err != nil {
						cleanup()
						return nil, err
					}
				} else if err := extractTarGzBytes(content, dir); err != nil {
					cleanup()
					return nil, err
				}
			} else {
				if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), content, 0o644); err != nil {
					cleanup()
					return nil, err
				}
			}
		} else {
			for _, f := range entry.Files {
				if strings.Contains(f, "..") || filepath.IsAbs(f) {
					continue
				}
				fileURL := base + "/" + wkPath + "/" + entry.Name + "/" + strings.TrimLeft(f, "/")
				content, err := httpGet(ctx, fileURL)
				if err != nil {
					cleanup()
					return nil, err
				}
				outPath := filepath.Join(dir, filepath.FromSlash(f))
				_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
				if err := os.WriteFile(outPath, content, 0o644); err != nil {
					cleanup()
					return nil, err
				}
			}
		}
		parsed, err := skill.ParseSkillDir(dir)
		if err != nil {
			continue
		}
		if entry.Description != "" {
			parsed.Description = entry.Description
		}
		skills = append(skills, FetchedSkill{
			Name:        name,
			Description: parsed.Description,
			Dir:         dir,
			RawContent:  parsed.RawContent,
		})
	}
	if len(skills) == 0 {
		cleanup()
		return nil, errors.New("no skills found in well-known index")
	}
	sum := sha256.Sum256(data)
	return &FetchedSource{
		Source:  src,
		TempDir: tmp,
		Digest:  hex.EncodeToString(sum[:]),
		Skills:  filterSkills(skills, src.SkillName),
		cleanup: cleanup,
	}, nil
}

func httpGet(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "skillup")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("GET %s: HTTP %d", u, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func extractZipBytes(data []byte, dst string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	count := 0
	for _, f := range zr.File {
		if count > 5000 {
			return errors.New("archive has too many files")
		}
		count++
		name := filepath.Clean(filepath.FromSlash(f.Name))
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			continue
		}
		target := filepath.Join(dst, name)
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(io.LimitReader(rc, 16<<20))
		rc.Close()
		if err != nil {
			return err
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func extractTarGzBytes(data []byte, dst string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	count := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if count > 5000 {
			return errors.New("archive has too many files")
		}
		count++
		name := filepath.Clean(filepath.FromSlash(hdr.Name))
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			continue
		}
		target := filepath.Join(dst, name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			_ = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			_ = os.MkdirAll(filepath.Dir(target), 0o755)
			content, err := io.ReadAll(io.LimitReader(tr, 16<<20))
			if err != nil {
				return err
			}
			if err := os.WriteFile(target, content, 0o644); err != nil {
				return err
			}
		default:
			// Skip symlinks, hardlinks and special files.
		}
	}
	return nil
}
