package setup

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"agent-standards/internal/coverage"
	"agent-standards/internal/testing/hooktest"
)

func TestWorkingGatesPass(t *testing.T) {
	prepare(t)
	split := strings.Replace(strings.Replace(goodGate, "  ci)\n", "  static)\n    gitleaks git .\n", 1), "    npm test\n    ;;\nesac", "    ;;\n  runtime)\n    npm test\n    ;;\nesac", 1)
	runner := "case \"$1\" in\n  staged)\n    node scripts/verify-all.mts --staged\n    ;;\n  ci)\n    node scripts/verify-all.mts\n    ;;\nesac\n"
	cases := map[string]files{
		"only a typescript runner": {"scripts/gates.sh": runner},
		"only a javascript runner": {"scripts/gates.sh": strings.ReplaceAll(runner, ".mts", ".mjs")},
		"valid":                    nil,
		"bounded":                  {"scripts/gates.sh": strings.Replace(goodGate, "gitleaks git", "run_bounded scan gitleaks git", 1)},
		"split":                    {"scripts/gates.sh": split, ".github/workflows/ci.yml": "steps:\n  - run: scripts/gates.sh static\n  - run: scripts/gates.sh runtime\n"},
		"jenkins":                  {".github/workflows/ci.yml": "", "Jenkinsfile": "steps { sh 'gitleaks git .' }\nsteps { sh './scripts/gates.sh ci' }\n"},
		"typescript runner":        {"scripts/gates.sh": strings.ReplaceAll(goodGate, "npm test", "node scripts/verify-all.mts")},
		"own semgrep file":         {"scripts/checks/semgrep.yml": "rules:\n  - id: ours\n"},
	}
	for name, more := range cases {
		root := withHusky(t, more)
		code, output := setUp(t, root, "--check")
		if code != 0 {
			t.Errorf("%s: %s", name, output)
		}
		refuses(t, output, "Optional update")
	}
}

func TestBrokenGatesAreReported(t *testing.T) {
	prepare(t)
	cases := []struct {
		name  string
		files files
		wants []string
	}{
		{"inert", files{".husky/pre-commit": "exit 0\n", ".husky/commit-msg": "exit 0\n", ".github/workflows/ci.yml": "gitleaks\n", "scripts/gates.sh": "true\n"},
			[]string{"pre-commit hook does not run scripts/gates.sh staged", "commit-msg hook is inert", "CI does not run scripts/gates.sh ci", "missing staged or ci modes"}},
		{"only echoed", files{".husky/pre-commit": "echo 'scripts/gates.sh staged'\n", ".github/workflows/ci.yml": "steps:\n  - run: echo 'gitleaks git'\n  - run: echo 'scripts/gates.sh ci'\n", "scripts/gates.sh": "case $1 in\n  staged)\n    echo 'gitleaks git --staged'\n    ;;\n  ci)\n    echo x\n    ;;\nesac\n"},
			[]string{"staged mode does not run gitleaks git --staged", "pre-commit hook does not run", "CI does not run scripts/gates.sh ci", "CI does not run gitleaks git", "does not run the rule check", "does not run any test or toolchain gate"}},
		{"scan of staged files is no CI scan", files{".github/workflows/ci.yml": "steps:\n  - run: ./scripts/gates.sh ci\n"}, []string{"CI does not run gitleaks git"}},
		{"half a split", files{".github/workflows/ci.yml": "steps:\n  - run: gitleaks git .\n  - run: ./scripts/gates.sh static\n"}, []string{"CI does not run scripts/gates.sh ci"}},
		{"runner only shown", files{"scripts/gates.sh": strings.ReplaceAll(goodGate, "npm test", "cat scripts/verify-all.mts")}, []string{"does not run any test or toolchain gate"}},
		{"unfilled", files{"scripts/gates.sh": goodGate + "fill_in\n"}, []string{"unfilled gate placeholder"}},
		{"long task file", files{"TASK.md": strings.Repeat("x\n", 80)}, []string{"project rules or memory checks failed"}},
		{"incomplete guide", files{"AGENTS.md": "SPEC.md\n"}, []string{"AGENTS.md is missing required instruction"}},
	}
	for _, item := range cases {
		root := withHusky(t, item.files)
		code, output := setUp(t, root, "--check")
		if code != 1 {
			t.Errorf("%s must fail", item.name)
		}
		wants(t, section(output, "Still missing"), item.wants...)
	}
	root := withHusky(t, files{"scripts/gates.sh": strings.ReplaceAll(goodGate, "    npx cspell .\n", "")})
	code, output := setUp(t, root, "--check")
	if code != 0 {
		t.Error("spelling is a recommendation")
	}
	wants(t, section(output, "Recommended"), "scripts/gates.sh does not run cspell")
}

