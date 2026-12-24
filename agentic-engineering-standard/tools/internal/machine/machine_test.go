package machine

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/source"
	"agent-standards/internal/testing/hooktest"
)

func newMachine(t *testing.T, withProgram bool) (home, skills string) {
	t.Helper()
	home, managed := t.TempDir(), t.TempDir()
	skills = filepath.Join(home, "coding/skills")
	hooktest.Must(t, os.MkdirAll(skills, 0o755))
	hooktest.Git(t, skills, "init", "-q")
	for name, body := range map[string]string{"one/SKILL.md": "x\n", "agentic-engineering-standard/SKILL.md": "x\n", "agentic-engineering-standard/agents/reviewer.md": "x\n", "agentic-engineering-standard/scripts/claude-guard.sh": "x\n"} {
		hooktest.Put(t, skills, name, body)
	}
	settings, err := os.ReadFile("../../../enforcement/managed-settings.json")
	hooktest.Must(t, err)
	hooktest.Put(t, skills, "agentic-engineering-standard/enforcement/managed-settings.json", string(settings))
	hooktest.Put(t, skills, "agentic-engineering-standard/tools/go.mod", "module x\n")
	if withProgram {
		built, err := source.Fingerprint(filepath.Join(skills, "agentic-engineering-standard/tools"))
		hooktest.Must(t, err)
		hooktest.Put(t, managed, "managed-settings.json", strings.ReplaceAll(string(settings), "/etc/claude-code", managed))
		hooktest.Put(t, managed, "bin/agent-standards", "#!/bin/sh\ncase $1 in guard) echo '{\"decision\":\"deny\"}' ;; version) echo "+built+" ;; *) echo gate \"$@\" >&2; exit 1 ;; esac\n")
		hooktest.Must(t, os.Chmod(filepath.Join(managed, "bin/agent-standards"), 0o755))
	}
	t.Setenv("HOME", home)
	t.Setenv("SKILLS_SOURCE", skills)
	t.Setenv("AGENT_MANAGED_DIR", managed)
	return home, skills
}

func install(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	_, err := Install(args, &out)
	hooktest.Must(t, err)
	return out.String()
}

func read(t *testing.T, folder, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, name))
	hooktest.Must(t, err)
	return string(data)
}

