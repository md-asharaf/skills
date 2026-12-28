package setup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

func TestOverview(t *testing.T) {
	prepare(t)
	base := t.TempDir()
	for _, name := range []string{"group/tool", "shop", "plain"} {
		hooktest.Must(t, os.MkdirAll(filepath.Join(base, name), 0o755))
		hooktest.Git(t, filepath.Join(base, name), "init", "-q")
	}
	setUp(t, filepath.Join(base, "group/tool"), "--level", "light", "--cli", "claude")
	hooktest.Put(t, base, "shop/agent-setup.json", `{"exceptions":{"ci":"no remote yet"}}`)
	var out bytes.Buffer
	code, err := Overview([]string{base}, &out)
	hooktest.Must(t, err)
	words := strings.Join(strings.Fields(out.String()), " ")
	wants(t, words, "group/tool light ready", "shop full missing", "exception: ci: no remote yet")
	refuses(t, words, "plain")
	if code != 1 || has(base, "shop/.skills") {
		t.Error("gaps fail and nothing is created")
	}
}

func TestProtection(t *testing.T) {
	prepare(t)
	program := filepath.Join(t.TempDir(), "agent-standards")
	if output, err := exec.Command("go", "build", "-o", program, "agent-standards/cmd/agent-standards").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	const open = `sh -c 'echo {\\\"decision\\\":\\\"ask\\\"}' guard`
	cases := []struct {
		name, claude, antigravity string
		code                      int
		wanted                    string
	}{
		{"working guard", program + " guard", "", 0, "PASS Claude: refused push, skipping hooks, real migration, wrapped push"},
		{"guard that allows all", "true", "", 1, "FAIL Claude"},
		{"guard that asks", open, "", 1, "FAIL Claude"},
		{"missing guard", "/nowhere/guard", "", 1, "FAIL Claude"},
		{"antigravity guard", program + " guard", program + " guard --cli=antigravity", 0, "PASS Antigravity"},
		{"antigravity without guard", program + " guard", "true", 1, "FAIL Antigravity"},
	}
	for _, item := range cases {
		managed, root, state := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "state")
		t.Setenv("XDG_STATE_HOME", state)
		hooktest.Put(t, managed, "managed-settings.json", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"`+item.claude+`"}]}]}}`)
		if item.antigravity != "" {
			hooktest.Put(t, root, antigravityHooks, `{"a":{"PreToolUse":[{"matcher":"*","hooks":[{"command":"`+item.antigravity+`"}]}]}}`)
		}
		var out bytes.Buffer
		code, err := Protection([]string{"--managed", managed, "--project", root}, &out)
		hooktest.Must(t, err)
		if code != item.code || !strings.Contains(out.String(), item.wanted) || has(state, ".") {
			t.Errorf("%s: %d %s", item.name, code, out.String())
		}
	}
}
