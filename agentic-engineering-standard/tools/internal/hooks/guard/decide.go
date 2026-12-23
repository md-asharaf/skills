package guard

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

type rule func(shell.Command) string

var (
	denyRules = []rule{gitDenied, hooksSkipped, ownerOnly, migrates}
	askRules  = []rule{gitDiscards, settingsChosen, deletesFolders, opensDatabase, addsDependency, runsDownload}

	searchTools   = []string{"grep", "egrep", "fgrep", "rg", "ag", "echo", "printf", "man", "which", "type"}
	skipVariable  = regexp.MustCompile(`^(?:HUSKY=0$|HUSKY_SKIP|PRE_COMMIT_ALLOW_NO_CONFIG|LEFTHOOK=(?:0|false)$)`)
	hookRunners   = []string{"git", "pre-commit", "lefthook", "husky"}
	databaseTools = []string{"psql", "pg_restore", "dropdb", "mysql", "mongosh", "mongo", "redis-cli", "sqlcmd", "sqlite3"}
	informational = []string{"--version", "-version", "--help"}
	downloaders   = []string{"curl", "wget", "base64"}
)

func Decide(command, dir string, protected protection) Verdict {
	commands, err := shell.Parse(command, dir)
	if err != nil {
		return Verdict{Ask, "The command could not be read, so it was not checked."}
	}
	shareExports(commands)
	if reason := firstReason(commands, denyRules); reason != "" {
		return Verdict{Deny, reason}
	}
	if slices.ContainsFunc(commands, func(c shell.Command) bool { return protected.changedBy(c) }) {
		return Verdict{Ask, "This command may change a git hook, a permission file or part of the review. Only the user approves such changes."}
	}
	if reason := firstReason(commands, askRules); reason != "" {
		return Verdict{Ask, reason}
	}
	if slices.ContainsFunc(commands, func(c shell.Command) bool { return c.Unread != "" }) {
		return Verdict{Ask, "Part of the command could not be read, so it was not checked."}
	}
	return Verdict{Decision: Allow}
}

func shareExports(commands []shell.Command) {
	var exported []string
	for index := range commands {
		if commands[index].Name() == "export" {
			exported = append(exported, commands[index].Assignments...)
		} else {
			commands[index].Assignments = append(slices.Clone(exported), commands[index].Assignments...)
		}
	}
}

func firstReason(commands []shell.Command, rules []rule) string {
	for _, check := range rules {
		for _, c := range commands {
			if reason := check(c); reason != "" {
				return reason
			}
		}
	}
	return ""
}

func hooksSkipped(c shell.Command) string {
	name := c.Name()
	skips := slices.ContainsFunc(c.Assignments, func(item string) bool {
		return skipVariable.MatchString(item) || (strings.HasPrefix(item, "SKIP=") && slices.Contains(hookRunners, name))
	})
	if skips || (name != "git" && !slices.Contains(searchTools, name) && slices.Contains(c.Args, "--no-verify")) {
		return "Hooks are never bypassed."
	}
	return ""
}

func ownerOnly(c shell.Command) string {
	name, operands := c.Name(), operands(c)
	first := ""
	if len(operands) > 0 {
		first = operands[0]
	}
	written := c.WriteTargets()
	if name == "mkdir" {
		written = append(written, operands...)
	}
	switchesOff := name != "rm" && slices.ContainsFunc(written, func(target string) bool { return filepath.Base(target) == "guard.off" })
	switch {
	case switchesOff, (name == "claude-guard" || name == "claude-guard.sh") && first == "off":
		return "Only the user turns the guard off. Ask the user to run `claude-guard off`."
	case name == "managed-layer.sh" && (first == "remove" || first == "rollback"):
		return "Only the user removes or restores the global hooks."
	case !slices.Contains(searchTools, name) && slices.Contains(c.Args, "--dangerously-skip-permissions"):
		return "Permission checks are never bypassed."
	}
	return ""
}

func settingsChosen(c shell.Command) string {
	name := c.Name()
	isLevel := func(arg string) bool { return arg == "--level" || strings.HasPrefix(arg, "--level=") }
	runsProgram := slices.ContainsFunc(c.Args, func(arg string) bool { return filepath.Base(arg) == "agent-standards" }) && slices.Contains(c.Args, "setup")
	switch {
	case slices.Contains(searchTools, name):
		return ""
	case slices.Contains(c.Args, "--record-known"):
		return "Records existing rule problems so that they are no longer reported."
	case (name == "setup-project.sh" || runsProgram) && slices.ContainsFunc(c.Args, isLevel):
		return "Chooses how strict this project's setup is."
	}
	return ""
}

func opensDatabase(c shell.Command) string {
	if !slices.Contains(databaseTools, c.Name()) {
		return ""
	}
	inMemory := c.Name() == "sqlite3" && slices.Contains(c.Args, ":memory:")
	if inMemory || slices.ContainsFunc(c.Args, func(arg string) bool { return slices.Contains(informational, arg) }) {
		return ""
	}
	return "Runs commands against a database."
}

func runsDownload(c shell.Command) string {
	isDownload := func(name string) bool { return slices.Contains(downloaders, name) }
	name := c.Name()
	args := c.Args[min(1, len(c.Args)):]
	isInformational := slices.ContainsFunc(args, func(arg string) bool { return slices.Contains(informational, arg) })
	readsInput := shell.IsShell(name) && shell.ReadShell(args).ReadsInput || (name == "source" || name == ".") && len(args) > 0 && shell.IsInput(args[0]) || shell.IsInterpreter(name) && c.Script == "" && (len(shell.Operands(args)) == 0 || shell.IsInput(shell.Operands(args)[0])) && !isInformational
	substituted := slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "<(") })
	hasCode := name == "eval" || shell.IsShell(name) && shell.ReadShell(args).HasCode
	sourced := substituted && (shell.IsShell(name) || name == "source" || name == ".")
	if (readsInput && slices.ContainsFunc(c.Upstream, isDownload)) || ((hasCode || sourced) && slices.ContainsFunc(c.Sources, isDownload)) {
		return "Pipes remote or encoded output directly to a shell."
	}
	return ""
}

func operands(c shell.Command) []string {
	if len(c.Args) == 0 {
		return nil
	}
	return shell.Operands(c.Args[1:])
}