func TestInstallTwice(t *testing.T) {
	home, _ := newMachine(t, true)
	hooktest.Must(t, os.MkdirAll(filepath.Join(home, ".claude/skills"), 0o755))
	hooktest.Must(t, os.Symlink("/nowhere", filepath.Join(home, ".claude/skills/gone")))
	hooktest.Put(t, home, ".claude/skills/mine/SKILL.md", "mine\n")
	install(t, "--cli", "claude,antigravity")
	for _, name := range []string{".claude/skills/one", ".agents/skills/one", ".gemini/config/skills/one", ".claude/agents/reviewer.md", ".local/bin/claude-guard", ".config/agentic-standards/clis"} {
		if _, err := os.Stat(filepath.Join(home, name)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude/skills/gone")); err == nil {
		t.Error("a dead link must go")
	}
	if _, err := os.Stat(filepath.Join(home, ".cursor")); err == nil || read(t, home, ".claude/skills/mine/SKILL.md") != "mine\n" {
		t.Error("only chosen tools are linked and own skills are kept")
	}
	if output := install(t); !strings.Contains(output, "already up to date") {
		t.Error(output)
	}
	if strings.Count(read(t, home, ".claude/CLAUDE.md"), "HARD-RULES.md") != 1 {
		t.Error("two installs leave one import")
	}
}

func TestShortImportIsRecognised(t *testing.T) {
	home, _ := newMachine(t, false)
	const guide = "# Mine\n@~/coding/skills/agentic-engineering-standard/HARD-RULES.md\n"
	hooktest.Put(t, home, ".claude/CLAUDE.md", guide)
	install(t, "--cli", "claude")
	if read(t, home, ".claude/CLAUDE.md") != guide {
		t.Error("a ~ import must be recognised")
	}
}

func TestGitHooks(t *testing.T) {
	_, skills := newMachine(t, true)
	hooks := filepath.Join(skills, ".git/hooks")
	check := filepath.Join(skills, "agentic-engineering-standard/scripts/check-skills.sh")
	for _, old := range []string{"", "#!/usr/bin/env bash\nexec \"" + check + "\"\n", strings.Replace(pythonGate, "%s", check, 1)} {
		if old != "" {
			hooktest.Put(t, hooks, "pre-commit", old)
		}
		install(t, "--cli", "claude")
		for _, name := range []string{"pre-commit", "pre-merge-commit"} {
			output, err := exec.Command(filepath.Join(hooks, name)).CombinedOutput()
			if err == nil || !strings.Contains(string(output), "gate review-gate check") {
				t.Errorf("%s must run the installed gate first: %s", name, output)
			}
		}
	}
	const own = "#!/bin/sh\nexit 0\n"
	for _, name := range []string{"pre-commit", "pre-merge-commit", "commit-msg"} {
		hooktest.Put(t, hooks, name, own)
	}
	output := install(t)
	if read(t, hooks, "pre-commit") != own || read(t, hooks, "commit-msg") != own || strings.Count(output, "differs") != 3 {
		t.Errorf("own hooks are kept and reported: %s", output)
	}
}

func TestOldGateStaysUntilTheProgramIsInstalled(t *testing.T) {
	_, skills := newMachine(t, false)
	hooktest.Put(t, skills, ".git/hooks/pre-commit", "old gate\n")
	output := install(t, "--cli", "claude")
	if read(t, skills, ".git/hooks/pre-commit") != "old gate\n" || !strings.Contains(output, "Install or update the managed layer") {
		t.Error(output)
	}
}

func TestOutdatedLayerIsReported(t *testing.T) {
	newMachine(t, true)
	hooktest.Must(t, os.Remove(filepath.Join(os.Getenv("AGENT_MANAGED_DIR"), "managed-settings.json")))
	if output := install(t, "--cli", "claude"); !strings.Contains(output, "managed-layer.sh install") {
		t.Errorf("a layer without settings is incomplete: %s", output)
	}
}

func TestDeadHooksGoWithoutTheProgram(t *testing.T) {
	home, _ := newMachine(t, false)
	hooktest.Put(t, home, ".claude/settings.json", `{"hooks": {"PreToolUse": [{"hooks": [{"command": "python3 /x/agentic-engineering-standard/enforcement/hooks/guard.py"}]}, {"hooks": [{"command": "mine"}]}]}}`)
	output := install(t, "--cli", "claude")
	if text := read(t, home, ".claude/settings.json"); strings.Contains(text, "guard.py") || !strings.Contains(text, "mine") || !strings.Contains(output, "managed-layer.sh install") {
		t.Errorf("%s %s", output, text)
	}
}

func TestOwnHookBesideAnOldOneIsKept(t *testing.T) {
	home, skills := newMachine(t, true)
	hooktest.Put(t, home, ".claude/settings.json", `{"hooks": {"PreToolUse": [{"matcher": "Bash", "timeout": 5, "hooks": [{"command": "/home/me/mine.sh"}, {"command": "python3 /x/agentic-engineering-standard/enforcement/hooks/guard.py"}]}]}}`)
	hooktest.Put(t, skills, ".git/hooks/commit-msg", "own\n")
	output := install(t, "--cli", "claude")
	text := read(t, home, ".claude/settings.json")
	if !strings.Contains(text, "/home/me/mine.sh") || !strings.Contains(text, `"timeout": 5`) || strings.Contains(text, "guard.py") {
		t.Errorf("only the old hook goes: %s", text)
	}
	if !strings.Contains(output, "commit-msg differs") {
		t.Errorf("a kept hook must be named: %s", output)
	}
}

func TestSettingsKeepTheirOrder(t *testing.T) {
	home, _ := newMachine(t, true)
	hooktest.Put(t, home, ".claude/settings.json", `{"zeta": 1, "permissions": {"allow": ["Bash(git push *)", "Bash(a && b)"]}, "hooks": {"Stop": [{"hooks": [{"command": "/x/agentic-engineering-standard/enforcement/hooks/stop-check.py"}]}, {"hooks": [{"command": "mine"}]}], "PreToolUse": [{"hooks": [{"command": "/x/agentic-engineering-standard/enforcement/hooks/guard.py"}]}]}, "alpha": "<b>"}`)
	output := install(t, "--cli", "claude")
	text := read(t, home, ".claude/settings.json")
	if strings.Index(text, "zeta") > strings.Index(text, "permissions") || strings.Index(text, "hooks") > strings.Index(text, "alpha") {
		t.Error("the order of the owner's settings must stay")
	}
	for _, want := range []string{"Bash(git push)", "Bash(a && b)", `"<b>"`, `"mine"`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s: %s", want, text)
		}
	}
	if strings.Contains(text, "guard.py") || strings.Contains(text, "stop-check.py") || !strings.Contains(output, "REVIEW allow rule that weakens the guard: Bash(git push *)") {
		t.Errorf("%s %s", output, text)
	}
	hooktest.Put(t, home, ".claude/settings.json", "{broken")
	if _, err := Install(nil, &bytes.Buffer{}); err == nil || read(t, home, ".claude/settings.json") != "{broken" {
		t.Error("broken settings are kept and named")
	}
}

