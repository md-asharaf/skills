package examples

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

const (
	twoRules = "rules:\n  - id: no-print\n    languages: [python]\n    severity: ERROR\n    message: x\n    pattern: print(...)\n    paths: {include: [\"**/app/**\"]}\n  - id: no-exit\n    languages: [python]\n    severity: ERROR\n    message: x\n    pattern: exit(...)\n"
	prints   = "--- bad: app/a.py\nprint(1)\n--- good: app/b.py\nlog(1)\n--- good: other/c.py\nprint(1)\n"
	exits    = "--- bad: d.py\nx = 1\nexit(x)\n--- good: e.py\nx = 1\n"
)

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	hooktest.Put(t, root, Rules, twoRules)
	hooktest.Put(t, root, Folder+"/no-print.txt", prints)
	hooktest.Put(t, root, Folder+"/no-exit.txt", exits)
	for name, body := range files {
		hooktest.Put(t, root, name, body)
	}
	return root
}

func TestExamplesAreRun(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		code  int
		want  string
	}{
		{"working rules", nil, 0, "2 rule(s) checked"},
		{"rule that never matches", map[string]string{Rules: strings.Replace(twoRules, "pattern: exit(...)", "pattern: quit(...)", 1)}, 1, "no-exit does not catch its bad example d.py"},
		{"folder left out", map[string]string{Rules: strings.Replace(twoRules, "**/app/**", "**/lib/**", 1)}, 1, "no-print does not catch its bad example app/a.py"},
		{"rule that is too wide", map[string]string{Rules: strings.Replace(twoRules, "pattern: exit(...)", "pattern: x = 1", 1)}, 1, "no-exit refuses its good example e.py"},
		{"own rule without an example", map[string]string{Rules: twoRules + "  - id: ours\n    languages: [python]\n    severity: ERROR\n    message: x\n    pattern: eval(...)\n    metadata:\n      id: other\n"}, 0, "2 rule(s) checked, 0 problem(s)"},
		{"no good example", map[string]string{Folder + "/no-exit.txt": "--- bad: d.py\nexit(1)\n"}, 1, "no-exit.txt has no good example"},
		{"no examples", map[string]string{Folder + "/no-exit.txt": ""}, 1, "no-exit.txt has no bad example"},
		{"empty example", map[string]string{Folder + "/no-exit.txt": "--- bad: d.py\n\n--- good: e.py\nx = 1\n"}, 1, "no-exit.txt has no bad example"},
		{"rule that is gone", map[string]string{Folder + "/no-ex.txt": "--- bad: f.py\nx\n--- good: g.py\nx\n"}, 1, "no-ex.txt belongs to no rule"},
		{"one file name twice", map[string]string{Folder + "/no-exit.txt": "--- bad: app/a.py\nexit(1)\n--- good: e.py\nx = 1\n"}, 1, "app/a.py is used twice"},
		{"outside the folder", map[string]string{Folder + "/no-exit.txt": "--- bad: ../a.py\nexit(1)\n--- good: e.py\nx = 1\n"}, 1, "../a.py leaves the project"},
		{"text before the first example", map[string]string{Folder + "/no-exit.txt": "exit(1)\n" + exits}, 1, "no-exit.txt starts without `--- bad: <file>`"},
		{"no rule file any more", map[string]string{Folder + "/no-exit.txt": "", Folder + "/no-print.txt": "", Rules: ""}, 1, "belongs to no rule"},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			code, err := Run([]string{project(t, item.files)}, &out)
			hooktest.Must(t, err)
			if code != item.code || !strings.Contains(out.String(), item.want) {
				t.Errorf("%d %s", code, out.String())
			}
		})
	}
	if code, err := Run([]string{project(t, map[string]string{Rules: twoRules + "    broken\n"})}, &bytes.Buffer{}); code == 0 || err == nil {
		t.Error("a rule file that semgrep cannot read must fail")
	}
}

func TestProjectWithoutSemgrepRules(t *testing.T) {
	root := t.TempDir()
	hooktest.Put(t, root, Folder+"/no-exit.txt", exits)
	var out bytes.Buffer
	if code, err := Run([]string{root}, &out); code != 0 || err != nil || !strings.Contains(out.String(), "0 rule(s) checked") {
		t.Errorf("a project may replace semgrep: %d %v %s", code, err, out.String())
	}
}

func TestTemplateRulesKeepTheirPromise(t *testing.T) {
	const templates = "../../../enforcement/templates/checks/"
	root := t.TempDir()
	rules, err := os.ReadFile(templates + "semgrep.yml")
	hooktest.Must(t, err)
	hooktest.Put(t, root, Rules, string(rules))
	hooktest.Must(t, os.CopyFS(filepath.Join(root, Folder), os.DirFS(templates+"semgrep-examples")))
	var out bytes.Buffer
	if code, err := Run([]string{root}, &out); code != 0 || err != nil {
		t.Errorf("%v %s", err, out.String())
	}
}
