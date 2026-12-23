package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"agent-standards/internal/detect"
	"agent-standards/internal/project"
)

const (
	antigravityHooks = ".agents/hooks.json"
	cursorHooks      = ".cursor/hooks.json"
	deadHooks        = ": calls the removed Python hooks, so nothing guards this tool; "
)

var (
	oldHookFiles = []string{"6124079dda2a2821e6938b13b05c2c68f9177ad645b08420734d51b7e9c9871b", "3a1a332b8c58ad260a2dadf8177b35f9b74153662b8b87e43ea5829c4de0364c"}
	globalHook   = regexp.MustCompile(`(?:enforcement|claude-code|ClaudeCode)["']?/hooks/([\w-]+)\.py|agent-standards["']?\s+([\w-]+)`)
	pythonHook   = regexp.MustCompile(`enforcement/hooks/[\w-]+\.py`)
	flatEvents   = []string{"SessionStart", "Stop", "PreInvocation", "PostInvocation"}
	groupEvents  = []string{"PreToolUse", "PostToolUse"}
	hookNeeds    = map[string][][2]string{
		antigravity: {{"PreToolUse", "guard"}, {"PreToolUse", "inspection-log"}, {"PostToolUse", "post-edit"}, {"PreInvocation", "context-budget"}, {"Stop", "stop"}, {"SessionStart", "session-check"}},
		cursor:      {{"preToolUse", "guard"}, {"preToolUse", "inspection-log"}, {"postToolUse", "post-edit"}, {"beforeShellExecution", "guard"}, {"sessionStart", "session-check"}},
	}
)

type hookEntry struct {
	Matcher *string     `json:"matcher"`
	Command *string     `json:"command"`
	Hooks   []hookEntry `json:"hooks"`
}

func (h hookEntry) commands() []string {
	var found []string
	for _, entry := range append([]hookEntry{h}, h.Hooks...) {
		if entry.Command != nil {
			found = append(found, *entry.Command)
		}
	}
	return found
}

func managedFolder() string {
	switch managed := os.Getenv("AGENT_MANAGED_DIR"); {
	case managed != "":
		return managed
	case runtime.GOOS == "darwin":
		return "/Library/Application Support/ClaudeCode"
	}
	return "/etc/claude-code"
}

func InstalledProgram() string { return filepath.Join(managedFolder(), "bin", "agent-standards") }

func RefusesPush() bool {
	command := exec.Command(InstalledProgram(), "guard", "--cli="+antigravity)
	command.Env = append(os.Environ(), "AGENT_GUARD_ALWAYS_ON=1")
	command.Stdin = strings.NewReader(`{"cwd":".","toolCall":{"name":"run_command","args":{"CommandLine":"git push"}}}`)
	answer, err := command.Output()
	return err == nil && strings.Contains(string(answer), `"deny"`)
}

func (s *setup) addHookFiles() error {
	for _, file := range [][3]string{{antigravity, antigravityHooks, "agent-hooks/antigravity.json"}, {cursor, cursorHooks, "agent-hooks/cursor.json"}} {
		if !s.uses(file[0]) {
			continue
		}
		text, err := s.template(file[2])
		if err != nil {
			return err
		}
		if err := s.addHookFile(file[1], text); err != nil {
			return err
		}
	}
	return nil
}

func (s *setup) addHookFile(name, text string) error {
	current := s.read(name)
	sum := sha256.Sum256([]byte(current))
	switch {
	case current == "":
		return s.create("agent-links", name, text)
	case current == text || !pythonHook.MatchString(current):
		return nil
	case !RefusesPush():
		s.need("agent-links", name+deadHooks+"install the managed layer, then run setup again")
		return nil
	case s.check || !slices.Contains(oldHookFiles, hex.EncodeToString(sum[:])):
		s.need("agent-links", name+deadHooks+"run setup, or replace the file with the template when you changed it yourself")
		return nil
	}
	s.created = append(s.created, name+" (now calls the Go program)")
	return s.write(name, text)
}

func (s *setup) checkHookFiles() {
	if s.exists(antigravityHooks) {
		s.reportHooks(antigravityHooks, antigravity, readAntigravity)
	}
	if s.exists(cursorHooks) {
		s.reportHooks(cursorHooks, cursor, readCursor)
	}
	for _, name := range []string{".claude/settings.json", ".claude/settings.local.json"} {
		if s.exists(name) {
			s.checkClaude(name)
		}
	}
	if project.Exists(InstalledProgram()) && !RefusesPush() {
		s.need("agent-links", "hook smoke probe failed: the installed guard did not refuse git push")
	}
}

func (s *setup) reportHooks(name, cli string, read func(text string) (map[string][]string, string)) {
	text := s.read(name)
	commands, problem := read(text)
	if problem != "" {
		s.need("agent-links", name+": "+problem)
		return
	}
	if pythonHook.MatchString(text) {
		if !s.uses(cli) {
			s.need("agent-links", name+deadHooks+"run setup with --cli and every tool in use, "+cli+" included, or delete the file")
		}
		return
	}
	for _, need := range hookNeeds[cli] {
		if !slices.ContainsFunc(commands[need[0]], func(command string) bool {
			return strings.Contains(command, "agent-standards") && strings.Contains(command, " "+need[1]+" --cli="+cli)
		}) {
			s.need("agent-links", name+": "+need[0]+" must run agent-standards "+need[1]+" --cli="+cli)
			return
		}
	}
	if wanted, err := s.template("agent-hooks/" + cli + ".json"); err == nil && wanted != text {
		s.tell("Optional update: " + name + " differs from the skills template " + filepath.Join(s.standard, "enforcement/templates/agent-hooks", cli+".json"))
	}
}

