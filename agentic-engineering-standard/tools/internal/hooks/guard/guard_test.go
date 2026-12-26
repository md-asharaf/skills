package guard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
)

type example struct {
	Command string `json:"command"`
	Path    string `json:"path"`
	Want    string `json:"want"`
}

func examples(t *testing.T, name string) []example {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var found []example
	if err := json.Unmarshal(data, &found); err != nil {
		t.Fatal(err)
	}
	return found
}

func answer(t *testing.T, cli, payload string) string {
	t.Helper()
	t.Setenv("AGENT_GUARD_ALWAYS_ON", "1")
	var out bytes.Buffer
	if err := Run(cli, strings.NewReader(payload), &out); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Decision   string `json:"decision"`
		Permission string `json:"permission"`
		Nested     struct {
			Decision string `json:"permissionDecision"`
		} `json:"hookSpecificOutput"`
	}
	if out.Len() == 0 {
		return Allow
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("%v in %q", err, out.String())
	}
	return reply.Decision + reply.Permission + reply.Nested.Decision
}

func encoded(t *testing.T, value string) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func payloads(kind, value string) map[string]string {
	if kind == "command" {
		return map[string]string{
			hook.Claude:      `{"cwd":"/x","tool_name":"Bash","tool_input":{"command":` + value + `}}`,
			hook.Antigravity: `{"cwd":"/x","toolCall":{"name":"run_command","args":{"CommandLine":` + value + `}}}`,
			hook.Cursor:      `{"hook_event_name":"beforeShellExecution","command":` + value + `,"workspace_roots":["/x"]}`,
		}
	}
	return map[string]string{
		hook.Claude:      `{"cwd":"/x","tool_name":"Edit","tool_input":{"file_path":` + value + `}}`,
		hook.Antigravity: `{"cwd":"/x","toolCall":{"name":"write_to_file","args":{"TargetFile":` + value + `}}}`,
		hook.Cursor:      `{"hook_event_name":"preToolUse","tool_name":"StrReplace","tool_input":{"file_path":` + value + `},"workspace_roots":["/x"]}`,
	}
}

func useLocalDocker(t *testing.T) {
	t.Helper()
	for _, name := range dockerNames {
		t.Setenv(name, "")
	}
}

func TestDockerHostInTheEnvironment(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	payload := payloads("command", encoded(t, "docker exec db psql"))[hook.Claude]
	for _, name := range dockerNames {
		for value, want := range map[string]string{"": Allow, "unix:///run/docker.sock": Allow, "ssh://live": Ask} {
			useLocalDocker(t)
			t.Setenv(name, value)
			if got := answer(t, hook.Claude, payload); got != want {
				t.Errorf("%s=%s want=%s got=%s", name, value, want, got)
			}
		}
	}
}

func TestCommandsAndFiles(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	useLocalDocker(t)
	for _, kind := range []string{"command", "path"} {
		for _, item := range examples(t, map[string]string{"command": "commands.json", "path": "files.json"}[kind]) {
			for cli, payload := range payloads(kind, encoded(t, item.Command+item.Path)) {
				if got := answer(t, cli, payload); got != item.Want {
					t.Errorf("%s want=%s got=%s: %q", cli, item.Want, got, item.Command+item.Path)
				}
			}
		}
	}
}

func TestPayloadShapes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, item := range []struct{ label, cli, payload, want string }{
		{"unreadable input", hook.Claude, "not json", Ask},
		{"empty input", hook.Claude, "", Ask},
		{"relative write from a protected folder", hook.Claude, `{"cwd":"/x/.claude","tool_name":"Bash","tool_input":{"command":"rm settings.json"}}`, Ask},
		{"reading a protected file", hook.Claude, `{"tool_name":"Read","tool_input":{"file_path":"/x/.husky/pre-commit"}}`, Allow},
		{"viewing a protected file", hook.Antigravity, `{"toolCall":{"name":"view_file","args":{"AbsolutePath":"/x/.husky/pre-commit"}}}`, Allow},
		{"deleting a protected file", hook.Cursor, `{"hook_event_name":"preToolUse","tool_name":"Delete","tool_input":{"file_path":"/x/.husky/pre-commit"}}`, Ask},
		{"shell before use", hook.Cursor, `{"hook_event_name":"preToolUse","tool_name":"Shell","tool_input":{"command":"git push"}}`, Deny},
		{"unknown write tool", hook.Antigravity, `{"toolCall":{"name":"custom_patch_tool","args":{"Path":"/x/.husky/pre-commit"}}}`, Ask},
		{"unknown shell tool", hook.Antigravity, `{"toolCall":{"name":"custom_exec_tool","args":{"CommandLine":"git push"}}}`, Deny},
		{"arguments as text", hook.Antigravity, `{"toolCall":{"name":"run_command","args":"{\"CommandLine\":\"git push\"}"}}`, Deny},
		{"patch of a protected file", hook.Cursor, `{"tool_name":"apply_patch","tool_input":{"patch":"*** Begin Patch\n*** Update File: /x/src/a.ts\n*** Move to: /x/.husky/pre-commit\n*** End Patch"}}`, Ask},
	} {
		if got := answer(t, item.cli, item.payload); got != item.want {
			t.Errorf("%s: want=%s got=%s", item.label, item.want, got)
		}
	}
}

