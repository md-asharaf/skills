package inspect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

const (
	boundary  = `{"type":"system","subtype":"compact_boundary"}`
	standards = ".skills/"
	server    = "backend-engineering-standard/rules/"
	screen    = "frontend-engineering-standard/rules/"
	process   = "agentic-engineering-standard/rules/"
	service   = "src/api/a.ts"
	test      = "tests/unit/a.test.ts"
)

var ruleFiles = []string{
	server + "api-contracts.md", server + "db-locks.md", server + "test-matrix.md", screen + "ui-copy.md", screen + "ui-states.md",
	process + "code-invariants.md", process + "process-fast-gates-safety.md", process + "process-tdd-decisions.md", process + "process-git-memory.md",
}

func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := hooktest.Repo(t, files)
	for _, name := range ruleFiles {
		hooktest.Put(t, root, standards+name, "x\n")
	}
	return root
}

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

func opened(t *testing.T, names ...string) string {
	t.Helper()
	var lines []string
	for _, name := range names {
		lines = append(lines, used(t, "Read", map[string]string{"file_path": "/x/.skills/" + name}))
	}
	return strings.Join(lines, "\n")
}

func numbered(id, command string) string {
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"` + command + `"}}]}}`
}

func cutOff(id string) string {
	return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"<persisted-output>\nOutput too large"}]}}`
}

func answer(t *testing.T, root string, call map[string]string, transcript ...string) string {
	t.Helper()
	hooktest.Put(t, root, "talk.jsonl", strings.Join(append(transcript, ""), "\n"))
	call["cwd"], call["session_id"], call["transcript_path"] = root, "one", filepath.Join(root, "talk.jsonl")
	return hooktest.Ask(t, Run, hook.Claude, call)
}

func ask(t *testing.T, root string, call map[string]string, transcript ...string) bool {
	t.Helper()
	return strings.Contains(answer(t, root, call, transcript...), `"deny"`)
}

func edit(name string) map[string]string {
	return map[string]string{"tool_name": "Edit", "file_path": name}
}

func bash(command string) map[string]string {
	return map[string]string{"tool_name": "Bash", "command": command}
}