func TestOwnCheckCommand(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"agent-setup.json": `{"level":"full","checks":"make check"}`, "Makefile": "check:\n\ttrue\n", ".github/workflows/ci.yml": "steps:\n  - run: gitleaks git .\n  - run: make check\n"})
	setUp(t, root, "--cli", "claude")
	hook := text(t, root, ".git/hooks/pre-commit")
	wants(t, hook, "gitleaks git --staged")
	if has(root, "scripts/gates.sh") || !strings.HasSuffix(strings.TrimSpace(hook), "make check") {
		t.Errorf("an own command replaces gates.sh: %s", hook)
	}
	answerRules(t, root)
	if code, output := setUp(t, root, "--check"); code != 0 {
		t.Error(output)
	}
	hooktest.Put(t, root, ".git/hooks/pre-commit", "gitleaks git --staged .\n# make check\n")
	hooktest.Put(t, root, ".github/workflows/ci.yml", "steps:\n  - run: gitleaks git .\n")
	_, output := setUp(t, root, "--check")
	wants(t, section(output, "Still missing"), "pre-commit hook does not run `make check`", "CI does not run `make check`")
}

func TestSecretScanMustReallyRun(t *testing.T) {
	prepare(t)
	for name, body := range map[string]string{".pre-commit-config.yaml": "repos:\n  - hooks:\n      - id: gitleaks\n", "lefthook.yml": "run: gitleaks git --staged .\n"} {
		root := hooktest.Repo(t, files{name: body, ".git/hooks/pre-commit": "#!/bin/sh\n# pre-commit hook, not lefthook run\nnpm test\n"})
		allow(t, root, ".git/hooks/pre-commit")
		setUp(t, root, "--level", "client", "--cli", "claude")
		_, output := setUp(t, root, "--check")
		wants(t, section(output, "Still missing"), name+" is not installed")
		hooktest.Put(t, root, ".git/hooks/pre-commit", "exec pre-commit run\nlefthook run\n")
		if code, output := setUp(t, root, "--check"); code != 0 {
			t.Error(output)
		}
	}
	root := hooktest.Repo(t, files{"tool.py": "x = 1\n"})
	setUp(t, root, "--level", "light", "--cli", "claude")
	hooktest.Must(t, os.Chmod(root+"/.git/hooks/pre-commit", 0o644))
	_, output := setUp(t, root, "--check")
	wants(t, section(output, "Still missing"), "secret scan before each commit")
}

func TestClientHooksWithoutAScan(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"package.json": express, ".husky/pre-commit": "npm test\n", ".husky/_/pre-commit": "#!/bin/sh\n"})
	allow(t, root, ".husky/_/pre-commit")
	hooktest.Commit(t, root)
	hooktest.Git(t, root, "config", "core.hooksPath", ".husky/_")
	setUp(t, root, "--level", "client", "--cli", "claude")
	code, output := setUp(t, root, "--check")
	if code != 0 || visible(t, root) != "" {
		t.Errorf("the client's hooks leave no room for a hidden scan: %s", output)
	}
	wants(t, section(output, "Owner actions"), "No secret scan runs before a commit here", ".husky/pre-commit belongs to them", "gitleaks git --staged")
}

