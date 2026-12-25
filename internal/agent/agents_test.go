package agent

import (
	"testing"
)

func TestAgentCatalogLoads(t *testing.T) {
	if len(AllAgentTypes) < 70 {
		t.Fatalf("expected a large agent catalog, got %d", len(AllAgentTypes))
	}
	for _, a := range AllAgentTypes {
		if _, ok := Agents[a]; !ok {
			t.Errorf("agent %q missing from Agents map", a)
		}
	}
	if !IsUniversalAgent("codex") {
		t.Errorf("expected codex to be a universal agent")
	}
	if IsUniversalAgent("claude-code") {
		t.Errorf("expected claude-code not to be a universal agent")
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"Hello World":   "hello-world",
		"../evil":       "evil",
		"a__b":          "a__b",
		"":              "unnamed-skill",
		"Foo: Bar/Baz!": "foo-bar-baz",
	}
	for in, want := range cases {
		if got := SanitizeName(in); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}