func TestRemove(t *testing.T) {
	home, _ := newMachine(t, true)
	hooktest.Put(t, home, ".claude/CLAUDE.md", "# Mine\n")
	hooktest.Put(t, home, ".claude/skills/mine/SKILL.md", "mine\n")
	hooktest.Put(t, home, "elsewhere/SKILL.md", "x\n")
	install(t, "--cli", "all")
	hooktest.Must(t, os.Symlink(filepath.Join(home, "elsewhere"), filepath.Join(home, ".claude/skills/other")))
	output := install(t, "--remove")
	for _, name := range []string{".claude/skills/one", ".agents/skills/one", ".gemini/config/skills/one", ".cursor/skills/one", ".claude/agents/reviewer.md", ".agents/agents/reviewer.md", ".local/bin/claude-guard", ".config/agentic-standards/clis"} {
		if _, err := os.Lstat(filepath.Join(home, name)); err == nil {
			t.Errorf("%s must go", name)
		}
	}
	for _, name := range []string{".claude/skills/mine/SKILL.md", ".claude/skills/other"} {
		if _, err := os.Stat(filepath.Join(home, name)); err != nil {
			t.Errorf("own files stay: %v", err)
		}
	}
	if text := read(t, home, ".claude/CLAUDE.md"); text != "# Mine\n" {
		t.Errorf("only the added text goes: %q", text)
	}
	if !strings.Contains(output, "managed-layer.sh remove") || !strings.Contains(output, "settings.json") {
		t.Errorf("what is left must be named: %s", output)
	}
	if output := install(t, "--remove"); strings.Contains(output, "  - ") {
		t.Errorf("a second run removes nothing: %s", output)
	}
}

func TestRemoveKeepsAnEditedGuide(t *testing.T) {
	home, _ := newMachine(t, true)
	hooktest.Put(t, home, ".claude/CLAUDE.md", "# Mine\n@~/coding/skills/agentic-engineering-standard/HARD-RULES.md\nMy rule\n")
	install(t, "--cli", "claude")
	install(t, "--remove")
	if text := read(t, home, ".claude/CLAUDE.md"); text != "# Mine\nMy rule\n" {
		t.Errorf("only the import goes: %q", text)
	}
}
