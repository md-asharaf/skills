package standard

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

const (
	standard = "../../../../"
	archive  = "gitleaks_8.21.2_linux_x64.tar.gz"
	checksum = "5bc41815076e6ed6ef8fbecc9d9b75bcae31f39029ceb55da08086315316e3ba"
)

var (
	action     = regexp.MustCompile(`(?m)^\s+-\s+uses:\s+(\S+)`)
	pinned     = regexp.MustCompile(`^.+@[0-9a-f]{40}$`)
	toolPins   = regexp.MustCompile(`(?s)pipx install semgrep==\d+\.\d+\.\d+\n.*npm install --global cspell@\d+\.\d+\.\d+\n.*gates\.sh ci`)
	semgrepPin = regexp.MustCompile(`(?s)pipx install semgrep==\d+\.\d+\.\d+\n.*check-skills\.sh`)
)

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(standard + name)
	hooktest.Must(t, err)
	return string(data)
}

func TestCommitMessages(t *testing.T) {
	longest := "fix: " + strings.Repeat("a", 95)
	cases := []struct {
		text     string
		accepted bool
	}{
		{"fix: handle empty carts\n", true},
		{"feat(api): add order export\n", true},
		{"feat(api)!: drop the old export\n", true},
		{"fix: handle empty carts\n\n# Changes to be committed:\n", true},
		{longest, true},
		{longest + "a", false},
		{"fix: handle empty carts.\n", false},
		{"handle empty carts\n", false},
		{"wip: carts\n", false},
		{"fix:handle empty carts\n", false},
		{"fix: handle empty carts\n\nCarts could be empty.\n", false},
		{"fix: handle empty carts\n\nCo-Authored-By: A <a@example.com>\n", false},
		{"\n", false},
		{"Merge branch '" + strings.Repeat("a", 100) + "'\n", true},
		{"Revert \"" + longest + "\"\n", true},
		{"fixup! " + longest + "\n", true},
	}
	for _, item := range cases {
		file := filepath.Join(t.TempDir(), "message")
		hooktest.Must(t, os.WriteFile(file, []byte(item.text), 0o644))
		err := exec.Command("bash", standard+"enforcement/templates/git-hooks/commit-msg", file).Run()
		if (err == nil) != item.accepted {
			t.Errorf("%q: wanted accepted=%v", item.text, item.accepted)
		}
	}
}

func TestSemgrepRules(t *testing.T) {
	if _, err := exec.LookPath("semgrep"); err != nil {
		t.Fatal("semgrep is not installed, so the pattern rules cannot be tested")
	}
	var cases []struct {
		Name, File, Body string
		Wants            []string
	}
	data, err := os.ReadFile("testdata/semgrep.json")
	hooktest.Must(t, err)
	hooktest.Must(t, json.Unmarshal(data, &cases))
	rules, err := filepath.Abs(standard + "enforcement/templates/checks/semgrep.yml")
	hooktest.Must(t, err)
	root := t.TempDir()
	for _, item := range cases {
		hooktest.Put(t, root, item.File, item.Body)
	}
	command := exec.Command("semgrep", "scan", "--metrics=off", "--disable-version-check", "--no-git-ignore", "--jobs", "2", "--json", "--quiet", "--config", rules, ".")
	command.Dir = root
	answer, err := command.Output()
	hooktest.Must(t, err)
	var report struct {
		Results []struct {
			Path  string `json:"path"`
			Check string `json:"check_id"`
			Start struct {
				Line int `json:"line"`
			} `json:"start"`
		} `json:"results"`
		Errors []json.RawMessage `json:"errors"`
	}
	hooktest.Must(t, json.Unmarshal(answer, &report))
	for _, problem := range report.Errors {
		t.Errorf("semgrep: %s", problem)
	}
	found := map[string][]string{}
	for _, item := range report.Results {
		name := filepath.Clean(item.Path)
		found[name] = append(found[name], fmt.Sprintf("%d:%s", item.Start.Line, item.Check[strings.LastIndex(item.Check, ".")+1:]))
	}
	for _, item := range cases {
		got := found[item.File]
		slices.Sort(got)
		slices.Sort(item.Wants)
		if !slices.Equal(slices.Compact(got), item.Wants) {
			t.Errorf("%s: wanted %q, got %q", item.Name, item.Wants, got)
		}
	}
}

func TestGateScansModuleFiles(t *testing.T) {
	gate, err := filepath.Abs(standard + "enforcement/templates/checks/gates.sh")
	hooktest.Must(t, err)
	loop := "async function f() {\n  for (const id of ids) {\n    await this.repo.find(id);\n  }\n}\n"
	for _, item := range []struct {
		file, body string
		accepted   bool
	}{{"src/a.service.mts", loop, false}, {"src/a.service.cts", loop, false}, {"src/a.service.mts", "export const a = 1;\n", true}} {
		root := hooktest.Repo(t, map[string]string{item.file: item.body, "scripts/checks/semgrep.yml": read(t, "enforcement/templates/checks/semgrep.yml")})
		command := exec.Command("bash", "-c", `set -euo pipefail; eval "$(sed -n '/^run_bounded()/,/^}/p;/^run_semgrep()/,/^}/p' "$0")"; run_semgrep .`, gate)
		command.Dir = root
		command.Env = append(os.Environ(), "TMPDIR="+t.TempDir())
		output, err := command.CombinedOutput()
		if (err == nil) != item.accepted || !item.accepted && !strings.Contains(string(output), "ts-no-await-db-in-loop") {
			t.Errorf("%s: wanted accepted=%v, got %v\n%s", item.file, item.accepted, err, output)
		}
	}
}

