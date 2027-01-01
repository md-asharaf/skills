package standard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

const (
	firstSettings = "{\"first\": \"bin/agent-standards\"}\n"
	firstProgram  = "first\n"
	lastStep      = 22
	fakeSudo      = `#!/bin/sh
count=$(cat "$COUNT_FILE" 2>/dev/null || echo 0)
count=$((count + 1))
echo "$count" > "$COUNT_FILE"
[ "$count" != "${FAIL_AT:-0}" ] || exit 1
exec "$@"
`
)

func newLayer(t *testing.T) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "layer folder")
	hooktest.Put(t, folder, "managed-settings.json", firstSettings)
	hooktest.Put(t, folder, "bin/agent-standards", firstProgram)
	hooktest.Put(t, folder, "guard.off", "")
	return folder
}

func layer(t *testing.T, folder, word string, failAt int) (int, string) {
	t.Helper()
	tools := t.TempDir()
	hooktest.Put(t, tools, "sudo", fakeSudo)
	hooktest.Must(t, os.Chmod(filepath.Join(tools, "sudo"), 0o755))
	command := exec.Command("bash", standard+"scripts/managed-layer.sh", word)
	command.Env = append(os.Environ(), "AGENT_MANAGED_DIR="+folder, "PATH="+tools+":"+os.Getenv("PATH"), "XDG_STATE_HOME="+folder+".log", "COUNT_FILE="+filepath.Join(tools, "count"), fmt.Sprintf("FAIL_AT=%d", failAt))
	output, _ := command.CombinedOutput()
	return command.ProcessState.ExitCode(), string(output)
}

func state(folder string) string {
	settings, err := os.ReadFile(filepath.Join(folder, "managed-settings.json"))
	program, programErr := os.ReadFile(filepath.Join(folder, "bin/agent-standards"))
	switch {
	case err != nil && programErr != nil:
		return "none"
	case err == nil && string(settings) == firstSettings && string(program) == firstProgram:
		return "first"
	case err == nil && string(settings) != firstSettings && programErr == nil && string(program) != firstProgram:
		return "current"
	}
	return "half"
}

func TestLayerSteps(t *testing.T) {
	t.Parallel()
	folder := newLayer(t)
	for _, step := range []struct {
		word string
		code int
		want string
	}{{"install", 0, "current"}, {"install", 0, "current"}, {"rollback", 0, "first"}, {"rollback", 0, "current"}, {"remove", 0, "none"}, {"remove", 0, "none"}, {"rollback", 0, "current"}, {"nonsense", 2, "current"}} {
		code, output := layer(t, folder, step.word, 0)
		if _, err := os.Stat(filepath.Join(folder, "guard.off")); code != step.code || state(folder) != step.want || err != nil {
			t.Fatalf("%s: exit %d, %s, wanted %s: %s", step.word, code, state(folder), step.want, output)
		}
	}
	skills, err := filepath.Abs(standard + "..")
	hooktest.Must(t, err)
	if program, err := os.ReadFile(filepath.Join(folder, "bin/agent-standards")); err != nil || !strings.Contains(string(program), skills) {
		t.Errorf("the program must know the folder it was built from: %v", err)
	}
	if _, err := os.Stat(folder + ".log"); err == nil {
		t.Error("the probe of the new guard must stay out of the owner's log")
	}
	hooktest.Put(t, folder, "bin/agent-standards", "outdated\n")
	if code, output := layer(t, folder, "install", 0); code != 0 || state(folder) != "current" {
		t.Fatalf("an update must work: %s", output)
	}
	if program, err := os.ReadFile(filepath.Join(folder, "bin/agent-standards")); err != nil || string(program) == "outdated\n" {
		t.Errorf("an update must replace the program: %v", err)
	}
	hooktest.Must(t, os.Rename(folder+".previous", folder+".discard"))
	if code, output := layer(t, folder, "rollback", 0); code != 0 || state(folder) == "half" {
		t.Errorf("rollback must recover what a stopped run left over: %s", output)
	}
	missing := filepath.Join(t.TempDir(), "layer")
	if code, output := layer(t, missing, "install", 0); code != 0 || state(missing) != "current" {
		t.Errorf("a clean machine: %s", output)
	}
}

func TestStoppedInstallKeepsAWholeLayer(t *testing.T) {
	for step := 1; step <= lastStep; step++ {
		t.Run(fmt.Sprint(step), func(t *testing.T) {
			t.Parallel()
			folder := newLayer(t)
			layer(t, folder, "install", step)
			if state(folder) != "first" && state(folder) != "current" {
				t.Fatalf("install left %s", state(folder))
			}
			layer(t, folder, "install", 0)
			if _, output := layer(t, folder, "rollback", 0); state(folder) != "first" {
				t.Fatalf("the first version is lost: %s", output)
			}
			layer(t, folder, "rollback", 0)
			layer(t, folder, "rollback", step)
			stopped := state(folder)
			if code, output := layer(t, folder, "rollback", 0); code != 0 || stopped == state(folder) || stopped == "half" || state(folder) == "half" {
				t.Errorf("rollback after a stop: %s, %s: %s", stopped, state(folder), output)
			}
		})
	}
}

func TestLayerKeepsSettingsOfOthers(t *testing.T) {
	t.Parallel()
	const theirs = "{\"permissions\": {\"deny\": [\"Bash(mine *)\"]}}\n"
	for _, word := range []string{"install", "rollback", "remove"} {
		folder := filepath.Join(t.TempDir(), "layer")
		hooktest.Put(t, folder, "managed-settings.json", theirs)
		code, output := layer(t, folder, word, 0)
		kept, err := os.ReadFile(filepath.Join(folder, "managed-settings.json"))
		if code != 1 || err != nil || string(kept) != theirs || !strings.Contains(output, "Nothing was changed") {
			t.Errorf("%s: exit %d, %q, %v: %s", word, code, kept, err, output)
		}
	}
	replaced := newLayer(t)
	hooktest.Put(t, replaced, "managed-settings.json", theirs)
	if code, output := layer(t, replaced, "remove", 0); code != 1 || !strings.Contains(output, "Nothing was changed") {
		t.Errorf("settings that replaced ours later are not ours to remove: exit %d: %s", code, output)
	}
	folder := newLayer(t)
	hooktest.Put(t, folder, "managed-settings.json", "{\"hooks\": \"bin/agent-standards\"}\n")
	hooktest.Must(t, os.RemoveAll(filepath.Join(folder, "bin")))
	if code, output := layer(t, folder, "install", 0); code != 0 || state(folder) != "current" {
		t.Errorf("our own settings without the program must be repaired: %s", output)
	}
}
