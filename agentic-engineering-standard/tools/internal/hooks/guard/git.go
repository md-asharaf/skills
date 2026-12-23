package guard

import (
	"os"
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

const (
	hooksRedirected = "Hooks are never redirected."
	discards        = "Discards changes."
)

var (
	gitValueFlags    = []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env", "--super-prefix"}
	hookedCommands   = []string{"commit", "merge", "am", "rebase", "push", "pull", "cherry-pick", "revert"}
	commitValueFlags = "mFCctSu"
	configReadFlags  = []string{"--local", "--global", "--system", "--worktree", "--show-origin", "--show-scope", "--get", "--get-all"}
	rebaseControls   = []string{"--abort", "--continue", "--skip", "--quit", "--show-current-patch"}
	branchCreation   = []string{"-b", "-B", "--orphan", "-t", "--track"}
)

func splitGit(c shell.Command) (global []string, verb string, args []string) {
	if c.Name() != "git" {
		return nil, "", nil
	}
	args = c.Args[1:]
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		taken := 1
		if slices.Contains(gitValueFlags, args[0]) && len(args) > 1 {
			taken = 2
		}
		global = append(global, args[:taken]...)
		args = args[taken:]
	}
	if len(args) == 0 {
		return global, "", nil
	}
	return global, args[0], args[1:]
}

func gitDenied(c shell.Command) string {
	global, verb, args := splitGit(c)
	if slices.ContainsFunc(append(global, c.Assignments...), namesHooksPath) {
		return hooksRedirected
	}
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	switch {
	case verb == "push", verb == "send-pack", verb == "subtree" && first == "push":
		return "Pushing is done by the user after reviewing the diff. Ask the user to run `! git push`."
	case verb == "filter-branch", verb == "filter-repo":
		return "Rewriting history needs the user."
	case slices.Contains(hookedCommands, verb) && skipsHooks(verb, args):
		return "Hooks are never bypassed."
	case verb == "config" && slices.ContainsFunc(args, namesHooksPath) && (c.ViaXargs || !onlyReads(args)):
		return hooksRedirected
	}
	return ""
}

func namesHooksPath(text string) bool {
	return strings.Contains(strings.ToLower(text), "core.hookspath")
}

func onlyReads(args []string) bool {
	var plain []string
	getter := false
	for _, arg := range args {
		switch {
		case !strings.HasPrefix(arg, "-"):
			plain = append(plain, arg)
		case !slices.Contains(configReadFlags, arg):
			return false
		default:
			getter = getter || strings.HasPrefix(arg, "--get")
		}
	}
	return getter || len(plain) == 1 || plain[0] == "get"
}

func skipsHooks(verb string, args []string) bool {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return false
		}
		if len(arg) >= len("--no-ver") && strings.HasPrefix("--no-verify", arg) {
			return true
		}
		if verb != "commit" {
			continue
		}
		if arg == "--message" || arg == "--file" || arg == "--author" || arg == "--date" {
			index++
			continue
		}
		if !strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "--") {
			continue
		}
		stop := strings.IndexAny(arg[1:], commitValueFlags)
		letters := arg[1:]
		if stop >= 0 {
			letters = arg[1 : stop+1]
		}
		if strings.Contains(letters, "n") {
			return true
		}
		if stop == len(arg)-2 && !strings.ContainsAny(arg[len(arg)-1:], "Su") {
			index++
		}
	}
	return false
}

func gitDiscards(c shell.Command) string {
	global, verb, args := splitGit(c)
	if slices.ContainsFunc(global, func(arg string) bool { return strings.HasPrefix(strings.ToLower(arg), "alias.") }) {
		return "Defines a git shortcut that was not checked."
	}
	has := func(flags ...string) bool {
		return slices.ContainsFunc(args, func(arg string) bool { return slices.Contains(flags, arg) })
	}
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	forced := has("--force") || hasLetter(args, "f")
	switch {
	case verb == "reset" && has("--hard"):
		return "Discards work."
	case verb == "rebase" && !slices.Contains(rebaseControls, first):
		return "Rewrites history."
	case verb == "clean" && forced && !has("--dry-run") && !hasLetter(args, "n"):
		return "Deletes untracked files."
	case verb == "checkout" && (forced || checksOutFiles(c, args)):
		return discards
	case verb == "switch" && (forced || has("--discard-changes")):
		return discards
	case verb == "restore" && (!has("--staged", "-S") || has("--worktree", "-W")):
		return discards
	case verb == "stash" && (first == "drop" || first == "clear"):
		return "Deletes stashed work."
	case verb == "branch" && (hasLetter(args, "D") || (has("--delete", "-d") && forced)):
		return "Deletes a branch."
	case verb == "update-ref" && has("-d", "--stdin"):
		return "Deletes a branch."
	case verb == "worktree" && first == "remove" && forced:
		return "Deletes a worktree with its changes."
	}
	return ""
}

func hasLetter(args []string, letter string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, letter)
	})
}

func checksOutFiles(c shell.Command, args []string) bool {
	if at := slices.Index(args, "--"); at >= 0 {
		return at+1 < len(args)
	}
	if slices.ContainsFunc(args, func(arg string) bool { return slices.Contains(branchCreation, arg) }) {
		return false
	}
	names := shell.Operands(args)
	if len(names) != 1 {
		return len(names) > 1
	}
	if names[0] == "." {
		return true
	}
	return strings.ContainsAny(names[0], "./") && slices.ContainsFunc(c.Located(names[0]), func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	})
}