func TestClientHooksThatAreNotInstalled(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"package.json": express, "lefthook.yml": "pre-commit:\n  commands:\n    test:\n      run: npm test\n"})
	hooktest.Commit(t, root)
	setUp(t, root, "--level", "client", "--cli", "claude")
	code, output := setUp(t, root, "--check")
	if code == 0 || strings.Contains(output, "belongs to them") {
		t.Errorf("nothing runs before a commit here, so the check must stay red: %s", output)
	}
	wants(t, section(output, "Still missing"), "secret scan before each commit", "lefthook.yml is not installed in this copy")
}

func TestExceptionsAreShown(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"a.py": "x = 1\n", "scripts/checks/known-problems.json": `{"a.py":{"comment":2,"params":1,"duplication-partner":4}}`,
		"scripts/checks/rules-allow.txt": "# heading\n* comment\nsrc/a.py duplication # a generated client\nsrc/b.py duplication\nold/*\n"})
	setUp(t, root, "--level", "full", "--cli", "claude")
	_, output := setUp(t, root, "--check")
	wants(t, section(output, "Allowed exceptions"), "comment is off for every file", "duplication is off for 2 pattern(s), 1 without a reason", "every rule is off for 1 pattern(s), 1 without a reason", "3 old problem(s) are not reported: comment 2, params 1")
	wants(t, output, "Allowed exceptions (4):")
}

func TestANewMonthNeedsNoFile(t *testing.T) {
	prepare(t)
	root := withHusky(t, files{"docs/archive/COMPLETED_2020_01.md": "# Completed\n"})
	if code, output := setUp(t, root, "--check"); code != 0 {
		t.Error(output)
	}
	if names, err := os.ReadDir(root + "/docs/archive"); err != nil || len(names) != 1 {
		t.Errorf("no file for a month without finished work: %v %v", names, err)
	}
}

func TestSettings(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"a.py": "x = 1\n"})
	for body, problem := range map[string]string{`{"exceptions":{"nonsense":"x"}}`: "unknown exception", `{"checks":5}`: "checks must be", `{"levl":"light"}`: "unknown setting", `{`: "not valid JSON", `{"exceptions":{"rule-check":"x"}}`: "name one rule"} {
		hooktest.Put(t, root, "agent-setup.json", body)
		code, output := setUp(t, root, "--check", "--cli", "claude")
		if code != 1 {
			t.Errorf("%s must fail", body)
		}
		wants(t, section(output, "Still missing"), problem)
	}
	hooktest.Put(t, root, "agent-setup.json", `{"level":"full","exceptions":{"comment":"teaching code","ci":"no server"}}`)
	setUp(t, root, "--cli", "claude")
	_, output := setUp(t, root, "--check")
	wants(t, section(output, "Allowed exceptions"), "comment: teaching code", "ci: no server")
	refuses(t, section(output, "Still missing"), "CI that runs")
}

func TestAdvice(t *testing.T) {
	prepare(t)
	cases := []struct {
		files            files
		wanted, unwanted []string
	}{
		{files{"run.sh": "x\n"}, []string{"shellcheck"}, []string{"semgrep", "cspell", "commit-msg", "gates.sh"}},
		{files{"run.sh": "x\n", "Makefile": "check:\n\tshellcheck run.sh\n"}, nil, []string{"shellcheck"}},
		{files{"main.tf": "x\n"}, []string{"tflint"}, []string{"no tests found"}},
		{files{"Dockerfile": "x\n", "a.go": "package a\n"}, []string{"hadolint", "no tests found"}, nil},
		{files{"index.html": "x\n"}, []string{"html-validate"}, []string{"no tests found"}},
		{files{"package.json": `{"name":"p","exports":"./i.js"}`, "i.test.js": "1\n"}, []string{"publint"}, []string{"no tests found"}},
		{files{"README.md": "x\n"}, nil, []string{"one command", "tests"}},
	}
	for _, item := range cases {
		_, output := setUp(t, hooktest.Repo(t, item.files), "--level", "light", "--cli", "claude")
		advice := section(output, "Recommended")
		wants(t, advice, item.wanted...)
		refuses(t, advice, item.unwanted...)
	}
}

