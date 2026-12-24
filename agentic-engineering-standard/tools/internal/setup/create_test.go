package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

func TestLevelIsAsked(t *testing.T) {
	prepare(t)
	cases := []struct {
		files  files
		level  string
		reason string
	}{
		{files{"README.md": "x\n"}, "light", "notes"},
		{files{"run.sh": "x\n"}, "light", "script"},
		{files{"main.tf": "x\n"}, "light", "infrastructure"},
		{files{"requirements.txt": "fastapi\n"}, "full", "server"},
		{files{"package.json": next}, "full", "UI"},
	}
	for _, item := range cases {
		root := hooktest.Repo(t, item.files)
		before := visible(t, root)
		for _, args := range [][]string{nil, {"--check"}} {
			code, output := setUp(t, root, args...)
			wants(t, output, "Suggested level: "+item.level, item.reason)
			if code != 1 || visible(t, root) != before {
				t.Errorf("%v: code %d, files %s", item.files, code, visible(t, root))
			}
		}
	}
	root := hooktest.Repo(t, files{"requirements.txt": "fastapi\n"})
	hooktest.Commit(t, root)
	hooktest.Git(t, root, "config", "user.email", "me@example.com")
	_, output := setUp(t, root)
	wants(t, output, "Suggested level: client")
}

func TestOnlyWhatIsNeeded(t *testing.T) {
	prepare(t)
	server := files{"go.mod": "module a\n", "cmd/api/main.go": "package main\n\nvar s = http.NewServeMux()\n"}
	cases := []struct {
		name            string
		files           files
		args            []string
		present, absent []string
	}{
		{"server for claude", server, []string{"--level", "full", "--cli", "claude"},
			[]string{".skills", "AGENTS.md", "CLAUDE.md", "TASK.md", "scripts/checks/rules/run.go", "scripts/checks/semgrep.yml", ".git/hooks/pre-commit", ".git/hooks/commit-msg"},
			[]string{".claude", ".agents/skills", ".agents/agents", ".agents/rules", ".agents/hooks.json", ".cursor", ".codex", "GEMINI.md", ".github", "scripts/checks/check-rules.py"}},
		{"ui for cursor", files{"package.json": next}, []string{"--level", "full", "--cli", "cursor"},
			[]string{".cursor/rules/frontend-ui.mdc", ".cursor/hooks.json", ".cursor/rules/standards.mdc", ".cursor/rules/tests.mdc"},
			[]string{".cursor/rules/backend-api.mdc", ".cursor/skills", "CLAUDE.md", "GEMINI.md", ".agents/rules"}},
		{"api for antigravity", files{"apps/api/package.json": express}, []string{"--level", "full", "--cli", "agy"},
			[]string{"GEMINI.md", "apps/api/AGENTS.md", ".agents/hooks.json", ".agents/rules/backend-data.md", ".agents/rules/tests.md"},
			[]string{"CLAUDE.md", "apps/api/CLAUDE.md", ".cursor", ".claude"}},
		{"script at light", files{"run.sh": "x\n"}, []string{"--level", "light", "--cli", "claude"},
			[]string{"AGENTS.md", "agent-setup.json", ".git/hooks/pre-commit"},
			[]string{"TASK.md", "docs", "scripts", "cspell.json", ".git/hooks/commit-msg"}},
		{"no rule fits", files{"run.sh": "x\n"}, []string{"--level", "full", "--cli", "claude"}, []string{"scripts/gates.sh"}, []string{"scripts/checks/semgrep.yml"}},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			root := hooktest.Repo(t, item.files)
			if code, output := setUp(t, root, item.args...); code != 0 {
				t.Fatal(output)
			}
			for _, name := range item.present {
				if !has(root, name) {
					t.Errorf("missing %s", name)
				}
			}
			for _, name := range item.absent {
				if has(root, name) {
					t.Errorf("not needed: %s", name)
				}
			}
			refuses(t, text(t, root, ".gitignore"), ".codex", ".claude", ".github")
			hooktest.Must(t, os.RemoveAll(filepath.Join(root, "docs", "designs")))
			setUp(t, root)
			if _, output := setUp(t, root); section(output, "Created") != "0):" {
				t.Errorf("a second run must create nothing: %s", output)
			}
		})
	}
}

func TestSemgrepRulesFit(t *testing.T) {
	prepare(t)
	cases := []struct {
		files            files
		wanted, unwanted string
	}{
		{files{"requirements.txt": "fastapi\n"}, "id: py-sql-fstring-injection", "id: ts-"},
		{files{"package.json": express}, "id: ts-no-sql-string-interpolation", "id: ui-"},
		{files{"package.json": next}, "id: ui-prefer-shared-controls", "id: ts-"},
		{files{"package.json": next}, "id: ui-prefer-shared-controls", "id: idempotency"},
	}
	for _, item := range cases {
		root := hooktest.Repo(t, item.files)
		setUp(t, root, "--level", "full", "--cli", "claude")
		body := text(t, root, "scripts/checks/semgrep.yml")
		wants(t, body, "rules:\n", item.wanted)
		refuses(t, body, item.unwanted)
	}
}

