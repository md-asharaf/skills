package edits

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	marks := map[string]string{hook.Claude: `"decision":"block"`, hook.Antigravity: `"overwriteResult":`}
	quiet := map[string]string{hook.Claude: "", hook.Antigravity: "{}"}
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

func TestAfterShellWrites(t *testing.T) {
	root := newProject(t)
	run := func(command string, milliseconds int) string {
		t.Helper()
		data, err := json.Marshal(map[string]any{"cwd": root, "hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_input": map[string]string{"command": command}, "duration_ms": milliseconds})
		hooktest.Must(t, err)
		var out bytes.Buffer
		hooktest.Must(t, AfterEdit(hook.Claude, bytes.NewReader(data), &out))
		return out.String()
	}
	for command, isStopped := range map[string]bool{
		"cat > src/bad.ts <<'E'\nx\nE":                                 true,
		"python3 - <<'E'\nopen('src/bad.ts', 'w').write('x')\nE":       true,
		"sed -i 's/1/2/' src/*.ts":                                     true,
		"for f in bad good; do sed -i 's/1/2/' src/$f.ts; done":        true,
		"cat > src/good.ts <<'E'\nx\nE":                                false,
		"cat src/bad.ts":                                               false,
		"git add src/bad.ts && git commit -m 'fix: x'":                 false,
		"cat > gone.ts <<'E'\nx\nE\nrm gone.ts":                        false,
		"python3 - <<'E'\nprint(open('src/bad.ts').read())\nE":         false,
		"cat > src/good.ts <<'E'\nx\nE\ngrep -n const src/bad.ts | wc": false,
	} {
		if got := run(command, 10); strings.Contains(got, "src/bad.ts:1 comment") != isStopped {
			t.Errorf("%s: %q", command, got)
		}
	}
	earlier := time.Now().Add(-time.Minute)
	hooktest.Must(t, os.Chtimes(filepath.Join(root, "src/bad.ts"), earlier, earlier))
	if got := run("for f in src/bad.ts; do cat $f; done; for f in src/good.ts; do sed -i 's/1/2/' $f; done", 10); got != "" {
		t.Errorf("a file that another loop only read: %q", got)
	}
	if got := run("mv /elsewhere/bad.ts src/bad.ts", 10); !strings.Contains(got, "src/bad.ts:1 comment") {
		t.Errorf("a moved file keeps its old time: %q", got)
	}
	reads := "python3 - <<'E'\nold = open('src/bad.ts').read()\nopen('src/good.ts', 'w').write(old)\nE"
	if got := run(reads, 10); got != "" {
		t.Errorf("a file that the command only read: %q", got)
	}
	if got := run(reads, 90_000); !strings.Contains(got, "src/bad.ts:1 comment") {
		t.Errorf("a slow command may have written it: %q", got)
	}
	if got := run(reads, 0); !strings.Contains(got, "src/bad.ts:1 comment") {
		t.Errorf("without a time every recent file counts: %q", got)
	}
}

func TestAfterShellWritesInAnotherFolder(t *testing.T) {
	root := newProject(t)
	hooktest.Put(t, root, "talk.jsonl", `{"type":"assistant","cwd":"`+root+`","message":{"content":[{"type":"tool_use","id":"one","name":"Bash","input":{}}]}}`+"\n")
	call := map[string]any{
		"cwd": filepath.Join(root, "src"), "hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_use_id": "one", "duration_ms": 10,
		"transcript_path": filepath.Join(root, "talk.jsonl"), "tool_input": map[string]string{"command": "cd src && echo x > bad.ts"},
	}
	ask := func() string {
		data, err := json.Marshal(call)
		hooktest.Must(t, err)
		var out bytes.Buffer
		hooktest.Must(t, AfterEdit(hook.Claude, bytes.NewReader(data), &out))
		return out.String()
	}
	if got := ask(); !strings.Contains(got, `"decision":"block"`) || !strings.Contains(got, "src/bad.ts:1 comment") {
		t.Errorf("the payload names the folder after the command: %q", got)
	}
	call["hook_event_name"] = "PostToolUseFailure"
	if got := ask(); !strings.Contains(got, `"hookEventName":"PostToolUseFailure"`) || !strings.Contains(got, "src/bad.ts:1 comment") || strings.Contains(got, "decision") {
		t.Errorf("a failed command can only get a note: %q", got)
	}
}