func TestLanguageChecks(t *testing.T) {
	prepare(t)
	const (
		strict  = "typescript: tsconfig strict: true"
		promise = "no-floating-promises"
		typed   = `{"dependencies":{"typescript":"1"}}`
	)
	cases := []struct {
		name             string
		files            files
		wanted, unwanted []string
	}{
		{"typescript without settings", files{"package.json": typed}, []string{strict, promise, "complexity"}, nil},
		{"extended settings", files{"package.json": typed, "tsconfig.json": `{"extends":"@a/config/base"}`, "packages/config/package.json": `{"name":"@a/config","exports":{"./base":"./b.json"}}`, "packages/config/b.json": `{"strict": true}`}, nil, []string{strict}},
		{"turned off again", files{"package.json": typed, "tsconfig.json": `{"extends":"./b.json","strict": false}`, "b.json": `{"strict": true}`}, []string{strict}, nil},
		{"one loose part", files{"package.json": typed, "tsconfig.json": `{"strict": true}`, "src/tsconfig.json": `{}`}, []string{strict}, nil},
		{"only references", files{"package.json": typed, "tsconfig.json": `{"files": [], "references": []}`, "tsconfig.app.json": `{"strict": true}`}, nil, []string{strict}},
		{"loose example", files{"package.json": typed, "tsconfig.json": `{"strict": true}`, "examples/tsconfig.json": `{"strict": false}`}, nil, []string{strict}},
		{"biome", files{"package.json": typed, "biome.json": `{"noFloatingPromises": {"level": "error"}}`}, nil, []string{promise, "complexity"}},
		{"biome turned off", files{"package.json": typed, "biome.json": `{"noFloatingPromises": "off"}`}, []string{promise}, nil},
		{"biome in a comment", files{"package.json": typed, "biome.jsonc": "// \"noFloatingPromises\": \"error\"\n{}"}, []string{promise}, nil},
		{"loose mypy", files{"pyproject.toml": "x\n", "mypy.ini": "[mypy]\n"}, []string{"must enable strict mode"}, nil},
		{"ui", files{"package.json": next}, []string{"frontend: accessibility", "frontend: UI state"}, nil},
		{"lint settings in a module file", files{"package.json": next, "packages/eslint-config/index.mts": "export default ['jsx-a11y']\n"}, nil, []string{"frontend: accessibility"}},
		{"style lint in a module file", files{"package.json": next, "stylelint.config.mts": "export default { plugins: ['stylelint'] }\n"}, nil, []string{"frontend: accessibility"}},
		{"migrations", files{"package.json": express, "migrations/1.sql": "x\n"}, []string{"migrations: drift"}, nil},
		{"ruby", files{"Gemfile": "gem 'x'\n", ".rubocop.yml": "x\n"}, nil, []string{"ruby: "}},
		{"swift", files{"Package.swift": "x\n"}, []string{"swift: SwiftLint"}, nil},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			_, output := setUp(t, hooktest.Repo(t, item.files), "--level", "full", "--cli", "claude")
			wants(t, section(output, "Recommended"), item.wanted...)
			refuses(t, section(output, "Recommended"), item.unwanted...)
			refuses(t, section(output, "Still missing"), "typescript: ", "frontend: ", "migrations: ")
		})
	}
}