func TestClientStaysHidden(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"package.json": express, ".github/copilot-instructions.md": "theirs\n"})
	hooktest.Commit(t, root)
	code, output := setUp(t, root, "--level", "client", "--cli", "all")
	if code != 0 || visible(t, root) != "" || text(t, root, ".github/copilot-instructions.md") != "theirs\n" {
		t.Errorf("client setup must stay hidden: %s %s", visible(t, root), output)
	}
	if code, output := setUp(t, root, "--check"); code != 0 {
		t.Error(output)
	}
	copied := filepath.Join(t.TempDir(), "a copy")
	hooktest.Git(t, root, "worktree", "add", "-q", "-b", "copy", copied)
	setUp(t, copied)
	if code, output := setUp(t, copied, "--check"); code != 0 || visible(t, copied) != "" {
		t.Errorf("worktree: %s %s", visible(t, copied), output)
	}
}

func TestSavedLevelIsKept(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"TASK.md": "x\n", "docs/AUDIT_BACKLOG.md": "x\n"})
	if code, output := setUp(t, root, "--level", "client"); code != 2 || has(root, ".agents/setup.json") {
		t.Errorf("a full project must not be lowered: %s", output)
	}
	for body, args := range map[string][]string{`{"level":"full"}`: {"--level", "light"}, `{"checks": "make",}`: {"--level", "full"}} {
		hooktest.Put(t, root, "agent-setup.json", body)
		if code, _ := setUp(t, root, args...); code != 2 || text(t, root, "agent-setup.json") != body {
			t.Errorf("%s must be kept", body)
		}
	}
	for _, args := range [][]string{{"--level", "wrong"}, {"--cli", "unknown"}, {"--other"}} {
		if code, _ := setUp(t, root, args...); code != 2 {
			t.Errorf("%v must be refused", args)
		}
	}
}

func TestGuidesPointToTheStandards(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"pnpm-workspace.yaml": "x\n", "apps/api/package.json": express, "apps/web/package.json": next, "apps/api/CLAUDE.md": "# Mine\n\nkept\n"})
	setUp(t, root, "--level", "full", "--cli", "all")
	for _, name := range []string{"GEMINI.md", ".github/copilot-instructions.md", ".cursor/rules/standards.mdc"} {
		wants(t, text(t, root, name), "backend-engineering-standard/SKILL.md", "frontend-engineering-standard/SKILL.md", "monorepo-engineering-standard/SKILL.md", "HARD-RULES.md", "REVIEW.md")
	}
	wants(t, text(t, root, "apps/api/CLAUDE.md"), "# Mine", "kept", "../../.skills/backend-engineering-standard/SKILL.md")
	wants(t, text(t, root, "AGENTS.md"), "Vertical slice", "Screen with 5 async view states")
	wants(t, text(t, root, "CLAUDE.md"), "monorepo-engineering-standard")
	refuses(t, text(t, root, "apps/web/AGENTS.md"), "backend-engineering-standard")
}

func TestOldProblemsAreRecorded(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"src/a.py": "# old\nx = 1\n"})
	_, output := setUp(t, root, "--level", "full", "--cli", "claude")
	wants(t, section(output, "Owner actions"), "recorded 1 existing problem(s) in 1 file(s)")
	root = hooktest.Repo(t, files{"src/a.py": "# old\nx = 1\n"})
	setUp(t, root, "--level", "light", "--cli", "claude")
	hooktest.Put(t, root, "agent-setup.json", `{"level":"full"}`)
	_, output = setUp(t, root)
	wants(t, section(output, "Owner actions"), "--record-known")
	if has(root, knownList) {
		t.Error("problems of a project in use must not be hidden")
	}
}

func TestCopiedRuleCheckRuns(t *testing.T) {
	prepare(t)
	t.Setenv("GOFLAGS", "-mod=mod")
	root := hooktest.Repo(t, files{"src/a.py": "x = 1\n"})
	setUp(t, root, "--level", "full", "--cli", "claude")
	hooktest.Put(t, root, "src/b.py", "# note\ny = 1\n")
	command := exec.Command("go", "run", "-C", "scripts/checks/rules", ".", "--include-untracked", "../../..")
	command.Dir = root
	output, err := command.CombinedOutput()
	if err == nil {
		t.Error("the copied check must fail on a comment")
	}
	wants(t, string(output), "src/b.py:1 comment")
	refuses(t, string(output), "scripts/checks/rules")
}

