package session

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/source"
	"agent-standards/internal/testing/hooktest"
)

func start(t *testing.T, root string) string {
	t.Helper()
	return hooktest.Ask(t, Start, hook.Claude, map[string]string{"cwd": root})
}

func TestProjectNotes(t *testing.T) {
	t.Setenv("SKILLS_SOURCE", t.TempDir())
	setUp := map[string]string{".skills/a": "x\n", "TASK.md": "x\n", "AGENTS.md": "x\n", "docs/AUDIT_BACKLOG.md": "x\n", ".gitignore": ".skills\n"}
	with := func(name, body string) map[string]string {
		files := map[string]string{name: body}
		for key, value := range setUp {
			if key != name {
				files[key] = value
			}
		}
		return files
	}
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"ready", setUp, "Session start: read TASK.md first"},
		{"half set up", map[string]string{"TASK.md": "x\n"}, "missing .skills, AGENTS.md, docs/AUDIT_BACKLOG.md"},
		{"long task file", with("TASK.md", strings.Repeat("x\n", 41)), "TASK.md is over 40 lines"},
		{"task file at the limit", with("TASK.md", strings.Repeat("x\n", 40)), "Session start"},
		{"ignored memory", with(".gitignore", ".skills\nTASK.md\n"), "gitignored (TASK.md)"},
	}
	for _, item := range cases {
		root := hooktest.Repo(t, item.files)
		hooktest.Commit(t, root)
		if got := start(t, root); !strings.Contains(got, item.want) {
			t.Errorf("%s: %q", item.name, got)
		}
	}
	root := hooktest.Repo(t, map[string]string{"main.go": "package main\n"})
	if got := start(t, root); strings.Contains(got, "project") {
		t.Errorf("a repository that never asked for the standards: %q", got)
	}
	root = hooktest.Repo(t, setUp)
	hooktest.Commit(t, root)
	hooktest.Put(t, root, "SPEC.md", "x\n")
	if got := start(t, root); !strings.Contains(got, "Untracked project memory files (SPEC.md)") {
		t.Errorf("untracked memory: %q", got)
	}
}

func TestChangedRulesReachTheProject(t *testing.T) {
	const rule = "backend-engineering-standard/rules/db-queries.md"
	skills := hooktest.Repo(t, map[string]string{rule: "New text\n"})
	t.Setenv("SKILLS_SOURCE", skills)
	files := map[string]string{".skills/a": "x\n", "TASK.md": "x\n", "AGENTS.md": "x\n", "docs/AUDIT_BACKLOG.md": "x\n"}
	root := hooktest.Repo(t, files)
	if got := start(t, root); strings.Contains(got, "rule file") {
		t.Errorf("a project without a record stays quiet: %q", got)
	}
	hooktest.Put(t, root, "scripts/checks/rule-coverage.json", `{"`+rule+`":{"version":"old","skip":"x"}}`)
	if got := start(t, root); !strings.Contains(got, "1 rule file(s) of the standards are new or changed") {
		t.Errorf("a changed rule: %q", got)
	}
	hooktest.Put(t, skills, "backend-engineering-standard/rules/sec-new.md", "New\n")
	if got := start(t, root); !strings.Contains(got, "2 rule file(s)") {
		t.Errorf("a new rule: %q", got)
	}
	hooktest.Put(t, root, "scripts/checks/rule-coverage.json", "{")
	if got := start(t, root); !strings.Contains(got, "rule-coverage.json cannot be read") {
		t.Errorf("a broken record: %q", got)
	}
	hooktest.Put(t, root, "scripts/checks/rule-coverage.json", `{"`+rule+`":{"version":"old","skip":"x"}}`)
	hooktest.Put(t, root, "agent-setup.json", `{"level":"full","exceptions":{"rule-answers":"kept elsewhere"}}`)
	if got := start(t, root); strings.Contains(got, "rule file") {
		t.Errorf("an exception is respected: %q", got)
	}
	hooktest.Put(t, root, "agent-setup.json", `{"level":"light"}`)
	if got := start(t, root); strings.Contains(got, "rule file") {
		t.Errorf("only full projects keep a record: %q", got)
	}
}