func TestRulesMustBeOpened(t *testing.T) {
	code := opened(t, process+"code-invariants.md")
	serverRules := opened(t, server+"api-contracts.md", server+"db-locks.md", server+"test-matrix.md")
	testRules := opened(t, process+"process-fast-gates-safety.md", process+"process-tdd-decisions.md")
	const backend = "cat .skills/backend-engineering-standard/rules/"
	cases := []struct {
		name       string
		transcript []string
		call       map[string]string
		denied     bool
	}{
		{"nothing opened", nil, edit(service), true},
		{"all server rules opened", []string{code, serverRules}, edit(service), false},
		{"one server rule missing", []string{code, opened(t, server+"api-contracts.md", server+"db-locks.md")}, edit(service), true},
		{"only the index opened", []string{code, opened(t, "backend-engineering-standard/SKILL.md")}, edit(service), true},
		{"only the skill loaded", []string{code, used(t, "Skill", map[string]string{"skill": "backend-engineering-standard"})}, edit(service), true},
		{"code rules missing", []string{serverRules}, edit(service), true},
		{"opened before a compaction", []string{code, serverRules, boundary}, edit(service), true},
		{"opened after a compaction", []string{boundary, code, serverRules}, edit(service), false},
		{"opened with a star", []string{code, shellUse(t, backend+"*.md")}, edit(service), false},
		{"opened with a star for every file", []string{code, shellUse(t, "cd .skills/backend-engineering-standard/rules && cat *")}, edit(service), false},
		{"opened from an unknown folder", []string{code, shellUse(t, "cat $SKILLS/backend-engineering-standard/rules/*.md")}, edit(service), false},
		{"another area from an unknown folder", []string{code, shellUse(t, "cat $SKILLS/frontend-engineering-standard/rules/*.md")}, edit(service), true},
		{"every file of an unknown folder", []string{code, shellUse(t, "cat $SKILLS/*.md; ls rules")}, edit(service), true},
		{"listed for a script", []string{code, shellUse(t, "ls .skills/backend-engineering-standard/rules/*.md | awk '{print $1}'")}, edit(service), true},
		{"cut off", []string{code, numbered("a", backend+"*.md"), cutOff("a")}, edit(service), true},
		{"another output cut off", []string{code, numbered("a", backend+"*.md"), cutOff("b")}, edit(service), false},
		{"opened by other names", []string{code, shellUse(t, "for f in *; do cat docs/$f; done; ls rules")}, edit(service), true},
		{"some opened with a star", []string{code, shellUse(t, backend+"db-*.md")}, edit(service), true},
		{"opened with braces", []string{code, shellUse(t, backend+"{api-contracts,db-locks,test-matrix}.md")}, edit(service), false},
		{"opened with first letters", []string{code, shellUse(t, backend+"[ad]*.md && "+backend+"{t,x}*.md")}, edit(service), false},
		{"opened after a change of folder", []string{code, shellUse(t, "cd .skills/backend-engineering-standard && sed -n 1,80p rules/*.md | head")}, edit(service), false},
		{"opened through a variable", []string{code, shellUse(t, "R=.skills/backend-engineering-standard/rules; head -50 $R/api-contracts.md $R/db-locks.md $R/test-matrix.md")}, edit(service), false},
		{"opened in a loop over names", []string{code, shellUse(t, "for f in api-contracts db-locks test-matrix; do cat .skills/backend-engineering-standard/rules/$f.md; done")}, edit(service), false},
		{"some opened in a loop", []string{code, shellUse(t, "for f in api-contracts db-locks; do cat .skills/backend-engineering-standard/rules/$f.md; done")}, edit(service), true},
		{"opened in a loop over files", []string{code, shellUse(t, "for f in .skills/backend-engineering-standard/rules/*.md; do cat \"$f\"; done")}, edit(service), false},
		{"opened in antigravity", []string{`{"type":"PLANNER_RESPONSE","source":"MODEL","tool_calls":[{"name":"read_file","args":{"Path":"/x/.skills/` + process + `code-invariants.md"}}]}`}, edit("src/a.ts"), false},
		{"only named in a document", []string{used(t, "Write", map[string]string{"file_path": "a.md", "content": process + "code-invariants.md"})}, edit("src/a.ts"), true},
		{"only named in a heredoc", []string{shellUse(t, "cat > a.md <<'E'\n"+process+"code-invariants.md\nE")}, edit("src/a.ts"), true},
		{"only named in a commit", []string{shellUse(t, "git add "+process+"code-invariants.md && git commit -m 'docs: "+process+"code-invariants.md'")}, edit("src/a.ts"), true},
		{"only listed", []string{shellUse(t, "ls .skills/"+process+"*.md")}, edit("src/a.ts"), true},
		{"only searched", []string{shellUse(t, "grep -n lock .skills/"+process+"code-invariants.md")}, edit("src/a.ts"), true},
		{"only searched for by name", []string{used(t, "Grep", map[string]string{"pattern": process, "path": "docs"})}, edit("src/a.ts"), true},
		{"only searched with a tool", []string{used(t, "Grep", map[string]string{"pattern": "lock", "path": ".skills/" + process + "code-invariants.md"})}, edit("src/a.ts"), true},
		{"only named to a subagent", []string{used(t, "Agent", map[string]string{"prompt": "read " + process + "code-invariants.md"})}, edit("src/a.ts"), true},
		{"UI rules do not cover the server", []string{code, opened(t, screen+"ui-copy.md", screen+"ui-states.md")}, edit(service), true},
		{"UI rules opened", []string{code, opened(t, screen+"ui-copy.md", screen+"ui-states.md")}, edit("src/components/a.tsx"), false},
		{"server rules do not cover tests", []string{code, serverRules}, edit(test), true},
		{"test rules opened", []string{code, testRules}, edit(test), false},
		{"one test rule opened", []string{code, opened(t, process+"process-tdd-decisions.md")}, edit(test), true},
		{"code rules cover other code", []string{code}, edit("src/a.ts"), false},
		{"other code without rules", nil, edit("src/a.ts"), true},
		{"a CI workflow", nil, edit(".github/workflows/verify.yml"), true},
		{"a CI workflow needs no code rules", []string{testRules}, edit(".github/workflows/verify.yml"), false},
		{"another settings file", nil, edit("config/app.yml"), false},
		{"a document", nil, edit("README.md"), false},
		{"reading", nil, map[string]string{"tool_name": "Read", "file_path": "src/a.ts"}, false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			root := repo(t, nil)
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
		root := repo(t, map[string]string{"src/a.ts": "x\n"})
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

func TestOneStopForEachAreaAndCompaction(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := repo(t, nil)
	count := func(transcript ...string) int {
		stops := 0
		for _, name := range []string{service, "src/api/b.ts", "src/x.ts", "src/components/a.tsx", "src/components/b.tsx"} {
			if ask(t, root, edit(name), transcript...) {
				stops++
			}
		}
		return stops
	}
	if got := count(); got != 2 {
		t.Errorf("%d stops for two areas", got)
	}
	if got := count(boundary); got != 2 {
		t.Errorf("%d stops for two areas after a compaction", got)
	}
	if got := count(boundary); got != 0 {
		t.Errorf("%d more stops after the same compaction", got)
	}
}

func TestSubagentsReadForThemselves(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := repo(t, nil)
	rules := opened(t, process+"code-invariants.md")
	as := func(agent string) map[string]string {
		call := edit("src/a.ts")
		call["agent_id"] = agent
		return call
	}
	hooktest.Put(t, root, "talk/subagents/agent-reader.jsonl", rules+"\n")
	hooktest.Put(t, root, "talk/subagents/agent-writer.jsonl", "")
	if ask(t, root, as("reader")) {
		t.Error("a subagent that opened the rules is stopped")
	}
	if !ask(t, root, as("writer"), rules) || !ask(t, root, as("unknown"), rules) {
		t.Error("what the main session opened is not in the context of a subagent")
	}
	if ask(t, root, as("writer"), rules) {
		t.Error("the same subagent is stopped twice")
	}
	if !ask(t, root, edit("src/a.ts")) {
		t.Error("the stop of a subagent does not count for the main session")
	}
}

func TestStopNamesWhatIsMissing(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := repo(t, nil)
	got := answer(t, root, edit("tests/api/a.test.ts"), opened(t, server+"db-locks.md"))
	now, later, _ := strings.Cut(got, "If the task also touches")
	for _, want := range []string{standards + server, "api-contracts.md", "test-matrix.md", standards + process, "code-invariants.md", "process-fast-gates-safety.md", "process-tdd-decisions.md"} {
		if !strings.Contains(now, want) {
			t.Errorf("missing %q in %q", want, now)
		}
	}
	if strings.Contains(now, "db-locks.md") || strings.Contains(now, "process-git-memory.md") {
		t.Errorf("only what is missing: %q", now)
	}
	if strings.Contains(now, "frontend") || !strings.Contains(later, screen+"*.md") {
		t.Errorf("the UI rules are only for later: %q", got)
	}
}

func TestSidesComeFromTheProject(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := repo(t, map[string]string{"go.mod": "module a\nrequire github.com/gin-gonic/gin v1\n"})
	got := answer(t, root, edit("internal/domain/pricing.go"))
	if !strings.Contains(got, server) || strings.Contains(got, screen) {
		t.Errorf("a server in Go without a UI: %q", got)
	}
}

func TestRulesOutsideTheProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SKILLS_SOURCE", "")
	root := hooktest.Repo(t, nil)
	if ask(t, root, edit(service)) {
		t.Error("nothing can be opened without the standards")
	}
	shared := filepath.Join(home, "coding", "skills")
	for _, name := range ruleFiles {
		hooktest.Put(t, shared, name, "x\n")
	}
	if got := answer(t, root, edit(service)); !strings.Contains(got, filepath.Join(shared, server)) {
		t.Errorf("a project without a link gets the full path: %q", got)
	}
}

func TestAreasAreSmallEnoughToRead(t *testing.T) {
	const shown = 30_000
	sizes := map[string]int{}
	for area := range areaRules {
		for _, name := range filesOf("../../../../..", area) {
			info, err := os.Stat(filepath.Join("../../../../..", name))
			hooktest.Must(t, err)
			sizes[name] = int(info.Size())
		}
		if len(filesOf("../../../../..", area)) == 0 {
			t.Errorf("%s: no rule files", area)
		}
	}
	total := 0
	for range filesPerCall {
		largest := ""
		for name, size := range sizes {
			if size > sizes[largest] {
				largest = name
			}
		}
		total += sizes[largest]
		delete(sizes, largest)
	}
	if total >= shown {
		t.Errorf("the %d largest files have %d characters; more than %d are cut off", filesPerCall, total, shown)
	}
}

func TestTestAndPipelineFiles(t *testing.T) {
	for name, want := range map[string]bool{
		"internal/a_test.go": true, "test_login.py": true, "app/conftest.py": true, "spec/models/user.rb": true, ".gitlab-ci.yml": true,
		"scripts/gates.sh": true, "web/e2e/login.ts": true, "src/latest/a.ts": false, "docs/api-spec/a.ts": false, "src/contest.py": false, "src/a.ts": false,
	} {
		if got := testFile.MatchString(name); got != want {
			t.Errorf("%s: wanted %v", name, want)
		}
	}
}
