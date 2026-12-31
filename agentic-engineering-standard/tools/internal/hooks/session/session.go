package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"agent-standards/internal/coverage"
	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/hooks/inspect"
	"agent-standards/internal/project"
	"agent-standards/internal/source"
)

const taskLimit = 40

var (
	required = map[string][]string{
		project.Full:   {".skills", "TASK.md", "AGENTS.md", "docs/AUDIT_BACKLOG.md"},
		project.Light:  {".skills", "AGENTS.md"},
		project.Client: {".skills"},
	}
	setupSignals = []string{".skills", "TASK.md", "AGENTS.md", "CLAUDE.md", "GEMINI.md", "docs/AUDIT_BACKLOG.md", ".agents", ".claude", ".cursor"}
	memoryFiles  = []string{"TASK.md", "SPEC.md", "AGENTS.md", "docs/README.md", "docs/BACKLOG.md", "docs/AUDIT_BACKLOG.md", "docs/DECISIONS.md"}
)

func Start(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	skills := project.SkillsFolder()
	notes := machineNotes(cli, skills)
	if project.IsFile(filepath.Join(ManagedFolder(), "guard.off")) {
		notes = append(notes, "The guard is switched off in every project by the owner; `claude-guard on` turns it back on.")
	}
	root := project.Root(call.Dir)
	isProject := root != "" && root != skills && slices.ContainsFunc(setupSignals, func(name string) bool { return project.Exists(filepath.Join(root, name)) })
	if isProject {
		notes = append(notes, projectNotes(root)...)
	}
	if reason, _ := call.Payload.Text("source"); reason == "compact" && (isProject || root == skills) {
		notes = append(notes, inspect.AfterCompaction(root)...)
	}
	return hook.SessionNote(out, cli, strings.Join(notes, " "))
}

func ManagedFolder() string {
	if runtime.GOOS == "darwin" {
		return "/Library/Application Support/ClaudeCode"
	}
	return "/etc/claude-code"
}

func machineNotes(cli, skills string) []string {
	standard := filepath.Join(skills, "agentic-engineering-standard")
	if !project.Exists(standard) {
		return nil
	}
	var notes, stale []string
	if current, err := source.Fingerprint(filepath.Join(standard, "tools")); err == nil && current != source.Built {
		stale = append(stale, "the hook program")
	}
	if cli == hook.Claude && !sameSettings(standard) {
		stale = append(stale, "managed-settings.json")
	}
	if len(stale) > 0 {
		notes = append(notes, fmt.Sprintf("The owner's managed layer in %s is out of date (%s). Tell the owner to run %s install.",
			ManagedFolder(), strings.Join(stale, ", "), filepath.Join(standard, "scripts", "managed-layer.sh")))
	}
	if ahead := git(skills, "rev-list", "--count", "@{u}..HEAD"); ahead != "" && ahead != "0" {
		notes = append(notes, "The skills repository has "+ahead+" unpushed commit(s); remind the owner to push it so other machines get them.")
	}
	return notes
}

func sameSettings(standard string) bool {
	wanted, err := os.ReadFile(filepath.Join(standard, "enforcement", "managed-settings.json"))
	if err != nil {
		return false
	}
	installed, err := os.ReadFile(filepath.Join(ManagedFolder(), "managed-settings.json"))
	return err == nil && bytes.Equal(bytes.ReplaceAll(wanted, []byte("/etc/claude-code"), []byte(ManagedFolder())), installed)
}

func projectNotes(root string) []string {
	level := project.Level(root)
	missing := slices.DeleteFunc(slices.Clone(required[level]), func(name string) bool { return project.Exists(filepath.Join(root, name)) })
	if len(missing) > 0 {
		return []string{fmt.Sprintf("This project (%s) is not set up with the owner's standards: missing %s. "+
			"Before any other work, tell the owner in one line and offer to run the project-setup skill "+
			"(/project-setup). Until it is set up, still follow the owner's standards: read all rule files of "+
			"each area you touch and the existing pattern before the first edit.", root, strings.Join(missing, ", "))}
	}
	var notes []string
	if task, err := os.ReadFile(filepath.Join(root, "TASK.md")); err == nil && len(strings.Split(strings.TrimRight(string(task), "\n"), "\n")) > taskLimit {
		notes = append(notes, fmt.Sprintf("TASK.md is over %d lines; move finished work to docs/archive before new work.", taskLimit))
	}
	notes = append(notes, trackingNotes(root)...)
	if level == project.Full {
		notes = append(notes, ruleNotes(root)...)
		notes = append(notes, "Session start: read TASK.md first and check docs/AUDIT_BACKLOG.md, docs/BACKLOG.md, and docs/DECISIONS.md before starting work.")
	}
	return notes
}

func isExcepted(root, name string) bool {
	var settings project.Settings
	data, err := os.ReadFile(project.SettingsPath(root))
	return err == nil && json.Unmarshal(data, &settings) == nil && settings.Exceptions[name] != ""
}

func ruleNotes(root string) []string {
	if isExcepted(root, "rule-answers") {
		return nil
	}
	found, err := coverage.Check(root, project.SkillsFolder(), nil)
	if err != nil {
		return []string{err.Error() + "."}
	}
	count := len(found.Open) + len(found.Changed)
	if count == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d rule file(s) of the standards are new or changed and have no current answer in %s; tell the owner in one line and offer to run /project-setup.", count, coverage.File)}
}

func trackingNotes(root string) []string {
	present := slices.DeleteFunc(slices.Clone(memoryFiles), func(name string) bool { return !project.Exists(filepath.Join(root, name)) })
	if len(present) == 0 {
		return nil
	}
	var notes []string
	ignored := strings.Fields(git(root, append([]string{"check-ignore", "--"}, present...)...))
	if len(ignored) > 0 {
		slices.Sort(ignored)
		notes = append(notes, "Core project memory files are gitignored ("+strings.Join(ignored, ", ")+").")
	}
	if git(root, "rev-parse", "--verify", "HEAD") == "" {
		return notes
	}
	tracked := strings.Fields(git(root, append([]string{"ls-files", "--"}, present...)...))
	untracked := slices.DeleteFunc(present, func(name string) bool { return slices.Contains(ignored, name) || slices.Contains(tracked, name) })
	if len(untracked) > 0 {
		notes = append(notes, "Untracked project memory files ("+strings.Join(untracked, ", ")+"); stage and commit them.")
	}
	return notes
}

func git(folder string, args ...string) string {
	answer, err := exec.Command("git", append([]string{"-C", folder}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(answer))
}