func TestHookFilesAreChecked(t *testing.T) {
	prepare(t)
	const repeated = `{"hooks":{"Stop":[{"hooks":[{"command":"%s"}]}]}}`
	cases := []struct {
		name, file, body, title, wanted string
	}{
		{"antigravity without guard", antigravityHooks, `{"a":{"SessionStart":[]}}`, "Still missing", "must run agent-standards guard"},
		{"nested session hook", antigravityHooks, `{"a":{"SessionStart":[{"hooks":[{"command":"x"}]}]}}`, "Still missing", "requires flat handler objects"},
		{"repeated managed hook", ".claude/settings.local.json", strings.Replace(repeated, "%s", "/etc/claude-code/bin/agent-standards stop", 1), "Owner actions", "repeats the global stop hook"},
		{"own guard", ".claude/settings.json", `{"hooks":{"PreToolUse":[{"hooks":[{"command":"bash scripts/agent-guard.sh"}]}]}}`, "Owner actions", "scripts/agent-guard.sh) runs beside the global guard"},
		{"not an object", ".claude/settings.json", `[]`, "Still missing", "hooks must be a JSON object"},
		{"hooks of a wrong kind", ".claude/settings.json", `{"hooks":5}`, "Still missing", "hooks must be a JSON object"},
		{"event of a wrong kind", ".claude/settings.json", `{"hooks":{"Stop":null}}`, "Still missing", "must be a list of entries"},
		{"entry without hooks", ".claude/settings.json", `{"hooks":{"Stop":[{"hooks":null}]}}`, "Still missing", "must be a list of entries"},
	}
	for _, item := range cases {
		root := hooktest.Repo(t, files{"agent-setup.json": `{"level":"light"}`, item.file: item.body})
		_, output := setUp(t, root, "--check", "--cli", "claude,antigravity")
		if !strings.Contains(section(output, item.title), item.wanted) {
			t.Errorf("%s: %s", item.name, output)
		}
	}
	root := hooktest.Repo(t, files{"agent-setup.json": `{"level":"light"}`, ".claude/settings.json": `{"permissions":{"allow":["Bash(ls)"]}}`})
	_, output := setUp(t, root, "--check", "--cli", "claude")
	refuses(t, output, ".claude/settings.json")
}

func TestRepeatedChecksAndLeftovers(t *testing.T) {
	prepare(t)
	scripts, err := json.Marshal(map[string]map[string]string{"scripts": {"verify": "prettier --check . && pnpm spell", "spell": "cspell ."}, "dependencies": {"express": "1"}})
	hooktest.Must(t, err)
	gate := strings.Replace(goodGate, "    npm test\n", "    if command -v semgrep; then true; fi\n    run_semgrep \"cspell\"\n    pnpm verify\n", 1)
	root := withHusky(t, files{"package.json": string(scripts), "scripts/gates.sh": gate})
	hooktest.Must(t, os.MkdirAll(root+"/.claude", 0o755))
	hooktest.Must(t, os.MkdirAll(root+"/.codex", 0o755))
	hooktest.Must(t, os.Symlink("../.agents/skills", root+"/.claude/skills"))
	hooktest.Must(t, os.MkdirAll(root+"/.agents/skills/own", 0o755))
	hooktest.Must(t, os.Symlink("../../.skills/quality-loop", root+"/.agents/skills/quality-loop"))
	_, output := setUp(t, root, "--check")
	actions := section(output, "Owner actions")
	wants(t, actions, "Each commit runs cspell twice: `npx cspell .` and `pnpm verify`", ".claude/skills, the .skills links in .agents/skills", "remove .codex yourself")
	refuses(t, actions, "runs semgrep", "runs prettier", ".agents/skills/own")
	if !has(root, ".claude/skills") || !has(root, ".codex") || !has(root, ".agents/skills/quality-loop") {
		t.Error("leftovers are only listed, never removed")
	}
}

func TestMemoryNotes(t *testing.T) {
	prepare(t)
	root := withHusky(t, files{".gitignore": "TASK.md\n"})
	_, output := setUp(t, root, "--check")
	wants(t, output, "cross-device continuity unverified", "ignored by Git")
	root = withHusky(t, nil)
	hooktest.Git(t, root, "commit", "-q", "--allow-empty", "-m", "x")
	_, output = setUp(t, root, "--check")
	wants(t, output, "Track project memory in Git: git add AGENTS.md TASK.md")
}

func TestGeminiGuideImportsTheRules(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"a.py": "x = 1\n"})
	setUp(t, root, "--level", "full", "--cli", "antigravity")
	hooktest.Put(t, root, "GEMINI.md", strings.ReplaceAll(text(t, root, "GEMINI.md"), "@AGENTS.md", "See AGENTS.md"))
	_, output := setUp(t, root, "--check")
	wants(t, output, "GEMINI.md is missing required instruction: @AGENTS.md")
}

