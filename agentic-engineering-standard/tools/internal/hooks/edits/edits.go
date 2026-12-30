package edits

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/project"
	"agent-standards/internal/rules"
)

const (
	mostShown      = 15
	longestCommand = 10 * time.Minute
	clockSlack     = 5 * time.Second
)

var finalReasons = strings.Fields("USER_CANCELED MAX_INVOCATIONS MAX_FORCED_INVOCATIONS MAX_TOKEN_BUDGET_EXCEEDED ERROR TERMINAL_CUSTOM_HOOK")

func AfterEdit(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	if call.RunsShell() && strings.Contains(call.Command, "cd ") {
		call.Dir = folderBefore(call)
	}
	started := startOf(call)
	byRoot := map[string][]string{}
	var roots []string
	for _, written := range call.WrittenFiles() {
		for _, name := range written.Places {
			actual, err := filepath.EvalSymlinks(name)
			if err != nil || !isWritten(actual, written.IsSure, started) {
				continue
			}
			root := checkedRoot(filepath.Dir(actual))
			if root == "" || slices.Contains(byRoot[root], actual) {
				continue
			}
			if byRoot[root] == nil {
				roots = append(roots, root)
			}
			byRoot[root] = append(byRoot[root], actual)
		}
	}
	var problems []string
	for _, root := range roots {
		problems = append(problems, check(root, byRoot[root])...)
	}
	event, _ := call.Payload.Text("hook_event_name")
	return hook.EditResult(out, cli, event, explain("This edit breaks project rules. Fix these before continuing:", problems))
}

func folderBefore(call hook.Call) string {
	id, _ := call.Payload.Text("tool_use_id")
	folder := call.Dir
	for _, transcript := range call.Payload.Transcripts() {
		err := hook.EachEntry(transcript, func(entry hook.Entry, _ int) {
			for _, use := range entry.Calls() {
				if id != "" && use.ID == id {
					folder = use.Dir
				}
			}
		})
		if err != nil {
			return call.Dir
		}
	}
	return folder
}

func startOf(call hook.Call) time.Time {
	took := time.Duration(call.Payload.Number("duration_ms")) * time.Millisecond
	if took <= 0 {
		took = longestCommand
	}
	return time.Now().Add(-took - clockSlack)
}

func isWritten(name string, isSure bool, started time.Time) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular() && (isSure || !info.ModTime().Before(started))
}

func BeforeStop(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	reason, _ := call.Payload.Text("terminationReason")
	isFinal := slices.Contains(finalReasons, reason) || call.Payload.True("continuationActive") || call.Payload.True("stop_hook_active")
	root := ""
	if !isFinal {
		root = checkedRoot(call.Dir)
	}
	if root == "" {
		return hook.StopResult(out, cli, "")
	}
	names := uncommitted(root)
	problems := check(root, names)
	if len(problems) > 0 {
		problems = check(root, ownFiles(call, root, names))
	}
	return hook.StopResult(out, cli, explain("Uncommitted changes of this session break project rules. Fix these before finishing:", problems))
}

func check(root string, names []string) []string {
	err := rules.WriteCounts(root, names)
	problems := rules.Files(root, names)
	if err != nil {
		problems = append(problems, "the open item counts could not be written: "+err.Error())
	}
	return problems
}

func checkedRoot(folder string) string {
	actual, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return ""
	}
	root := project.Root(actual)
	isSetUp := root != "" && (project.Exists(filepath.Join(root, ".skills")) || project.Exists(filepath.Join(root, "scripts/checks")))
	if !isSetUp || project.Level(root) != project.Full {
		return ""
	}
	return root
}

func uncommitted(root string) []string {
	command := exec.Command("git", "status", "--porcelain", "-uall", "--no-renames", "-z")
	command.Dir = root
	listing, err := command.Output()
	if err != nil {
		return nil
	}
	var names []string
	for entry := range strings.SplitSeq(string(listing), "\x00") {
		if len(entry) > 3 {
			names = append(names, entry[3:])
		}
	}
	return names
}

func explain(title string, problems []string) string {
	if len(problems) == 0 {
		return ""
	}
	shown := slices.Clone(problems[:min(len(problems), mostShown)])
	if more := len(problems) - len(shown); more > 0 {
		shown = append(shown, fmt.Sprintf("... and %d more", more))
	}
	return title + "\n" + strings.Join(shown, "\n")
}
