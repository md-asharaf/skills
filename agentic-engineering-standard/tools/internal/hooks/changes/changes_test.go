package changes

import (
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

const named = `
AGENTS.md apps/api/CLAUDE.md GEMINI.md HARD-RULES.md .cursorrules .windsurfrules agent-setup.json .agents/setup.json .claude/agents/a.md
.codex/hooks.json .cursor/hooks.json managed-settings.json agentic-engineering-standard/rules/a.md .husky/pre-commit .pre-commit-config.yaml
lefthook.yml scripts/gates.sh scripts/checks/semgrep.yml scripts/verify-all.mjs .github/workflows/a.yml .circleci/config.yml .gitlab-ci.yml
Jenkinsfile azure-pipelines.yml bitbucket-pipelines.yml eslint.config.ts .eslintrc.json biome.jsonc .stylelintrc stylelint.config.js vitest.config.ts
jest.config.js playwright.config.mjs pytest.ini cspell.json .cspell.json cspell.config.yaml packages/eslint-config/index.js tsconfig.base.json
.dependency-cruiser.cjs ruff.toml .ruff.toml mypy.ini pyrightconfig.json .importlinter setup.cfg .gitleaksignore .gitleaks.toml .semgrep.yml
.golangci.yml clippy.toml deny.toml rustfmt.toml phpstan.neon psalm.xml deptrac.yaml analysis_options.yaml Directory.Build.props .editorconfig
apps/web/package.json pyproject.toml requirements-dev.txt go.mod Cargo.toml composer.json pubspec.yaml Gemfile pom.xml build.gradle.kts App.csproj
`

func TestRuleFileNames(t *testing.T) {
	for name := range strings.FieldsSeq(named) {
		if !ruleFiles.MatchString(name) {
			t.Errorf("missed %s", name)
		}
	}
	for name := range strings.FieldsSeq("src/package_json.py docs/DECISIONS.md TASK.md src/a.ts package-lock.json src/agents/a.ts") {
		if ruleFiles.MatchString(name) {
			t.Errorf("%s is an ordinary file", name)
		}
	}
}

func TestSummary(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := hooktest.Repo(t, map[string]string{
		"package.json":  `{"scripts":{"test":"false"},"dependencies":{"zod":"1","old":"1"}}`,
		"tsconfig.json": "{}\n", "eslint.config.ts": "export default []\n", "src/a.ts": "export const a = 1\n",
	})
	hooktest.Commit(t, root)
	remote := t.TempDir()
	hooktest.Git(t, remote, "init", "-q", "--bare")
	hooktest.Git(t, root, "remote", "add", "origin", remote)
	hooktest.Git(t, root, "push", "-q", "-u", "origin", "main")
	stop := map[string]string{"hook_event_name": "Stop", "cwd": root}
	if got := hooktest.Ask(t, Run, hook.Claude, stop); got != "" {
		t.Errorf("nothing changed: %q", got)
	}
	hooktest.Put(t, root, "src/a.ts", "export const a = 2\n")
	if got := hooktest.Ask(t, Run, hook.Claude, stop); got != "" {
		t.Errorf("ordinary code: %q", got)
	}
	hooktest.Put(t, root, "package.json", `{"scripts":{"test":"true"},"dependencies":{"zod":"2"},"devDependencies":{"left-pad":"1"}}`)
	hooktest.Put(t, root, "eslint.config.ts", "export default [{ rules: { 'no-console': 'off', 'max-depth': 'error' } }]\n")
	hooktest.Put(t, root, "apps/api/AGENTS.md", "# x\n")
	hooktest.Git(t, root, "rm", "-q", "tsconfig.json")
	hooktest.Commit(t, root)
	commit := map[string]string{"hook_event_name": "PostToolUse", "tool_name": "Bash", "command": "git commit -m x", "cwd": root}
	got := hooktest.Ask(t, Run, hook.Claude, commit)
	for _, wanted := range []string{"added left-pad", "removed old", "updated zod", "changed script test", "turned off no-console", "apps/api/AGENTS.md: new file", "tsconfig.json: deleted"} {
		if !strings.Contains(got, wanted) {
			t.Errorf("no %q in %q", wanted, got)
		}
	}
	if strings.Contains(got, "src/a.ts") || strings.Contains(got, "max-depth") || strings.Contains(got, "permissionDecision") {
		t.Errorf("too much in %q", got)
	}
	if again := hooktest.Ask(t, Run, hook.Claude, stop); again != "" {
		t.Errorf("the same list came twice: %q", again)
	}
}