func TestRuleAnswersAreAskedFor(t *testing.T) {
	prepare(t)
	const question = "rule files without an answer in scripts/checks/rule-coverage.json"
	cases := []struct {
		name, level      string
		files            files
		wanted, unwanted []string
	}{
		{"server", "full", files{"package.json": express}, []string{question, "code-invariants.md", "process-fast-gates-safety.md", "db-set-based-queries.md"}, []string{"process-token-hygiene.md", "ui-", "mono-"}},
		{"ui", "full", files{"package.json": next}, []string{question, "ui-five-view-states.md"}, []string{"db-set-based-queries.md"}},
		{"workspace", "full", files{"package.json": express, "pnpm-workspace.yaml": "packages: []\n"}, []string{"mono-dag-topology.md"}, nil},
		{"command line tool in another language", "full", files{"Cargo.toml": "[package]\nname=\"x\"\n"}, []string{"code-invariants.md"}, []string{"db-set-based-queries.md", "ui-five-view-states.md"}},
		{"small project", "light", files{"tool.py": "x = 1\n"}, nil, []string{"rule-coverage"}},
		{"broken record", "full", files{"tool.py": "x = 1\n", "scripts/checks/rule-coverage.json": "{"}, []string{"rule-coverage.json cannot be read"}, nil},
		{"old and untrue answers", "full", files{"tool.py": "x = 1\n", "scripts/checks/rule-coverage.json": `{"agentic-engineering-standard/rules/code-invariants.md":{"version":"old","gate":["none.yml"]}}`}, []string{"gate none.yml does not exist"}, nil},
	}
	for _, item := range cases {
		_, output := setUp(t, hooktest.Repo(t, item.files), "--level", item.level, "--cli", "claude")
		wants(t, section(output, "Still missing"), item.wanted...)
		refuses(t, output, item.unwanted...)
	}
}

func TestChangedRuleIsOnlyRecommended(t *testing.T) {
	prepare(t)
	root := withHusky(t, nil)
	record := text(t, root, coverage.File)
	hooktest.Put(t, root, coverage.File, regexp.MustCompile(`"version":"\w+"`).ReplaceAllString(record, `"version":"old"`))
	code, output := setUp(t, root, "--check")
	if code != 0 {
		t.Error(output)
	}
	wants(t, section(output, "Recommended"), "rule files changed since they were answered")
}

func TestStarterRulesComeWithExamples(t *testing.T) {
	prepare(t)
	root := hooktest.Repo(t, files{"package.json": express})
	setUp(t, root, "--level", "full", "--cli", "claude")
	if !has(root, "scripts/checks/semgrep-examples/ts-no-new-collaborator.txt") || !has(root, "scripts/checks/semgrep-examples/main.go") || has(root, "scripts/checks/semgrep-examples/go-no-sql-sprintf.txt") {
		t.Error("the starter rules come with their examples")
	}
	hooktest.Put(t, root, "scripts/checks/semgrep.yml", "rules:\n  - id: ours\n")
	_, output := setUp(t, root, "--check")
	refuses(t, output, "example", "twice")
}

func TestExamplesNeedAnOwnGate(t *testing.T) {
	prepare(t)
	const note = "Run the examples of the semgrep rules in your own checks"
	_, output := setUp(t, hooktest.Repo(t, files{"package.json": express, "scripts/gates.sh": goodGate}), "--level", "full", "--cli", "claude")
	wants(t, section(output, "Owner actions"), note)
	_, output = setUp(t, hooktest.Repo(t, files{"package.json": express}), "--level", "full", "--cli", "claude")
	refuses(t, output, note)
}

func TestOwnChecksStayAsTheyAre(t *testing.T) {
	prepare(t)
	root := withHusky(t, files{"scripts/checks/semgrep.yml": "rules:\n  - id: ours\n", "AGENTS.md": "SPEC.md\n"})
	code, output := setUp(t, root, "--check")
	refuses(t, output, "semgrep", "rule of its own")
	if has(root, "scripts/checks/semgrep-examples") {
		t.Errorf("a project with its own semgrep rules gets none of our files: %d %s", code, output)
	}
}