func TestRulesAreOpenedAgainAfterACompaction(t *testing.T) {
	const (
		general = "agentic-engineering-standard/rules/code-invariants.md"
		tests   = "agentic-engineering-standard/rules/process-tdd-decisions.md"
		server  = "backend-engineering-standard/rules/"
		screens = "frontend-engineering-standard/rules/"
	)
	skills := hooktest.Repo(t, map[string]string{
		general: "x\n", tests: "x\n", server + "arch-a.md": "x\n", server + "db-b.md": "x\n", screens + "ux.md": "x\n",
	})
	t.Setenv("SKILLS_SOURCE", skills)
	setUp := map[string]string{"TASK.md": "x\n", "AGENTS.md": "x\n", "docs/AUDIT_BACKLOG.md": "x\n"}
	withServer := map[string]string{"go.mod": "module shop\n\ngo 1.26\n\nrequire github.com/labstack/echo/v4 v4.13.0\n", "main.go": "package main\n\nimport \"github.com/labstack/echo/v4\"\n\nfunc main() { echo.New() }\n"}
	maps.Copy(withServer, setUp)
	withScreens := map[string]string{"package.json": `{"dependencies":{"react":"19.0.0","react-dom":"19.0.0"}}`, "src/page.tsx": "export const Page = () => <p>Hi</p>;\n"}
	maps.Copy(withScreens, setUp)
	cases := []struct {
		name, source string
		files        map[string]string
		want, never  []string
	}{
		{"a server", "compact", withServer, []string{"compacted", general, tests, server + "*.md (files: 2)", "at most 8 in one call"}, []string{screens}},
		{"only screens", "compact", withScreens, []string{general, tests, screens + "*.md (files: 1)"}, []string{server}},
		{"a project with nothing but a guide", "compact", map[string]string{"CLAUDE.md": "x\n"}, []string{"compacted", general}, nil},
		{"the skills repository", "compact", nil, []string{"compacted", general, tests}, nil},
		{"an unknown project", "compact", setUp, []string{general, server + "*.md (files: 2)", screens + "*.md (files: 1)"}, nil},
		{"a new session", "startup", withServer, nil, []string{"compacted"}},
		{"a session that goes on", "resume", withServer, nil, []string{"compacted"}},
		{"a folder that is no project of an agent", "compact", map[string]string{"main.go": "package main\n"}, nil, []string{"compacted"}},
	}
	for _, item := range cases {
		root := skills
		if item.files != nil {
			root = hooktest.Repo(t, item.files)
		}
		got := hooktest.Ask(t, Start, hook.Claude, map[string]string{"cwd": root, "source": item.source})
		for _, want := range item.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q is missing in %q", item.name, want, got)
			}
		}
		for _, never := range item.never {
			if strings.Contains(got, never) {
				t.Errorf("%s: %q does not belong in %q", item.name, never, got)
			}
		}
	}
}

func TestStaleProgramIsReported(t *testing.T) {
	skills := hooktest.Repo(t, map[string]string{"agentic-engineering-standard/tools/main.go": "package main\n"})
	t.Setenv("SKILLS_SOURCE", skills)
	if got := start(t, skills); !strings.Contains(got, "the hook program") {
		t.Errorf("an old program: %q", got)
	}
	current, err := source.Fingerprint(filepath.Join(skills, "agentic-engineering-standard/tools"))
	hooktest.Must(t, err)
	source.Built = current
	defer func() { source.Built = "" }()
	if got := start(t, skills); strings.Contains(got, "the hook program") {
		t.Errorf("a current program: %q", got)
	}
}

func TestBudgetWarnsOnceUntilCompaction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	file := filepath.Join(t.TempDir(), "talk.jsonl")
	long := `{"type":"assistant","message":{"content":[{"type":"text","text":"` + strings.Repeat("x", 500) + `"}]}}` + "\n"
	ask := func() bool {
		run := func(_ string, in io.Reader, out io.Writer) error { return Budget(400, in, out) }
		return strings.Contains(hooktest.Ask(t, run, hook.Antigravity, map[string]string{"transcriptPath": file}), "Context budget notice")
	}
	hooktest.Must(t, os.WriteFile(file, []byte("{}\n"), 0o644))
	if ask() {
		t.Error("a short session must stay quiet")
	}
	hooktest.Must(t, os.WriteFile(file, []byte(long), 0o644))
	if !ask() || ask() {
		t.Error("a long session is warned exactly once")
	}
	boundary := `{"type":"system","subtype":"compact_boundary"}` + "\n"
	hooktest.Must(t, os.WriteFile(file, []byte(long+boundary), 0o644))
	if ask() {
		t.Error("nothing to say right after a compaction")
	}
	hooktest.Must(t, os.WriteFile(file, []byte(long+boundary+long), 0o644))
	if !ask() {
		t.Error("a new warning is due after a compaction")
	}
}
