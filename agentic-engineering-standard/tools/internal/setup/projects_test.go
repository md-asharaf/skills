package setup

import (
	"encoding/json"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"agent-standards/internal/detect"
	"agent-standards/internal/testing/hooktest"
)

type sample struct {
	Name      string   `json:"name"`
	Files     files    `json:"files"`
	Parts     string   `json:"parts"`
	Standards []string `json:"standards"`
	Rules     []string `json:"rules"`
}

var (
	standardName = regexp.MustCompile(`(backend|frontend|monorepo)-engineering-standard`)
	ruleGroup    = regexp.MustCompile(`(?m)^  - id: ([a-z]+)-`)
	otherTools   = []string{"GEMINI.md", ".cursor", ".codex", ".agents/hooks.json", ".agents/rules", ".agents/skills", ".claude", ".github/copilot-instructions.md"}
)

func groups(pattern *regexp.Regexp, text string) []string {
	found := []string{}
	for _, match := range pattern.FindAllStringSubmatch(text, -1) {
		found = append(found, match[1])
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func contents(t *testing.T, root string) files {
	t.Helper()
	found := files{}
	for _, name := range append(detect.Files(root), "scripts/gates.sh", semgrepFile, knownList, ".git/hooks/pre-commit", ".git/hooks/commit-msg") {
		if data, err := os.ReadFile(root + "/" + name); err == nil {
			found[name] = string(data)
		}
	}
	return found
}

func TestEveryKindOfProject(t *testing.T) {
	prepare(t)
	data, err := os.ReadFile("testdata/projects.json")
	hooktest.Must(t, err)
	var samples []sample
	hooktest.Must(t, json.Unmarshal(data, &samples))
	for _, item := range samples {
		t.Run(item.Name, func(t *testing.T) {
			root := hooktest.Repo(t, item.Files)
			parts := detect.Find(root)
			if got := strings.Join([]string{strings.Join(parts.Languages, ","), strings.Join(parts.Servers, ","), strings.Join(parts.UIs, ",")}, " | "); got != item.Parts {
				t.Errorf("parts: want %q, got %q", item.Parts, got)
			}
			setUp(t, root, "--level", "full", "--cli", "claude")
			first := contents(t, root)
			guides := ""
			for name, body := range first {
				if strings.HasSuffix(name, "AGENTS.md") || strings.HasSuffix(name, "CLAUDE.md") {
					guides += body
				}
			}
			if got := groups(standardName, guides); !slices.Equal(got, item.Standards) {
				t.Errorf("standards: want %q, got %q", item.Standards, got)
			}
			if got := groups(ruleGroup, first[semgrepFile]); !slices.Equal(got, item.Rules) {
				t.Errorf("rules: want %q, got %q", item.Rules, got)
			}
			for _, name := range otherTools {
				if has(root, name) && item.Files[name] == "" {
					t.Errorf("not needed: %s", name)
				}
			}
			for name, before := range item.Files {
				if !strings.Contains(first[name], strings.TrimSpace(before)) {
					t.Errorf("the owner's %s was changed", name)
				}
			}
			setUp(t, root)
			if !maps.Equal(first, contents(t, root)) {
				t.Error("a second run must change nothing")
			}
		})
	}
}
