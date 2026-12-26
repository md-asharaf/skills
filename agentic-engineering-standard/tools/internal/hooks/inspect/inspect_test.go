package inspect

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

const boundary = `{"type":"system","subtype":"compact_boundary"}`

func used(t *testing.T, tool string, input map[string]string) string {
	t.Helper()
	data, err := json.Marshal(input)
	hooktest.Must(t, err)
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"` + tool + `","input":` + string(data) + `}]}}`
}

func shellUse(t *testing.T, command string) string {
	t.Helper()
	return used(t, "Bash", map[string]string{"command": command})
}

func opened(t *testing.T, name string) string {
	t.Helper()
	return used(t, "Read", map[string]string{"file_path": "/x/.skills/" + name})
}

func ask(t *testing.T, root string, call map[string]string, transcript ...string) bool {
	t.Helper()
	hooktest.Put(t, root, "talk.jsonl", strings.Join(append(transcript, ""), "\n"))
	call["cwd"], call["session_id"], call["transcript_path"] = root, "one", filepath.Join(root, "talk.jsonl")
	return strings.Contains(hooktest.Ask(t, Run, hook.Claude, call), `"deny"`)
}

func edit(name string) map[string]string {
	return map[string]string{"tool_name": "Edit", "file_path": name}
}

func bash(command string) map[string]string {
	return map[string]string{"tool_name": "Bash", "command": command}
}

func TestRulesMustBeOpened(t *testing.T) {
	server, screen := opened(t, "backend-engineering-standard/rules/db-set-based-queries.md"), opened(t, "frontend-engineering-standard/SKILL.md")
	testRule := opened(t, "agentic-engineering-standard/rules/process-tdd-decisions.md")
	const service, test = "src/api/a.ts", "tests/unit/a.test.ts"
	cases := []struct {
		name       string
		transcript []string
		call       map[string]string
		denied     bool
	}{
		{"nothing opened", nil, edit(service), true},
		{"server rules opened", []string{server}, edit(service), false},
		{"opened before a compaction", []string{server, boundary}, edit(service), false},
		{"opened from the shell", []string{used(t, "Bash", map[string]string{"command": "cat .skills/backend-engineering-standard/rules/db-*.md"})}, edit(service), false},
		{"opened with braces", []string{shellUse(t, "cat .skills/backend-engineering-standard/rules/{db-locks,api-contracts}.md")}, edit(service), false},
		{"test rules opened with braces", []string{shellUse(t, "cat .skills/backend-engineering-standard/rules/{db-locks,test-backend-matrix}.md")}, edit(test), false},
		{"test rules opened with a star", []string{shellUse(t, "cat .skills/backend-engineering-standard/rules/*test*.md")}, edit(test), false},
		{"every rule opened with a star", []string{shellUse(t, "cat .skills/agentic-engineering-standard/rules/*.md")}, edit(test), false},
		{"other rules opened with a star", []string{shellUse(t, "cat .skills/backend-engineering-standard/rules/db-*.md")}, edit(test), true},
		{"other rules opened with braces", []string{shellUse(t, "cat .skills/backend-engineering-standard/rules/{db-locks,api-contracts}.md")}, edit(test), true},
		{"test rules opened through an unknown folder", []string{shellUse(t, "head -50 $R/process-tdd-decisions.md")}, edit(test), false},
		{"opened as a skill", []string{used(t, "Skill", map[string]string{"skill": "backend-engineering-standard"})}, edit(service), false},
		{"opened in antigravity", []string{`{"type":"PLANNER_RESPONSE","source":"MODEL","tool_calls":[{"name":"read_file","args":{"Path":"/x/.skills/backend-engineering-standard/SKILL.md"}}]}`}, edit(service), false},
		{"only named in a document", []string{used(t, "Write", map[string]string{"file_path": "a.md", "content": "backend-engineering-standard/rules/a.md"})}, edit(service), true},
		{"only named in a heredoc", []string{shellUse(t, "cat > a.md <<'E'\nbackend-engineering-standard/rules/a.md\nE")}, edit(service), true},
		{"only named in a commit", []string{shellUse(t, "git add backend-engineering-standard/rules/a.md && git commit -m 'docs: backend-engineering-standard/rules/a.md'")}, edit(service), true},
		{"only listed", []string{shellUse(t, "ls .skills/backend-engineering-standard/rules/")}, edit(service), true},
		{"only searched for by name", []string{used(t, "Grep", map[string]string{"pattern": "backend-engineering-standard/rules/", "path": "docs"})}, edit(service), true},
		{"only found by name", []string{used(t, "Glob", map[string]string{"pattern": ".skills/backend-engineering-standard/**", "path": ".skills/backend-engineering-standard"})}, edit(service), true},
		{"read after a change of folder", []string{shellUse(t, "cd .skills/backend-engineering-standard && sed -n 1,80p rules/db-locks.md | head")}, edit(service), false},
		{"read through a variable", []string{shellUse(t, "R=.skills/backend-engineering-standard/rules; head -50 $R/db-locks.md")}, edit(service), false},
		{"read in a loop", []string{shellUse(t, "for f in a b; do cat .skills/backend-engineering-standard/rules/$f.md; done")}, edit(service), false},
		{"searched in a rule file", []string{shellUse(t, "grep -n 'lock' .skills/backend-engineering-standard/rules/db-locks.md")}, edit(service), false},
		{"only named to a subagent", []string{used(t, "Agent", map[string]string{"prompt": "read backend-engineering-standard/SKILL.md"})}, edit(service), true},
		{"UI rules do not cover the server", []string{screen}, edit(service), true},
		{"UI rules opened", []string{screen}, edit("src/components/a.tsx"), false},
		{"server rules do not cover tests", []string{server}, edit(test), true},
		{"test rules opened", []string{testRule}, edit(test), false},
		{"any rule covers other code", []string{testRule}, edit("src/a.ts"), false},
		{"other code without rules", nil, edit("src/a.ts"), true},
		{"a CI workflow", nil, edit(".github/workflows/verify.yml"), true},
		{"another settings file", nil, edit("config/app.yml"), false},
		{"a document", nil, edit("README.md"), false},
		{"reading", nil, map[string]string{"tool_name": "Read", "file_path": "src/a.ts"}, false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			root := hooktest.Repo(t, nil)
			if got := ask(t, root, item.call, item.transcript...); got != item.denied {
				t.Errorf("wanted %v", item.denied)
			}
			if ask(t, root, item.call, item.transcript...) {
				t.Error("the same edit is stopped twice")
			}
		})
	}
}

func TestShellWrites(t *testing.T) {
	outside := t.TempDir()
	clone := hooktest.Repo(t, map[string]string{"src/a.ts": "x\n"})
	script := func(body string) string {
		return "python3 - <<'E'\n" + body + "\nE"
	}
	for command, denied := range map[string]bool{
		"echo x > src/a.ts":                                                 true,
		"echo x > .github/workflows/verify.yml":                             true,
		"sed -i 's/x/y/' src/a.ts":                                          true,
		"cd src && echo x > b.ts":                                           true,
		script("open('src/a.ts', 'w').write('x')"):                          true,
		script("edit(\"src/a.ts\", 'x')\nopen(p, 'w').write(t)"):            true,
		"node -e 'require(\"fs\").writeFileSync(`src/a.ts`, 1)'":            true,
		script("open('styles.less', 'w').write('x')"):                       true,
		script("open('notes.md', 'w').write('see `src/a.ts`, src/a.ts:3')"): false,
		script("open('notes.md', 'w').write('x')\nassert.Less(t, a, b)"):    false,
		"awk '$1 > 3' src/a.ts | grep x":                                    false,
		"cp src/a.ts /tmp/a.ts":                                             false,
		"git add src/a.ts && git commit -m x":                               false,
		"cat > $WORK/a.ts <<'E'\nx\nE":                                      false,
		"cd " + outside + " && echo x > a.cjs":                              false,
		"cd " + clone + " && echo x > src/a.ts":                             false,
		"echo x > " + clone + "/src/a.ts":                                   false,
	} {
		t.Setenv("HOME", t.TempDir())
		root := hooktest.Repo(t, map[string]string{"src/a.ts": "x\n"})
		if got := ask(t, root, bash(command)); got != denied {
			t.Errorf("%s: wanted %v", command, denied)
		}
	}
}

func TestScratchFolders(t *testing.T) {
	outside := t.TempDir()
	for _, folder := range []string{outside + "/", outside} {
		t.Setenv("TMPDIR", folder)
		if !isScratch(outside + "/clone") {
			t.Errorf("TMPDIR=%s: a clone in it is scratch", folder)
		}
	}
	for folder, want := range map[string]bool{"/tmp/clone": true, "/private/tmp/clone": true, "/home/x/tmp/clone": false, "/tmpfiles/clone": false} {
		if isScratch(folder) != want {
			t.Errorf("%s: wanted %v", folder, want)
		}
	}
}

func TestOneStopForEachArea(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := hooktest.Repo(t, nil)
	count := 0
	for _, name := range []string{"src/api/a.ts", "src/api/b.ts", "src/x.ts", "src/components/a.tsx", "src/components/b.tsx"} {
		if ask(t, root, edit(name), boundary) {
			count++
		}
	}
	if count != 2 {
		t.Errorf("%d stops for two areas", count)
	}
}

func TestStopNamesTheRules(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := hooktest.Repo(t, nil)
	got := hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Write", "file_path": "tests/api/a.test.ts", "cwd": root, "session_id": "one"})
	now, later, _ := strings.Cut(got, "If the task also touches")
	for _, name := range []string{"process-fast-gates-safety.md", "process-tdd-decisions.md", "backend-engineering-standard/SKILL.md"} {
		if !strings.Contains(now, name) {
			t.Errorf("missing %q in %q", name, now)
		}
	}
	if strings.Contains(now, "frontend") || !strings.Contains(later, "frontend-engineering-standard/SKILL.md") {
		t.Errorf("the UI rules are only for later: %q", got)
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
