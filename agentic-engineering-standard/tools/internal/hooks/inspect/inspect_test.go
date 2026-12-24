package inspect

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

const (
	logText     = "Primary Source Inspection Log: backend-engineering-standard/rules/db.md, pattern `src/api/a.ts`"
	testLogText = "Primary Source Inspection Log: process-fast-gates-safety.md §4.7, pattern `src/b.ts`"
	boundary    = `{"type":"system","subtype":"compact_boundary"}`
)

func said(t *testing.T, text string) string {
	t.Helper()
	data, err := json.Marshal(text)
	hooktest.Must(t, err)
	return `{"type":"assistant","message":{"content":[{"type":"text","text":` + string(data) + `}]}}`
}

func TestReminder(t *testing.T) {
	cases := []struct {
		name       string
		transcript []string
		call       map[string]string
		denied     []bool
	}{
		{"edit without a log, reminded once", []string{said(t, "Starting.")}, map[string]string{"tool_name": "Edit", "file_path": "src/a.ts"}, []bool{true, false}},
		{"edit with a log", []string{said(t, logText)}, map[string]string{"tool_name": "Edit", "file_path": "src/api/a.ts"}, []bool{false}},
		{"log before a compaction", []string{said(t, logText), boundary}, map[string]string{"tool_name": "Edit", "file_path": "src/api/a.ts"}, []bool{true, false}},
		{"a document", nil, map[string]string{"tool_name": "Edit", "file_path": "README.md"}, []bool{false}},
		{"reading", nil, map[string]string{"tool_name": "Read", "file_path": "src/a.ts"}, []bool{false}},
		{"a search", nil, map[string]string{"tool_name": "Bash", "command": "awk '$1 > 3' src/a.ts | grep x"}, []bool{false}},
		{"a copy out of the project", nil, map[string]string{"tool_name": "Bash", "command": "cp src/a.ts /tmp/a.ts"}, []bool{false}},
		{"a write from the shell", nil, map[string]string{"tool_name": "Bash", "command": "echo x > src/a.ts"}, []bool{true, false}},
		{"a test after a server log", []string{said(t, logText)}, map[string]string{"tool_name": "Edit", "file_path": "tests/unit/a.test.ts"}, []bool{true, false}},
		{"a test after a test log", []string{said(t, testLogText)}, map[string]string{"tool_name": "Edit", "file_path": "tests/unit/a.test.ts"}, []bool{false}},
		{"a CI workflow", nil, map[string]string{"tool_name": "Edit", "file_path": ".github/workflows/verify.yml"}, []bool{true, false}},
		{"a test after a log of the test-first rules", []string{said(t, "Inspection Log: process-tdd-decisions.md §10, pattern `src/b.ts`")}, map[string]string{"tool_name": "Edit", "file_path": "tests/unit/a.test.ts"}, []bool{false}},
		{"a test after a log without test rules", []string{said(t, "Inspection Log: ran test/typecheck, pattern `tests/unit/b.test.ts`")}, map[string]string{"tool_name": "Edit", "file_path": "tests/unit/a.test.ts"}, []bool{true, false}},
		{"a workflow written from the shell", nil, map[string]string{"tool_name": "Bash", "command": "echo x > .github/workflows/verify.yml"}, []bool{true, false}},
		{"another settings file", nil, map[string]string{"tool_name": "Edit", "file_path": "config/app.yml"}, []bool{false}},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			root := hooktest.Repo(t, map[string]string{"src/a.ts": "x\n", "talk.jsonl": strings.Join(append(item.transcript, ""), "\n")})
			item.call["cwd"], item.call["session_id"] = root, "one"
			item.call["transcript_path"] = filepath.Join(root, "talk.jsonl")
			for turn, denied := range item.denied {
				if got := hooktest.Ask(t, Run, hook.Claude, item.call); strings.Contains(got, `"deny"`) != denied {
					t.Errorf("try %d: %q", turn+1, got)
				}
			}
		})
	}
}

func TestOneReminderForEachArea(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := hooktest.Repo(t, nil)
	count := 0
	for _, name := range []string{"src/api/a.ts", "src/api/b.ts", "src/x.ts", "src/components/a.tsx", "src/components/b.tsx"} {
		if hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Write", "file_path": name, "cwd": root, "session_id": "one"}) != "" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("%d reminders for two areas", count)
	}
}

func TestFirstReminderNamesEveryArea(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := hooktest.Repo(t, nil)
	got := hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Write", "file_path": "src/x.ts", "cwd": root, "session_id": "one"})
	for _, want := range []string{"in the same log", "backend-engineering-standard/SKILL.md", "frontend-engineering-standard/SKILL.md", "process-tdd-decisions.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestOneLogForEveryArea(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	log := said(t, "Inspection Log: backend-engineering-standard/rules/db.md, frontend-engineering-standard/rules/ui.md, process-tdd-decisions.md, pattern `src/b.ts`")
	root := hooktest.Repo(t, map[string]string{"talk.jsonl": log + "\n"})
	for _, name := range []string{"src/x.ts", "src/api/a.ts", "src/components/a.tsx", "tests/unit/a.test.ts"} {
		got := hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Write", "file_path": name, "cwd": root, "session_id": "one", "transcript_path": filepath.Join(root, "talk.jsonl")})
		if strings.Contains(got, `"deny"`) {
			t.Errorf("%s: the log names its rules: %s", name, got)
		}
	}
}

func TestMethodNamesInScriptsAreNoFiles(t *testing.T) {
	for name, want := range map[string]bool{"assert.Less(t, a, b)": false, "open('main.less', 'w')": true, "open('MAIN.LESS', 'w')": true} {
		t.Setenv("HOME", t.TempDir())
		root := hooktest.Repo(t, nil)
		script := "python3 - <<'E'\nopen('notes.md', 'w').write('x')\n" + name + "\nE"
		got := hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Bash", "command": script, "cwd": root, "session_id": "one"})
		if strings.Contains(got, `"deny"`) != want {
			t.Errorf("%s: wanted %v, got %s", name, want, got)
		}
	}
}

func TestReminderNamesTheTestRules(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := hooktest.Repo(t, nil)
	got := hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Write", "file_path": "tests/api/a.test.ts", "cwd": root, "session_id": "one"})
	_, named, _ := strings.Cut(got, "Area standard(s) to check for this target:")
	for want, isNamed := range map[string]bool{"process-fast-gates-safety.md": true, "process-tdd-decisions.md": true, "backend-engineering-standard/SKILL.md": true, "frontend-engineering-standard": false} {
		if strings.Contains(named, want) != isNamed {
			t.Errorf("%q: wanted %v in %q", want, isNamed, named)
		}
	}
}

func TestTestAndPipelineFiles(t *testing.T) {
	for name, want := range map[string]bool{
		"internal/a_test.go": true, "test_login.py": true, "app/conftest.py": true, "spec/models/user.rb": true, ".gitlab-ci.yml": true,
		"scripts/gates.sh": true, "web/e2e/login.ts": true, "src/latest/a.ts": false, "docs/api-spec/a.ts": false, "src/contest.py": false, "src/a.ts": false,
	} {
		if got := areaHints[tests].MatchString(name); got != want {
			t.Errorf("%s: wanted %v", name, want)
		}
	}
}