func TestCreatedGateFindsItsRuleCheck(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{oldChecker: "x = 1\n"})
	setUp(t, root, "--level", "full", "--cli", "claude")
	if !strings.Contains(text(t, root, gatesFile), ruleChecker) || !has(root, ruleChecker+"/go.mod") {
		t.Error("a created gate needs the rule check it calls")
	}
}

func TestOldRuleCheckInUseIsNotDoubled(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{oldChecker: "x = 1\n", gatesFile: "python3 " + oldChecker + "\n"})
	_, output := setUp(t, root, "--level", "full", "--cli", "claude")
	if has(root, ruleChecker) {
		t.Error("a second rule check that nothing runs is not needed")
	}
	wants(t, section(output, "Owner actions"), "still uses the Python rule check")
}

func TestSeparateRepositories(t *testing.T) {
	prepare(t)
	folder := t.TempDir()
	for _, name := range []string{"one", "two"} {
		hooktest.Put(t, folder, name+"/a.sh", "x\n")
		hooktest.Git(t, filepath.Join(folder, name), "init", "-q")
	}
	_, output := setUp(t, folder, "--level", "light", "--cli", "claude")
	wants(t, output, "2 separate repositories: one two")
	if has(folder, ".skills") || !has(folder, "one/.skills") || !has(folder, "two/.skills") {
		t.Error("each repository is set up on its own")
	}
}

func TestSharedHooksFolderIsLeftAlone(t *testing.T) {
	prepare(t)
	shared := t.TempDir()
	root := hooktest.Repo(t, files{"tool.py": "x = 1\n"})
	hooktest.Git(t, root, "config", "core.hooksPath", shared)
	_, output := setUp(t, root, "--level", "light", "--cli", "claude")
	entries, err := os.ReadDir(shared)
	hooktest.Must(t, err)
	if len(entries) > 0 {
		t.Error("a shared hooks folder must not be written")
	}
	wants(t, section(output, "Still missing"), "secret scan before each commit")
}

func TestHooksMoveToTheProgram(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"package.json": express})
	setUp(t, root, "--level", "full", "--cli", "all")
	fresh := map[string]string{antigravityHooks: text(t, root, antigravityHooks), cursorHooks: text(t, root, cursorHooks)}
	old := `{"x":{"PreToolUse":[{"matcher":"a","hooks":[{"command":"python3 .skills/agentic-engineering-standard/enforcement/hooks/guard.py"}]}]}}`
	hooktest.Put(t, root, antigravityHooks, old)
	_, output := setUp(t, root)
	wants(t, section(output, "Still missing"), antigravityHooks+": calls the removed Python hooks", "install the managed layer")
	if text(t, root, antigravityHooks) != old {
		t.Fatal("the file must stay until the program is installed")
	}
	program := filepath.Join(os.Getenv("AGENT_MANAGED_DIR"), "bin", "agent-standards")
	build := exec.Command("go", "build", "-o", program, "agent-standards/cmd/agent-standards")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	_, output = setUp(t, root)
	wants(t, section(output, "Still missing"), antigravityHooks+": calls the removed Python hooks")
	for name, saved := range map[string]string{antigravityHooks: "testdata/old-antigravity-hooks.json", cursorHooks: "testdata/old-cursor-hooks.json"} {
		hooktest.Put(t, root, name, text(t, ".", saved))
	}
	_, output = setUp(t, root, "--check")
	wants(t, section(output, "Still missing"), "run setup")
	_, output = setUp(t, root, "--check", "--cli", "claude")
	wants(t, section(output, "Still missing"), cursorHooks+": calls the removed Python hooks", "--cli")
	setUp(t, root)
	for name, body := range fresh {
		if text(t, root, name) != body {
			t.Errorf("%s must move to the program", name)
		}
	}
	for name, pushed := range map[string]string{
		antigravityHooks: `{"cwd":"` + root + `","toolCall":{"name":"run_command","args":{"CommandLine":"git push"}}}`,
		cursorHooks:      `{"hook_event_name":"beforeShellExecution","command":"git push","workspace_roots":["` + root + `"]}`,
	} {
		for line := range strings.Lines(fresh[name]) {
			if !strings.Contains(line, " guard --cli=") {
				continue
			}
			_, call, _ := strings.Cut(line, `"command": "`)
			call, _, _ = strings.Cut(call, `",`)
			command := exec.Command("/bin/sh", "-c", strings.NewReplacer(`\"`, `"`, "/etc/claude-code", os.Getenv("AGENT_MANAGED_DIR")).Replace(call))
			command.Stdin = strings.NewReader(pushed)
			answer, err := command.Output()
			hooktest.Must(t, err)
			if !strings.Contains(string(answer), "deny") {
				t.Errorf("%s: %s must refuse git push: %s", name, call, answer)
			}
		}
	}
}