func readAntigravity(text string) (map[string][]string, string) {
	var groups map[string]map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &groups) != nil || len(groups) == 0 {
		return nil, "must be a non-empty JSON object keyed by hook name, with events below it"
	}
	found := map[string][]string{}
	for name, events := range groups {
		for _, event := range slices.Concat(groupEvents, flatEvents) {
			if events[event] == nil {
				continue
			}
			isGroup := slices.Contains(groupEvents, event)
			var entries []hookEntry
			unread := json.Unmarshal(events[event], &entries) != nil
			if unread || slices.ContainsFunc(entries, func(entry hookEntry) bool {
				return isGroup && (entry.Matcher == nil || entry.Hooks == nil) || !isGroup && (entry.Hooks != nil || entry.Command == nil)
			}) {
				return nil, name + "." + event + map[bool]string{true: " items require matcher and hooks array", false: " requires flat handler objects without nested hooks"}[isGroup]
			}
			for _, entry := range entries {
				found[event] = append(found[event], entry.commands()...)
			}
		}
	}
	return found, ""
}

func readCursor(text string) (map[string][]string, string) {
	var file struct {
		Version int                    `json:"version"`
		Hooks   map[string][]hookEntry `json:"hooks"`
	}
	if json.Unmarshal([]byte(text), &file) != nil || file.Version != 1 || file.Hooks == nil {
		return nil, "requires version 1 and hooks object"
	}
	runsTwice := len(file.Hooks["beforeShellExecution"]) > 0 && slices.ContainsFunc(file.Hooks["preToolUse"], func(entry hookEntry) bool {
		return entry.Matcher != nil && strings.Contains(*entry.Matcher, "Shell")
	})
	if runsTwice {
		return nil, "hooks.preToolUse must not match Shell when beforeShellExecution runs the guard"
	}
	found := map[string][]string{}
	for event, entries := range file.Hooks {
		for _, entry := range entries {
			found[event] = append(found[event], entry.commands()...)
		}
	}
	return found, ""
}

func (s *setup) checkClaude(name string) {
	var file struct {
		Hooks json.RawMessage `json:"hooks"`
	}
	if json.Unmarshal([]byte(s.read(name)), &file) != nil {
		s.need("agent-links", name+": hooks must be a JSON object")
		return
	}
	var events map[string]json.RawMessage
	if file.Hooks != nil && (json.Unmarshal(file.Hooks, &events) != nil || events == nil) {
		s.need("agent-links", name+": hooks must be a JSON object")
		return
	}
	for event, raw := range events {
		var entries []hookEntry
		if json.Unmarshal(raw, &entries) != nil || entries == nil || slices.ContainsFunc(entries, func(entry hookEntry) bool { return entry.Hooks == nil }) {
			s.need("agent-links", name+": hooks."+event+" must be a list of entries that each have a hooks list")
			continue
		}
		for _, entry := range entries {
			s.checkOwnHooks(name, event, entry.commands())
		}
	}
}

func (s *setup) checkOwnHooks(name, event string, commands []string) {
	for _, command := range commands {
		if found := globalHook.FindStringSubmatch(command); found != nil {
			s.tell(name + ": hooks." + event + " repeats the global " + found[1] + found[2] + " hook, so it runs twice; remove it there")
		} else if event == "PreToolUse" && strings.Contains(command, "guard") {
			s.tell(name + ": its own guard (" + command + ") runs beside the global guard; compare them and keep only what the global one does not refuse")
		}
	}
}

func (s *setup) leftovers() []string {
	isOurs := func(name string) bool {
		target, err := os.Readlink(s.path(name))
		return err == nil && (strings.Contains(target, ".skills/") || strings.Contains(target, ".agents/"))
	}
	var found []string
	for _, name := range []string{".claude/skills", ".claude/agents", ".cursor/skills", ".codex/skills"} {
		if isOurs(name) {
			found = append(found, name)
		}
	}
	for _, folder := range []string{".agents/skills", ".agents/agents"} {
		entries, err := os.ReadDir(s.path(folder))
		if err != nil {
			continue
		}
		own := slices.DeleteFunc(entries, func(entry os.DirEntry) bool { return isOurs(folder + "/" + entry.Name()) })
		if len(own) == 0 {
			found = append(found, folder)
		} else {
			found = append(found, "the .skills links in "+folder)
		}
	}
	return found
}

func (s *setup) matching(patterns ...string) []string {
	var found []string
	for _, pattern := range patterns {
		places, err := filepath.Glob(filepath.Join(s.root, pattern))
		if err != nil {
			continue
		}
		for _, place := range places {
			if name, err := filepath.Rel(s.root, place); err == nil && project.IsFile(place) {
				found = append(found, filepath.ToSlash(name))
			}
		}
	}
	return found
}

func (s *setup) anyMatches(names []string, pattern *regexp.Regexp) bool {
	return slices.ContainsFunc(names, func(name string) bool { return pattern.MatchString(detect.Read(s.root, name)) })
}
