package edits

import (
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/project"
	"agent-standards/internal/rules"
)

const mostShown = 15

var finalReasons = strings.Fields("USER_CANCELED MAX_INVOCATIONS MAX_FORCED_INVOCATIONS MAX_TOKEN_BUDGET_EXCEEDED ERROR TERMINAL_CUSTOM_HOOK")

func AfterEdit(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	if call.Action == hook.Read {
		return hook.EditResult(out, cli, "")
	}
	byRoot := map[string][]string{}
	var roots []string
	for _, name := range call.Paths {
		if !filepath.IsAbs(name) {
			name = filepath.Join(call.Dir, name)
		}
		actual, err := filepath.EvalSymlinks(name)
		if err != nil || !project.IsFile(actual) {
			continue
		}
		root := checkedRoot(filepath.Dir(actual))
		if root == "" {
			continue
		}
		if byRoot[root] == nil {
			roots = append(roots, root)
		}
		byRoot[root] = append(byRoot[root], actual)
	}
	var problems []string
	for _, root := range roots {
		problems = append(problems, check(root, byRoot[root])...)
	}
	return hook.EditResult(out, cli, explain("This edit breaks project rules. Fix these before continuing:", problems))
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
	problems := check(root, uncommitted(root))
	return hook.StopResult(out, cli, explain("Uncommitted changes break project rules. Fix these before finishing:", problems))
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
