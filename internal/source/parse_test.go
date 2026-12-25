package source

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSourceVariants(t *testing.T) {
	cwd := t.TempDir()
	localDir := filepath.Join(cwd, "my-skill")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		input   string
		typ     string
		ref     string
		subpath string
	}{
		{"./my-skill", TypeLocal, "", ""},
		{localDir, TypeLocal, "", ""},
		{"owner/repo", TypeGitHub, "", ""},
		{"owner/repo@v1.2.3", TypeGitHub, "v1.2.3", ""},
		{"https://github.com/owner/repo", TypeGitHub, "", ""},
		{"https://github.com/owner/repo/tree/main/skills/foo", TypeGitHub, "main", "skills/foo"},
		{"git@github.com:owner/repo.git", TypeGit, "", ""},
		{"https://gitlab.com/group/project/-/tree/main/skills/foo", TypeGitLab, "main", "skills/foo"},
		{"https://example.com/.well-known/skills/index.json", TypeWellKnown, "", ""},
		{"https://example.com/skill.zip", TypeDownload, "", ""},
		{"https://raw.githubusercontent.com/o/r/main/s/SKILL.md", TypeDownload, "", ""},
	}
	for _, tc := range cases {
		got, err := ParseSource(tc.input, cwd)
		if err != nil {
			t.Fatalf("ParseSource(%q): %v", tc.input, err)
		}
		if got.Type != tc.typ || got.Ref != tc.ref || got.Subpath != tc.subpath {
			t.Errorf("ParseSource(%q) = type=%q ref=%q sub=%q, want type=%q ref=%q sub=%q",
				tc.input, got.Type, got.Ref, got.Subpath, tc.typ, tc.ref, tc.subpath)
		}
	}
}

func TestDiscoverSkills(t *testing.T) {
	root := t.TempDir()
	mk := func(dir, name string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: desc\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk(filepath.Join(root, "skills", "one"), "one")
	mk(filepath.Join(root, "skills", "two"), "two")
	mk(filepath.Join(root, "node_modules", "skip"), "skip")

	skills, err := DiscoverSkills(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 2 {
		t.Fatalf("expected 2 skills, got %d: %+v", len(skills), skills)
	}
	if skills[0].Name != "one" || skills[1].Name != "two" {
		t.Fatalf("unexpected skills: %+v", skills)
	}
}
