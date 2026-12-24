package setup

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/coverage"
	"agent-standards/internal/testing/hooktest"
)

const (
	express  = `{"dependencies":{"express":"1"}}`
	next     = `{"dependencies":{"next":"1"}}`
	goodGate = "case \"$1\" in\n  staged)\n    gitleaks git --staged\n    go run -C scripts/checks/rules . --staged ../../..\n    npx cspell .\n    npm test\n    ;;\n  ci)\n    go run -C scripts/checks/rules . ../../..\n    npx cspell .\n    npm test\n    ;;\nesac\n"
	goodCI   = "steps:\n  - run: gitleaks git --redact .\n  - run: ./scripts/gates.sh ci\n"
	goodHook = "#!/bin/sh\n./scripts/gates.sh staged\n"
)

type files map[string]string

func skills(t *testing.T) string {
	t.Helper()
	folder, err := filepath.Abs("../../../..")
	hooktest.Must(t, err)
	return folder
}

func prepare(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GOCACHE", "GOMODCACHE"} {
		place, err := exec.Command("go", "env", name).Output()
		hooktest.Must(t, err)
		t.Setenv(name, strings.TrimSpace(string(place)))
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SKILLS_SOURCE", skills(t))
	t.Setenv("AGENT_MANAGED_DIR", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
}

func setUp(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := Run(append(args, root), &out)
	if err != nil {
		out.WriteString("error: " + err.Error())
	}
	return code, out.String()
}

func section(output, title string) string {
	_, rest, _ := strings.Cut(output, title+" (")
	body, _, _ := strings.Cut(rest, "\n\n")
	return body
}

func wants(t *testing.T, output string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(output, part) {
			t.Errorf("missing %q in:\n%s", part, output)
		}
	}
}

func refuses(t *testing.T, output string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(output, part) {
			t.Errorf("unexpected %q in:\n%s", part, output)
		}
	}
}

func text(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	hooktest.Must(t, err)
	return string(data)
}

func has(root, name string) bool {
	_, err := os.Lstat(filepath.Join(root, name))
	return err == nil
}

func allow(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		hooktest.Must(t, os.Chmod(filepath.Join(root, name), 0o755))
	}
}

func visible(t *testing.T, root string) string {
	t.Helper()
	command := exec.Command("git", "-C", root, "status", "--porcelain", "-uall")
	listing, err := command.Output()
	hooktest.Must(t, err)
	return string(listing)
}

func withHusky(t *testing.T, more files) string {
	t.Helper()
	body := files{"package.json": express, ".husky/pre-commit": goodHook, ".husky/commit-msg": "npx commitlint --edit\n", ".husky/_/pre-commit": "#!/bin/sh\n", ".github/workflows/ci.yml": goodCI, "scripts/gates.sh": goodGate}
	for name, content := range more {
		body[name] = content
	}
	root := hooktest.Repo(t, body)
	hooktest.Git(t, root, "config", "core.hooksPath", ".husky/_")
	allow(t, root, ".husky/_/pre-commit", "scripts/gates.sh")
	setUp(t, root, "--level", "full", "--cli", "claude")
	answerRules(t, root)
	return root
}

func answerRules(t *testing.T, root string) {
	t.Helper()
	found, err := coverage.Check(root, skills(t), []string{"agentic", "backend"})
	hooktest.Must(t, err)
	answers := map[string]map[string]string{}
	for _, rule := range found.Open {
		name, version, _ := strings.Cut(rule, " ")
		answers[name] = map[string]string{"version": version, "review": "x"}
	}
	data, err := json.Marshal(answers)
	hooktest.Must(t, err)
	hooktest.Put(t, root, coverage.File, string(data))
}
