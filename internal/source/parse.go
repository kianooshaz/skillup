// Package source parses and fetches skill sources (local, git, URLs, well-known).
package source

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	TypeGitHub    = "github"
	TypeGitLab    = "gitlab"
	TypeGit       = "git"
	TypeLocal     = "local"
	TypeWellKnown = "well-known"
	TypeDownload  = "download"
)

// ParsedSource describes where a skill package comes from.
type ParsedSource struct {
	Type      string
	URL       string
	Subpath   string
	LocalPath string
	Ref       string
	SkillName string
	Raw       string
}

var (
	shorthandRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:@[^/]+)?$`)
	shaRe       = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	commitPinRe = regexp.MustCompile(`^v?\d+(?:\.\d+)+(?:[-+][0-9A-Za-z.-]+)?$`)
)

var aliases = map[string]string{
	"coinbase/agentWallet":      "coinbase/agentic-wallet-skills",
	"vercel-labs/vercel-skills": "vercel-labs/agent-skills",
}

// IsLocalPath reports whether input looks like a local filesystem path.
func IsLocalPath(input string) bool {
	if input == "" {
		return false
	}
	if strings.HasPrefix(input, "./") || strings.HasPrefix(input, "../") ||
		strings.HasPrefix(input, `.\`) || strings.HasPrefix(input, `..\`) ||
		input == "." || input == ".." || strings.HasPrefix(input, "~") ||
		strings.HasPrefix(input, "/") {
		return true
	}
	if len(input) >= 3 && input[1] == ':' && (input[2] == '/' || input[2] == '\\') {
		return true
	}
	if _, err := os.Stat(input); err == nil && !looksLikeShorthand(input) {
		return true
	}
	return false
}

func looksLikeShorthand(s string) bool {
	return shorthandRe.MatchString(s)
}

// ParseSource parses a user-supplied source string.
func ParseSource(input, cwd string) (ParsedSource, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return ParsedSource{}, errors.New("empty source")
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if alias, ok := aliases[raw]; ok {
		raw = alias
	}
	if IsLocalPath(raw) {
		path := raw
		if strings.HasPrefix(path, "~") {
			if home, err := os.UserHomeDir(); err == nil {
				if path == "~" {
					path = home
				} else if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
					path = filepath.Join(home, path[2:])
				}
			}
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		abs, err := filepath.Abs(path)
		if err == nil {
			path = abs
		}
		if _, err := os.Stat(path); err != nil {
			return ParsedSource{}, fmt.Errorf("local path not found: %s", raw)
		}
		return ParsedSource{Type: TypeLocal, LocalPath: path, Raw: raw}, nil
	}

	if strings.HasPrefix(raw, "git@") {
		return ParsedSource{Type: TypeGit, URL: raw, Raw: raw}, nil
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "ssh://") {
		return parseURL(raw)
	}
	if looksLikeShorthand(raw) {
		return parseShorthand(raw), nil
	}
	return ParsedSource{}, fmt.Errorf("unsupported source: %s", raw)
}

func parseShorthand(raw string) ParsedSource {
	name := raw
	ref := ""
	if at := strings.LastIndex(raw, "@"); at > 0 {
		candidate := raw[at+1:]
		if commitPinRe.MatchString(candidate) || shaRe.MatchString(candidate) {
			name = raw[:at]
			ref = candidate
		}
	}
	parts := strings.Split(name, "/")
	owner, repo := parts[0], parts[1]
	subpath := ""
	if len(parts) > 2 {
		subpath = strings.Join(parts[2:], "/")
	}
	return ParsedSource{
		Type:    TypeGitHub,
		URL:     "https://github.com/" + owner + "/" + repo,
		Ref:     ref,
		Subpath: subpath,
		Raw:     raw,
	}
}

func parseURL(raw string) (ParsedSource, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ParsedSource{}, fmt.Errorf("invalid URL: %s", raw)
	}
	host := strings.ToLower(u.Hostname())
	path := strings.Trim(u.Path, "/")
	lower := strings.ToLower(path)

	if strings.Contains(lower, "/.well-known/") || strings.HasPrefix(lower, ".well-known/") {
		idx := strings.Index(lower, "/.well-known/")
		base := raw
		if idx >= 0 {
			base = raw[:strings.Index(raw, u.Path)+idx]
		} else {
			base = u.Scheme + "://" + u.Host
		}
		return ParsedSource{Type: TypeWellKnown, URL: base, Raw: raw}, nil
	}

	if host == "github.com" || host == "www.github.com" {
		parts := strings.Split(path, "/")
		if len(parts) >= 2 {
			repoURL := "https://github.com/" + parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
			if len(parts) >= 4 && (parts[2] == "tree" || parts[2] == "blob") {
				ref := parts[3]
				sub := ""
				if len(parts) > 4 {
					sub = strings.Join(parts[4:], "/")
				}
				if parts[2] == "blob" {
					// Direct file inside repository: download raw file.
					return ParsedSource{Type: TypeDownload, URL: "https://raw.githubusercontent.com/" + parts[0] + "/" + parts[1] + "/" + ref + "/" + sub, Raw: raw}, nil
				}
				return ParsedSource{Type: TypeGitHub, URL: repoURL, Ref: ref, Subpath: sub, Raw: raw}, nil
			}
			if len(parts) >= 1 && (strings.Contains(path, "/archive/") || strings.Contains(path, "/raw/") || strings.Contains(path, "/releases/download/")) {
				return ParsedSource{Type: TypeDownload, URL: raw, Raw: raw}, nil
			}
			return ParsedSource{Type: TypeGitHub, URL: repoURL, Raw: raw}, nil
		}
	}
	if host == "gitlab.com" || host == "www.gitlab.com" {
		// https://gitlab.com/group/project/-/tree/ref/subpath
		if idx := strings.Index(path, "/-/tree/"); idx >= 0 {
			repoPath := path[:idx]
			rest := path[idx+len("/-/tree/"):]
			ref := rest
			sub := ""
			if slash := strings.Index(rest, "/"); slash >= 0 {
				ref = rest[:slash]
				sub = rest[slash+1:]
			}
			return ParsedSource{Type: TypeGitLab, URL: "https://gitlab.com/" + repoPath, Ref: ref, Subpath: sub, Raw: raw}, nil
		}
		if strings.Contains(path, "/-/archive/") || strings.Contains(path, "/-/raw/") {
			return ParsedSource{Type: TypeDownload, URL: raw, Raw: raw}, nil
		}
		parts := strings.Split(path, "/")
		if len(parts) >= 2 {
			return ParsedSource{Type: TypeGitLab, URL: "https://gitlab.com/" + strings.TrimSuffix(path, ".git"), Raw: raw}, nil
		}
	}
	if strings.HasSuffix(lower, ".git") || strings.HasPrefix(raw, "ssh://") || strings.HasPrefix(raw, "git://") {
		return ParsedSource{Type: TypeGit, URL: raw, Raw: raw}, nil
	}
	if isArchiveURL(lower) || strings.HasSuffix(lower, "skill.md") || strings.Contains(lower, "/raw/") {
		return ParsedSource{Type: TypeDownload, URL: raw, Raw: raw}, nil
	}
	return ParsedSource{Type: TypeWellKnown, URL: raw, Raw: raw}, nil
}

func isArchiveURL(lower string) bool {
	for _, ext := range []string{".zip", ".tar.gz", ".tgz", ".tar"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
