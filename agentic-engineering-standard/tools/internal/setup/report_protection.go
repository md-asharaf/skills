package setup

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"agent-standards/internal/project"
)

const (
	longestAnswer = 10 * time.Second
	answers       = `{"cwd":%[1]s,"tool_name":"Bash","tool_input":{"command":%[2]s},"command":%[2]s,"workspace_roots":[%[1]s],"toolCall":{"name":"run_command","args":{"CommandLine":%[2]s}}}`
)

type reply struct {
	Decision   string `json:"decision"`
	Permission string `json:"permission"`
	Output     struct {
		Decision string `json:"permissionDecision"`
	} `json:"hookSpecificOutput"`
}

func Protection(args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("protection", flag.ContinueOnError)
	managed := flags.String("managed", managedFolder(), "folder of the installed settings")
	place := flags.String("project", ".", "project whose Cursor and Antigravity hooks are tried")
	if err := flags.Parse(args); err != nil {
		return 2, err
	}
	root, err := filepath.Abs(*place)
	if err != nil {
		return 2, err
	}
	state, err := os.MkdirTemp("", "protection")
	if err != nil {
		return 2, err
	}
	defer os.RemoveAll(state)
	var file struct {
		Hooks map[string][]hookEntry `json:"hooks"`
	}
	if json.Unmarshal([]byte(readFile(filepath.Join(*managed, "managed-settings.json"))), &file) != nil {
		file.Hooks = nil
	}
	var installed []string
	for _, entry := range file.Hooks["PreToolUse"] {
		installed = append(installed, entry.commands()...)
	}
	lines, code := []string{tryHooks("Claude", installed, root, state)}, 0
	for _, tool := range []struct {
		name, file, event string
		read              func(string) (map[string][]string, string)
	}{{"Cursor", cursorHooks, "beforeShellExecution", readCursor}, {"Antigravity", antigravityHooks, "PreToolUse", readAntigravity}} {
		if name := filepath.Join(root, tool.file); project.IsFile(name) {
			found, _ := tool.read(readFile(name))
			lines = append(lines, tryHooks(tool.name, found[tool.event], root, state))
		}
	}
	if slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, "FAIL") }) {
		code = 1
	}
	if project.Exists(filepath.Join(*managed, "guard.off")) {
		lines = append(lines, "NOTE the guard is switched off, so it refuses these only after `claude-guard on`")
	}
	return code, printLines(out, lines...)
}

func tryHooks(name string, commands []string, root, state string) string {
	var refused, missed []string
	for _, try := range forbiddenCommands() {
		if slices.ContainsFunc(commands, func(command string) bool { return isRefused(command, try[1], root, state) }) {
			refused = append(refused, try[0])
		} else {
			missed = append(missed, try[0])
		}
	}
	if len(missed) > 0 {
		return "FAIL " + name + ": not refused: " + strings.Join(missed, ", ")
	}
	return "PASS " + name + ": refused " + strings.Join(refused, ", ")
}

func isRefused(hook, forbidden, root, state string) bool {
	if !strings.Contains(hook, "guard") {
		return false
	}
	folder, err := json.Marshal(root)
	if err != nil {
		return false
	}
	asked, err := json.Marshal(forbidden)
	if err != nil {
		return false
	}
	limit, stop := context.WithTimeout(context.Background(), longestAnswer)
	defer stop()
	command := exec.CommandContext(limit, "/bin/sh", "-c", hook)
	command.Dir = root
	command.Env = append(os.Environ(), "AGENT_GUARD_ALWAYS_ON=1", "XDG_STATE_HOME="+state)
	command.Stdin = strings.NewReader(fmt.Sprintf(answers, folder, asked))
	text, err := command.Output()
	var answer reply
	if err != nil || json.Unmarshal(text, &answer) != nil {
		return false
	}
	return answer.Decision == "deny" || answer.Permission == "deny" || answer.Output.Decision == "deny"
}
