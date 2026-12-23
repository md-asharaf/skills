package edits

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

func newProject(t *testing.T) string {
	t.Helper()
	root := hooktest.Repo(t, map[string]string{"src/bad.ts": "const a = 1; // why\n", "src/good.ts": "export const a = 1;\n"})
	hooktest.Must(t, os.Mkdir(filepath.Join(root, ".skills"), 0o755))
	return root
}

func edit(root, name string) map[string]string {
	return map[string]string{"tool_name": "Edit", "file_path": name, "cwd": root}
}

func TestAfterEdit(t *testing.T) {
	root := newProject(t)
	marks := map[string]string{hook.Claude: `"decision":"block"`, hook.Antigravity: `"overwriteResult":`, hook.Cursor: `"additional_context":`}
	quiet := map[string]string{hook.Claude: "", hook.Antigravity: "{}", hook.Cursor: "{}"}
	for cli, mark := range marks {
		if got := hooktest.Ask(t, AfterEdit, cli, edit(root, "src/bad.ts")); !strings.Contains(got, mark) || !strings.Contains(got, "src/bad.ts:1 comment") {
			t.Errorf("%s: a bad edit gave %q", cli, got)
		}
		if got := hooktest.Ask(t, AfterEdit, cli, edit(root, filepath.Join(root, "src/good.ts"))); got != quiet[cli] {
			t.Errorf("%s: a good edit gave %q", cli, got)
		}
	}
	reading := edit(root, "src/bad.ts")
	reading["tool_name"] = "Read"
	if got := hooktest.Ask(t, AfterEdit, hook.Claude, reading); got != "" {
		t.Errorf("reading a file gave %q", got)
	}
}

func TestBeforeStop(t *testing.T) {
	root := newProject(t)
	payload := map[string]string{"cwd": root}
	if got := hooktest.Ask(t, BeforeStop, hook.Claude, payload); !strings.Contains(got, `"decision":"block"`) || !strings.Contains(got, "src/bad.ts:1 comment") {
		t.Errorf("claude: %q", got)
	}
	if got := hooktest.Ask(t, BeforeStop, hook.Antigravity, payload); !strings.Contains(got, `"decision":"continue"`) {
		t.Errorf("antigravity: %q", got)
	}
	payload["terminationReason"] = "USER_CANCELED"
	if got := hooktest.Ask(t, BeforeStop, hook.Antigravity, payload); got != "{}" {
		t.Errorf("after the user cancelled: %q", got)
	}
	var out bytes.Buffer
	hooktest.Must(t, BeforeStop(hook.Claude, strings.NewReader(`{"stop_hook_active":true,"cwd":"`+root+`"}`), &out))
	if out.Len() != 0 {
		t.Errorf("a second stop must pass: %q", out.String())
	}
	hooktest.Must(t, os.Remove(filepath.Join(root, "src/bad.ts")))
	if got := hooktest.Ask(t, BeforeStop, hook.Claude, map[string]string{"cwd": root}); got != "" {
		t.Errorf("a clean project: %q", got)
	}
}

func TestOnlyFullProjectsAreChecked(t *testing.T) {
	light := newProject(t)
	hooktest.Put(t, light, "agent-setup.json", `{"level":"light"}`)
	other := newProject(t)
	hooktest.Must(t, os.Remove(filepath.Join(other, ".skills")))
	for _, folder := range []string{light, other} {
		if got := hooktest.Ask(t, AfterEdit, hook.Claude, edit(folder, "src/bad.ts")); got != "" {
			t.Errorf("edit: %q", got)
		}
		if got := hooktest.Ask(t, BeforeStop, hook.Claude, map[string]string{"cwd": folder}); got != "" {
			t.Errorf("stop: %q", got)
		}
	}
}
