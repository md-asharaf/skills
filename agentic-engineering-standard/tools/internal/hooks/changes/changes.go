package changes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/project"
	"agent-standards/internal/shell"
)

const (
	listLimit = 15
	title     = "Rule files changed and not pushed yet (nothing was blocked; look at these before you push):"
	note      = "Repeat this list in your final report to the user, with the reason for each change."
)

var (
	ruleFiles = regexp.MustCompile(`(^|/)(?:` + strings.Join([]string{
		`(?:AGENTS|CLAUDE|GEMINI|HARD-RULES)\.md$|\.(?:cursor|windsurf)rules$|(?:agent-setup|managed-settings)\.json$|\.(?:agents|claude|codex|cursor)/`,
		`agentic-engineering-standard/(?:enforcement|scripts|rules|agents|tools)/`,
		`\.husky/|\.pre-commit-config\.ya?ml$|lefthook\.ya?ml$|scripts/(?:verify|checks|gates)`,
		`\.(?:github|circleci)/|\.gitlab-ci\.ya?ml$|Jenkinsfile|(?:azure|bitbucket)-pipelines\.ya?ml$`,
		`(?:eslint|stylelint|cspell|vitest|jest|playwright)\.config\.|\.eslintrc|\.?stylelintrc|biome\.jsonc?$|eslint-config[^/]*(?:/|$)|\.?cspell\.json$|tsconfig[\w.-]*\.json$|\.dependency-cruiser`,
		`\.?ruff\.toml$|(?:mypy|pytest)\.ini$|pyrightconfig\.json$|\.importlinter$|setup\.cfg$`,
		`\.gitleaksignore$|\.?gitleaks\.toml$|\.?semgrep\.ya?ml$|\.golangci\.ya?ml$|(?:clippy|deny|rustfmt)\.toml$`,
		`phpstan\.neon|psalm\.xml$|deptrac\.ya?ml$|analysis_options\.yaml$|Directory\.Build\.props$|\.editorconfig$`,
		`(?:package|composer)\.json$|(?:pyproject|Cargo)\.toml$|requirements[\w.-]*\.txt$|go\.mod$|pubspec\.yaml$|Gemfile$`,
		`pom\.xml$|build\.gradle(?:\.kts)?$|[\w.-]+\.csproj$`,
	}, "|") + `)`)
	turnedOff = regexp.MustCompile(`['"]?([@\w][\w@/.-]*)['"]?\s*:\s*\[?\s*(?:['"]off['"]|0\b)`)
)

func Run(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	event, _ := call.Payload.Text("hook_event_name")
	if cli != hook.Claude || (event != "PostToolUse" && event != "Stop") {
		return nil
	}
	folders := []string{call.Dir}
	if event == "PostToolUse" {
		folders = commitFolders(call)
	}
	var sections, seen []string
	for _, folder := range folders {
		root := project.Root(folder)
		if root == "" || slices.Contains(seen, root) {
			continue
		}
		seen = append(seen, root)
		if _, hasCommit := git(root, "rev-parse", "--verify", "--quiet", "HEAD"); !hasCommit {
			continue
		}
		base := lastSharedCommit(root)
		if summary := ruleChanges(root, base); isNew(root, base, summary) {
			sections = append(sections, filepath.Base(root)+"\n"+summary)
		}
	}
	if len(sections) == 0 {
		return nil
	}
	shown := title + "\n" + strings.Join(sections, "\n")
	if event == "Stop" {
		return hook.ShowUser(out, event, shown, "")
	}
	return hook.ShowUser(out, event, shown, shown+"\n"+note)
}

func commitFolders(call hook.Call) []string {
	commands, err := shell.Parse(call.Command, call.Dir)
	if err != nil {
		return nil
	}
	var folders []string
	for _, command := range commands {
		if command.Name() != "git" || !slices.Contains(command.Args, "commit") {
			continue
		}
		for _, folder := range command.Dirs {
			if at := slices.Index(command.Args, "-C"); at >= 0 && at+1 < len(command.Args) {
				folder = shell.Join(folder, command.Args[at+1])
			}
			folders = append(folders, folder)
		}
	}
	return folders
}

func ruleChanges(root, base string) string {
	listing, compared := "", false
	if base != "" {
		listing, compared = compare(root, "--no-renames", "--name-status", "-z", base)
	}
	untracked, listed := git(root, "ls-files", "--others", "--exclude-standard", "-z")
	if !compared || !listed {
		return "  git did not answer; look at the changed files yourself"
	}
	changed := map[string]string{}
	fields := strings.Split(listing, "\x00")
	for index := 0; index+1 < len(fields); index += 2 {
		changed[fields[index+1]] = fields[index]
	}
	for name := range strings.SplitSeq(untracked, "\x00") {
		if name != "" {
			changed[name] = "A"
		}
	}
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(changed)), func(name string) bool { return !ruleFiles.MatchString(name) })
	described := names[:min(len(names), listLimit*2)]
	var lines []string
	for _, name := range described {
		if text := describe(root, base, name, changed[name]); text != "" {
			lines = append(lines, "  "+name+": "+text)
		}
	}
	hidden := max(0, len(lines)-listLimit) + len(names) - len(described)
	lines = lines[:min(len(lines), listLimit)]
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("  ... and %d more", hidden))
	}
	return strings.Join(lines, "\n")
}

func describe(root, base, name, status string) string {
	switch status {
	case "D":
		return "deleted"
	case "A":
		return "new file"
	}
	if path.Base(name) == "package.json" {
		before, _ := git(root, "show", base+":"+name)
		after, err := os.ReadFile(filepath.Join(root, name))
		if changes, readable := packageChanges(before, string(after)); err == nil && readable {
			return changes
		}
	}
	if names := rulesTurnedOff(root, base, name); len(names) > 0 {
		return "turned off " + strings.Join(names, ", ")
	}
	return "changed"
}

func rulesTurnedOff(root, base, name string) []string {
	listing, _ := compare(root, "-U0", base, "--", name)
	found := map[byte]map[string]bool{'+': {}, '-': {}}
	for line := range strings.Lines(listing) {
		if line[0] != '+' && line[0] != '-' {
			continue
		}
		for _, match := range turnedOff.FindAllStringSubmatch(line, -1) {
			found[line[0]][match[1]] = true
		}
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(found['+'])), func(rule string) bool { return found['-'][rule] })
}

func isNew(root, base, summary string) bool {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return summary != ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	actual, err := filepath.EvalSymlinks(root)
	if err != nil {
		actual = root
	}
	sum := sha256.Sum256([]byte(actual))
	marker := filepath.Join(state, "agent-guard", "rule-changes", hex.EncodeToString(sum[:])[:24])
	shown := base + "\n" + summary
	if summary == "" {
		forget(marker)
		return false
	}
	earlier, err := os.ReadFile(marker)
	if err == nil && string(earlier) == shown {
		return false
	}
	if os.MkdirAll(filepath.Dir(marker), 0o755) != nil || os.WriteFile(marker, []byte(shown), 0o644) != nil {
		forget(marker)
	}
	return true
}

func forget(marker string) {
	if err := os.Remove(marker); err != nil {
		return
	}
}