func TestStopNamesOnlyWhatThisSessionWrote(t *testing.T) {
	entry := func(tool, key, value string) string {
		data, err := json.Marshal(map[string]string{key: value})
		hooktest.Must(t, err)
		return `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"` + tool + `","input":` + string(data) + `}]}}` + "\n"
	}
	for name, item := range map[string]struct {
		file, talk string
		isNamed    bool
	}{
		"written by the edit tool":      {"talk.jsonl", entry("Edit", "file_path", "src/bad.ts"), true},
		"written from the shell":        {"talk.jsonl", entry("Bash", "command", "cd src && cat > bad.ts <<'E'\nx\nE"), true},
		"staged by this session":        {"talk.jsonl", entry("Bash", "command", "git add src/good.ts src/bad.ts"), true},
		"written with a star":           {"talk.jsonl", entry("Bash", "command", "sed -i 's/1/2/' src/*.ts"), true},
		"written in a loop":             {"talk.jsonl", entry("Bash", "command", "for f in src/bad.ts; do sed -i 's/1/2/' \"$f\"; done"), true},
		"moved by git":                  {"talk.jsonl", entry("Bash", "command", "git mv src/old.ts src/bad.ts"), true},
		"written by a script":           {"talk.jsonl", entry("Bash", "command", "python3 - <<'E'\nopen('src/bad.ts', 'w').write('x')\nE"), true},
		"written under a computed name": {"talk.jsonl", entry("Bash", "command", "python3 - <<'E'\n(Path('src') / 'bad.ts').write_text('x')\nE"), false},
		"another file read by a script": {"talk.jsonl", entry("Bash", "command", "python3 - <<'E'\nold = open('lib/bad.ts').read()\nopen('out.txt', 'w').write(old)\nE"), false},
		"written to an unknown folder":  {"talk.jsonl", entry("Bash", "command", "OUT=$(mktemp -d); echo x > $OUT/bad.ts; cp a.txt \"$TMPDIR/bad.ts\""), false},
		"staged in an unknown folder":   {"talk.jsonl", entry("Bash", "command", "git -C $OUT add bad.ts; git add $OUT/bad.ts"), false},
		"moved to an unknown folder":    {"talk.jsonl", entry("Bash", "command", "git mv a.ts $OUT/bad.ts"), false},
		"written by a script elsewhere": {"talk.jsonl", entry("Bash", "command", "python3 - <<'E'\nopen('/nowhere/bad.ts', 'w').write('x')\nE"), false},
		"staged with the folder":        {"talk.jsonl", entry("Bash", "command", "git -C src add ."), true},
		"committed with that word":      {"talk.jsonl", entry("Bash", "command", "git commit -m add"), false},
		"written by a subagent":         {"talk/subagents/agent-a.jsonl", entry("Edit", "file_path", "src/bad.ts"), true},
		"written by another session":    {"talk.jsonl", entry("Edit", "file_path", "src/good.ts"), false},
		"only looked at":                {"talk.jsonl", entry("Bash", "command", "git diff -- src/bad.ts; cat src/bad.ts"), false},
		"another file of that name":     {"talk.jsonl", entry("Edit", "file_path", "lib/bad.ts"), false},
		"nothing written":               {"talk.jsonl", "", false},
	} {
		root := newProject(t)
		hooktest.Put(t, root, "lib/bad.ts", "export const b = 1;\n")
		talks := t.TempDir()
		hooktest.Put(t, talks, "talk.jsonl", "")
		hooktest.Put(t, talks, item.file, strings.ReplaceAll(item.talk, `"type":"assistant"`, `"type":"assistant","cwd":"`+root+`"`))
		payload := map[string]string{"cwd": root, "transcript_path": filepath.Join(talks, "talk.jsonl")}
		if got := hooktest.Ask(t, BeforeStop, hook.Claude, payload); strings.Contains(got, "src/bad.ts:1 comment") != item.isNamed {
			t.Errorf("%s: %q", name, got)
		}
	}
	root := newProject(t)
	if got := hooktest.Ask(t, BeforeStop, hook.Claude, map[string]string{"cwd": root, "transcript_path": filepath.Join(root, "missing.jsonl")}); !strings.Contains(got, "src/bad.ts:1 comment") {
		t.Errorf("without a transcript every changed file counts: %q", got)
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
