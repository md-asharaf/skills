package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/project"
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
		{files{"tool.mts": "x\n"}, "light", "a library or tool"},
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
			[]string{".claude", ".agents/skills", ".agents/agents", ".agents/rules", ".agents/hooks.json", ".codex", "GEMINI.md", ".github"}},
		{"ui for antigravity", files{"package.json": next}, []string{"--level", "full", "--cli", "antigravity"},
			[]string{".agents/rules/frontend-ui.md", ".agents/rules/tests.md"}, []string{".agents/rules/backend-api.md", "CLAUDE.md"}},
		{"api for antigravity", files{"apps/api/package.json": express}, []string{"--level", "full", "--cli", "agy"},
			[]string{"GEMINI.md", "apps/api/AGENTS.md", ".agents/hooks.json", ".agents/rules/backend-data.md", ".agents/rules/tests.md"},
			[]string{"CLAUDE.md", "apps/api/CLAUDE.md", ".claude"}},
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
	for _, name := range []string{"GEMINI.md", ".github/copilot-instructions.md"} {
		wants(t, text(t, root, name), "backend-engineering-standard/SKILL.md", "frontend-engineering-standard/SKILL.md", "monorepo-engineering-standard/SKILL.md", "HARD-RULES.md", "REVIEW.md")
	}
	wants(t, text(t, root, "apps/api/CLAUDE.md"), "# Mine", "kept", "../../.skills/backend-engineering-standard/SKILL.md")
	wants(t, text(t, root, "AGENTS.md"), "Vertical slice", "Screen with 5 async view states")
	wants(t, text(t, root, "CLAUDE.md"), "Before changing the workspace, packages or pipeline, read the index `.skills/monorepo-engineering-standard/SKILL.md`")
	refuses(t, text(t, root, "apps/web/AGENTS.md"), "backend-engineering-standard")
}

func TestOnlyServerGuidesAskForStructure(t *testing.T) {
	prepare(t)
	questions := []string{"Names of file kinds and published views", "Order in which tables are locked", "Shared layer and technical connections"}
	server := hooktest.Repo(t, files{"package.json": express})
	setUp(t, server, "--level", "full", "--cli", "claude")
	wants(t, text(t, server, "AGENTS.md"), questions...)
	screen := hooktest.Repo(t, files{"package.json": next})
	setUp(t, screen, "--level", "full", "--cli", "claude")
	refuses(t, text(t, screen, "AGENTS.md"), questions...)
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

func TestCreatedGateRunsTheRuleCheck(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"src/a.py": "x = 1\n"})
	setUp(t, root, "--level", "full", "--cli", "claude")
	if strings.Count(text(t, root, gatesFile), "go run -C "+ruleChecker+" .") != 2 {
		t.Error("the created gate must run the rule check at commit and in CI")
	}
}

func TestUnknownSavedToolIsSkipped(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"run.sh": "x\n", ".agents/clis": "claude\nantigravity\ncursor\n"})
	code, output := setUp(t, root, "--level", "light")
	if code != 0 || !strings.Contains(output, "clis: claude,antigravity)") {
		t.Errorf("a saved tool that is not supported must be skipped: %d %s", code, output)
	}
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

func TestCreatedHooksRefuseAPush(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"package.json": express})
	program := filepath.Join(os.Getenv("AGENT_MANAGED_DIR"), "bin", "agent-standards")
	if output, err := exec.Command("go", "build", "-o", program, "agent-standards/cmd/agent-standards").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	if log := filepath.Join(os.Getenv("HOME"), ".local", "state", "agent-guard"); !RefusesPush() || project.Exists(log) {
		t.Error("the probe must be refused and stay out of the owner's log")
	}
	setUp(t, root, "--level", "full", "--cli", "antigravity")
	tried := 0
	for line := range strings.Lines(text(t, root, antigravityHooks)) {
		if !strings.Contains(line, " guard --cli=") {
			continue
		}
		tried++
		_, call, _ := strings.Cut(line, `"command": "`)
		call, _, _ = strings.Cut(call, `",`)
		command := exec.Command("/bin/sh", "-c", strings.NewReplacer(`\"`, `"`, "/etc/claude-code", os.Getenv("AGENT_MANAGED_DIR")).Replace(call))
		command.Stdin = strings.NewReader(`{"cwd":"` + root + `","toolCall":{"name":"run_command","args":{"CommandLine":"git push"}}}`)
		answer, err := command.Output()
		hooktest.Must(t, err)
		if !strings.Contains(string(answer), "deny") {
			t.Errorf("%s must refuse git push: %s", call, answer)
		}
	}
	if tried == 0 {
		t.Error("the created hooks have no guard")
	}
}