func TestLinksToTheReviewers(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	base := t.TempDir()
	home, project := filepath.Join(base, "home"), filepath.Join(base, "project")
	reviewers := filepath.Join(home, "skills/agentic-engineering-standard/agents")
	for _, folder := range []string{reviewers, home + "/.claude/agents", project + "/.agents/agents", project + "/.claude", project + "/src"} {
		must(t, os.MkdirAll(folder, 0o755))
	}
	must(t, os.WriteFile(reviewers+"/reviewer.md", []byte("x"), 0o644))
	must(t, os.Symlink(reviewers+"/reviewer.md", home+"/.claude/agents/reviewer.md"))
	must(t, os.Symlink(reviewers+"/reviewer.md", project+"/.agents/agents/reviewer.md"))
	must(t, os.Symlink("../.agents/agents", project+"/.claude/agents"))
	t.Setenv("HOME", home)
	for path, want := range map[string]string{
		"~/.claude/agents/reviewer.md": Ask, ".agents/agents/reviewer.md": Ask, ".claude/agents/reviewer.md": Ask,
		".agents/agents/own.md": Allow, ".claude/agents/new.md": Allow,
	} {
		edit := `{"cwd":` + encoded(t, project) + `,"tool_name":"Edit","tool_input":{"file_path":` + encoded(t, path) + `}}`
		if got := answer(t, hook.Claude, edit); got != want {
			t.Errorf("edit %s: want=%s got=%s", path, want, got)
		}
		checkCommand(t, project, "echo x > "+path, want)
	}
	checkCommand(t, project, "cd .claude/agents && sed -i s/a/b/ reviewer.md", Ask)
	checkCommand(t, project, "cd ~/.claude/agents && sed -i s/a/b/ reviewer.md", Ask)
	checkCommand(t, project, "cp src/a.md .claude/agents/reviewer.md", Ask)
	checkCommand(t, project, "cp .claude/agents/reviewer.md src/a.md", Allow)
}

func checkCommand(t *testing.T, dir, command, want string) {
	t.Helper()
	if got := answer(t, hook.Claude, `{"cwd":`+encoded(t, dir)+`,"tool_name":"Bash","tool_input":{"command":`+encoded(t, command)+`}}`); got != want {
		t.Errorf("want=%s got=%s: %q", want, got, command)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestDiscardingOneFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	project := t.TempDir()
	must(t, os.WriteFile(project+"/a.ts", nil, 0o644))
	checkCommand(t, project, "git checkout a.ts", Ask)
	checkCommand(t, project, "git checkout v1.2", Allow)
}

func TestProjectProtectedPaths(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	project := t.TempDir()
	must(t, os.MkdirAll(project+"/.agents", 0o755))
	must(t, os.MkdirAll(project+"/apps/api", 0o755))
	must(t, os.WriteFile(project+"/.agents/protected-paths.txt", []byte("# own\nconfig/prod.yml # live\n"), 0o644))
	checkCommand(t, project, "echo x > config/prod.yml", Ask)
	checkCommand(t, project+"/apps/api", "echo x > ../../config/prod.yml", Ask)
	checkCommand(t, project, "echo x > config/dev.yml", Allow)
}

func TestSwitch(t *testing.T) {
	t.Setenv("AGENT_GUARD_ALWAYS_ON", "")
	folder := t.TempDir()
	if switchedOff(folder + "/guard.off") {
		t.Error("a missing switch file must leave the guard on")
	}
	must(t, os.Mkdir(folder+"/folder", 0o755))
	if switchedOff(folder + "/folder") {
		t.Error("a folder must leave the guard on")
	}
	must(t, os.WriteFile(folder+"/guard.off", nil, 0o644))
	if !switchedOff(folder + "/guard.off") {
		t.Error("the switch file must turn the guard off")
	}
	t.Setenv("AGENT_GUARD_ALWAYS_ON", "1")
	if switchedOff(folder + "/guard.off") {
		t.Error("forced checks must ignore the switch file")
	}
}

func TestDecisionLog(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	checkCommand(t, "/x/shop", "git push origin secret-branch", Deny)
	checkCommand(t, "/x/shop", "git status", Allow)
	data, err := os.ReadFile(state + "/agent-guard/decisions.jsonl")
	must(t, err)
	if lines := strings.Count(string(data), "\n"); lines != 1 {
		t.Errorf("want one entry, got %d", lines)
	}
	var entry logEntry
	must(t, json.Unmarshal(data, &entry))
	if entry.Project != "shop" || entry.CLI != hook.Claude || entry.Decision != Deny || entry.Reason == "" || entry.Time == 0 {
		t.Errorf("incomplete entry: %+v", entry)
	}
	if strings.Contains(string(data), "secret-branch") {
		t.Error("the log must not hold command text")
	}
	t.Setenv("XDG_STATE_HOME", "/dev/null")
	checkCommand(t, "/x/shop", "git push", Deny)
}
