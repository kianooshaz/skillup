package source

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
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

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFetchDownloadArchive(t *testing.T) {
	zipData := makeZip(t, map[string]string{
		"demo/SKILL.md":  "---\nname: demo\ndescription: zip skill\n---\n",
		"demo/extra.txt": "hello",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipData)
	}))
	defer srv.Close()
	src, err := ParseSource(srv.URL+"/skill.zip", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if src.Type != TypeDownload {
		t.Fatalf("expected download source, got %q", src.Type)
	}
	fetched, err := Fetch(context.Background(), src, false)
	if err != nil {
		t.Fatal(err)
	}
	tempDir := fetched.TempDir
	if len(fetched.Skills) != 1 || fetched.Skills[0].Name != "demo" {
		t.Fatalf("unexpected skills: %+v", fetched.Skills)
	}
	fetched.Cleanup()
	if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
		t.Fatalf("cleanup did not remove temp dir: %v", err)
	}
}

func TestFetchWellKnownV01(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/skills/index.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"skills":[{"name":"wk-demo","description":"well known skill","files":["SKILL.md"]}]}`))
	})
	mux.HandleFunc("/.well-known/skills/wk-demo/SKILL.md", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("---\nname: wk-demo\ndescription: well known skill\n---\n"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	src, err := ParseSource(srv.URL, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if src.Type != TypeWellKnown {
		t.Fatalf("expected well-known source, got %q", src.Type)
	}
	fetched, err := Fetch(context.Background(), src, false)
	if err != nil {
		t.Fatal(err)
	}
	defer fetched.Cleanup()
	if len(fetched.Skills) != 1 || fetched.Skills[0].Name != "wk-demo" {
		t.Fatalf("unexpected skills: %+v", fetched.Skills)
	}
	if fetched.Skills[0].Description != "well known skill" {
		t.Fatalf("unexpected description: %q", fetched.Skills[0].Description)
	}
}