func TestWorkflowsAreSafe(t *testing.T) {
	for _, name := range []string{"enforcement/templates/ci/verify.yml", "../.github/workflows/verify.yml"} {
		text := read(t, name)
		actions := action.FindAllStringSubmatch(text, -1)
		if len(actions) == 0 || slices.ContainsFunc(actions, func(found []string) bool { return !pinned.MatchString(found[1]) }) {
			t.Errorf("%s: pin every action by commit", name)
		}
		download, verify, extract := strings.Index(text, archive), strings.Index(text, checksum), strings.Index(text, "tar -x")
		if download < 0 || verify < download || extract < verify || !strings.Contains(text, "sha256sum --check") || !strings.Contains(text, "gitleaks git") {
			t.Errorf("%s: check the download before extracting it", name)
		}
		if !strings.Contains(text, "permissions:\n  contents: read") {
			t.Errorf("%s: the token must be read-only", name)
		}
	}
	if !strings.Contains(read(t, "enforcement/templates/ci/verify.yml"), `run: 'echo "REPLACE_WITH_TOOLCHAIN:`) {
		t.Error("the toolchain placeholder must be quoted")
	}
	if !toolPins.MatchString(read(t, "enforcement/templates/ci/verify.yml")) {
		t.Error("the template must install named versions of semgrep and cspell before the gates")
	}
	if !semgrepPin.MatchString(read(t, "../.github/workflows/verify.yml")) {
		t.Error("the shared workflow needs a pinned semgrep before the checks")
	}
}

func TestReviewersStayStrict(t *testing.T) {
	needs := map[string][]string{
		"standards-reviewer": nil, "codebase-researcher": nil,
		"runtime-qa-verifier": {"NEVER run real DB migrations", "PID", "pkill -f", "Five view states", "320px", "404", "403"},
	}
	for name, more := range needs {
		text := read(t, "agents/"+name+".md")
		for _, want := range append(more, "\nname: "+name+"\n", "\ndescription: ", "\ntools: ", "NEVER edit", "commit", "150") {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
		if !strings.HasPrefix(text, "---\n") || !strings.Contains(text, "NOT VERIFIED") && !strings.Contains(text, "NOT RUN") {
			t.Errorf("%s: needs a header and honest reporting", name)
		}
	}
	for _, name := range matching(t, "agents/*.md") {
		text := read(t, strings.TrimPrefix(name, standard))
		if !strings.HasPrefix(text, "---\n") || !strings.Contains(text, "\nname: ") || !strings.Contains(text, "\ndescription: ") || !strings.Contains(text, "\ntools: ") {
			t.Errorf("%s: needs a header with a name, description and tools", name)
		}
	}
	managed := read(t, "enforcement/managed-settings.json")
	for _, tool := range []string{"Edit", "Write"} {
		for _, place := range []string{"agents/**", "tools/**"} {
			if !strings.Contains(managed, tool+"(**/agentic-engineering-standard/"+place+")") {
				t.Errorf("ask before %s of %s", tool, place)
			}
		}
	}
	for _, name := range []string{"guard", "inspection-log", "post-edit", "rule-changes", "stop", "session-check", "question-basis"} {
		if !strings.Contains(managed, `/etc/claude-code/bin/agent-standards\" `+name+`"`) {
			t.Errorf("the managed settings must run %s", name)
		}
	}
}

func matching(t *testing.T, patterns ...string) []string {
	t.Helper()
	var found []string
	for _, pattern := range patterns {
		names, err := filepath.Glob(standard + pattern)
		hooktest.Must(t, err)
		if len(names) == 0 {
			t.Errorf("nothing matches %s", pattern)
		}
		found = append(found, names...)
	}
	return found
}

func TestFilesAreWellFormed(t *testing.T) {
	for _, name := range matching(t, "scripts/*", "enforcement/templates/git-hooks/*", "enforcement/templates/checks/*.sh") {
		if output, err := exec.Command("bash", "-n", name).CombinedOutput(); err != nil {
			t.Errorf("%s: %s", name, output)
		}
	}
	for _, name := range matching(t, "enforcement/*.json", "enforcement/templates/*/*.json") {
		data, err := os.ReadFile(name)
		hooktest.Must(t, err)
		if !json.Valid(data) {
			t.Errorf("%s: not valid JSON", name)
		}
	}
	for _, name := range matching(t, "../*/SKILL.md") {
		data, err := os.ReadFile(name)
		hooktest.Must(t, err)
		if text := string(data); !strings.HasPrefix(text, "---\nname: ") || !strings.Contains(text, "\ndescription: ") {
			t.Errorf("%s: needs a header with a name and description", name)
		}
	}
}

func TestLinksPointToFiles(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)#:]+)(?:#[^)]*)?\)`)
	for _, name := range matching(t, "../*.md", "../*/*.md", "../*/*/*.md", "tools/*.md") {
		data, err := os.ReadFile(name)
		hooktest.Must(t, err)
		for _, found := range link.FindAllStringSubmatch(string(data), -1) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(name), found[1])); err != nil {
				t.Errorf("%s links to a missing file: %s", name, found[1])
			}
		}
	}
}
