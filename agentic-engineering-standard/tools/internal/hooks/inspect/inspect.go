package inspect

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/project"
	"agent-standards/internal/shell"
)

const (
	general  = "general"
	backend  = "backend"
	frontend = "frontend"
	tests    = "tests"

	keepMarkers = 7 * 24 * time.Hour
	reason      = "Open the rules first (hard rule 2): nothing in this session has opened the rules for this kind of file. " +
		"Read %s, and an existing file that already does the same kind of work, then send this edit again. " +
		"This comes once per session for each kind of file."
)

var (
	unsafeName   = regexp.MustCompile(`[^\w-]`)
	pipelineFile = regexp.MustCompile(`(?i)(^|/)(\.github/workflows/[^/]+|\.gitlab-ci)\.ya?ml$`)
	areaHints    = map[string]*regexp.Regexp{
		backend:  regexp.MustCompile(`(?i)(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)(/|$)|\.sql$`),
		frontend: regexp.MustCompile(`(?i)(^|/)(web|frontend|ui|components?|pages?|app|screens?|widgets?|styles?)(/|$)|\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$`),
		tests:    regexp.MustCompile(`(?i)\b(tests?|__tests__|e2e)/|(^|/)spec/|[._-](test|spec)\.|(^|/)(test_[^/]+|conftest)\.py$|\.github/workflows/|\.gitlab-ci|scripts/gates\.sh`),
	}
	allAreas  = []string{backend, frontend, tests, general}
	areaRules = map[string]string{
		general:  ".skills/agentic-engineering-standard/rules/code-invariants.md",
		backend:  ".skills/backend-engineering-standard/SKILL.md and its matching rules",
		frontend: ".skills/frontend-engineering-standard/SKILL.md and its matching rules",
		tests:    ".skills/agentic-engineering-standard/rules/process-fast-gates-safety.md and process-tdd-decisions.md",
	}
	openedRules = map[string]*regexp.Regexp{
		general:  regexp.MustCompile(`-engineering-standard/(SKILL\.md|rules/.*\.md)`),
		backend:  regexp.MustCompile(`backend-engineering-standard/(SKILL\.md|rules/.*\.md)`),
		frontend: regexp.MustCompile(`frontend-engineering-standard/(SKILL\.md|rules/.*\.md)`),
	}
	testRules = []string{
		"agentic-engineering-standard/rules/process-fast-gates-safety.md", "agentic-engineering-standard/rules/process-tdd-decisions.md",
		"backend-engineering-standard/rules/test-backend-matrix.md", "frontend-engineering-standard/rules/ui-visual-testing.md",
	}
	choices  = regexp.MustCompile(`^(.*?)\{([^{}]*,[^{}]*)\}(.*)$`)
	readers  = strings.Fields("cat bat sed head tail less more nl awk gawk grep egrep rg")
	runsNode = regexp.MustCompile(`^(node|bun|deno|tsx)$`)
)

func Run(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	targets := codeTargets(call)
	if len(targets) == 0 {
		return hook.AllowTool(out, cli)
	}
	transcript, session := call.Payload.Transcript(), call.Payload.Session()
	if session == "" && transcript != "" {
		session = strings.TrimSuffix(filepath.Base(transcript), filepath.Ext(transcript))
	}
	unread := unreadAreas(transcript)
	wanted := slices.DeleteFunc(areas(targets), func(area string) bool { return !slices.Contains(unread, area) })
	if len(wanted) == 0 || session == "" || !remind(cli, unsafeName.ReplaceAllString(session, "_"), wanted) {
		return hook.AllowTool(out, cli)
	}
	return hook.AnswerTool(out, cli, "deny", explain(wanted, unread))
}

func codeTargets(call hook.Call) []string {
	if call.Action == hook.Read {
		return nil
	}
	home := project.Root(call.Dir)
	if !call.RunsShell() {
		return codeFiles(call.Paths, []string{call.Dir}, home)
	}
	commands, err := shell.Parse(call.Command, call.Dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, command := range commands {
		found = append(found, codeFiles(command.WriteTargets(), command.Dirs, home)...)
		found = append(found, codeFiles(quotedPaths(command), command.Dirs, home)...)
	}
	return found
}

func quotedPaths(command shell.Command) []string {
	quotes := []string{"'", `"`}
	if runsNode.MatchString(command.Name()) {
		quotes = append(quotes, "`")
	}
	return slices.DeleteFunc(command.ScriptPaths(), func(path string) bool {
		isQuoted := slices.ContainsFunc(quotes, func(quote string) bool { return strings.Contains(command.Script, quote+path+quote) })
		return !isQuoted || !slices.ContainsFunc(command.Located(path), func(place string) bool { return project.Exists(filepath.Dir(place)) })
	})
}

func codeFiles(paths, dirs []string, home string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool {
		isElsewhere := slices.ContainsFunc(dirs, func(dir string) bool { return !inProject(shell.Join(dir, path), home) })
		return !project.IsCode(path) && !pipelineFile.MatchString(path) || isElsewhere
	})
}

func inProject(place, home string) bool {
	if strings.HasPrefix(place, "$") {
		return false
	}
	root := project.Root(place)
	return root != "" && (root == home || !isScratch(root))
}

func isScratch(folder string) bool {
	places := []string{"/tmp", "/private/tmp", filepath.Clean(os.TempDir())}
	if real, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		places = append(places, real)
	}
	if cache, err := os.UserCacheDir(); err == nil {
		places = append(places, cache)
	}
	return slices.ContainsFunc(places, func(place string) bool { return strings.HasPrefix(folder, place+"/") })
}

func areas(targets []string) []string {
	var found []string
	for _, area := range []string{backend, frontend, tests} {
		if slices.ContainsFunc(targets, areaHints[area].MatchString) {
			found = append(found, area)
		}
	}
	if len(found) == 0 {
		return []string{general}
	}
	return found
}

func unreadAreas(transcript string) []string {
	unread := slices.Clone(allAreas)
	if transcript == "" {
		return unread
	}
	for _, file := range []string{transcript, filepath.Join(filepath.Dir(transcript), "transcript_full.jsonl")} {
		if !project.IsFile(file) {
			continue
		}
		err := hook.EachEntry(file, func(entry hook.Entry, _ int) {
			for _, call := range entry.Calls() {
				for _, path := range readFiles(call) {
					unread = slices.DeleteFunc(unread, func(area string) bool { return opensRules(area, path) })
				}
			}
		})
		if err != nil {
			break
		}
	}
	return unread
}

func opensRules(area, name string) bool {
	if area != tests {
		return openedRules[area].MatchString(name)
	}
	parts := strings.Split(filepath.ToSlash(name), "/")
	pattern := strings.Join(parts[max(0, len(parts)-3):], "/")
	return slices.ContainsFunc(testRules, func(rule string) bool {
		if strings.HasPrefix(name, "$") {
			return path.Base(name) == path.Base(rule)
		}
		isMatch, err := path.Match(pattern, rule)
		return err == nil && isMatch
	})
}

func spread(name string) []string {
	found := choices.FindStringSubmatch(name)
	if found == nil {
		return []string{name}
	}
	var names []string
	for choice := range strings.SplitSeq(found[2], ",") {
		names = append(names, spread(found[1]+choice+found[3])...)
	}
	return names
}

func readFiles(call hook.Call) []string {
	if call.Skill != "" {
		return []string{call.Skill + "/SKILL.md"}
	}
	if call.Action == hook.Read {
		return call.Paths
	}
	if call.Action != hook.Shell || !strings.Contains(call.Command, ".md") {
		return nil
	}
	commands, err := shell.Parse(call.Command, call.Dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, command := range commands {
		if !slices.Contains(readers, command.Name()) {
			continue
		}
		for _, operand := range shell.Operands(command.Args[1:]) {
			for _, name := range spread(operand) {
				found = append(found, command.Located(name)...)
			}
		}
	}
	return found
}

func explain(wanted, unread []string) string {
	var now, later []string
	for _, area := range unread {
		if slices.Contains(wanted, area) {
			now = append(now, areaRules[area])
		} else if area != general {
			later = append(later, areaRules[area])
		}
	}
	text := fmt.Sprintf(reason, strings.Join(now, "; "))
	if len(later) > 0 {
		text += " If the task also touches server code, UI or tests, open their rules now too: " + strings.Join(later, "; ") + "."
	}
	return text
}

func remind(cli, session string, wanted []string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	folder := filepath.Join(home, ".cache", "agentic-inspection-log", cli)
	removeOld(folder)
	if os.MkdirAll(folder, 0o755) != nil {
		return false
	}
	isNew := false
	for _, area := range append(slices.Clone(wanted), general) {
		marker := filepath.Join(folder, session+"-"+area)
		if project.Exists(marker) {
			continue
		}
		if os.WriteFile(marker, nil, 0o644) != nil {
			return false
		}
		isNew = isNew || slices.Contains(wanted, area)
	}
	return isNew
}

func removeOld(folder string) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > keepMarkers && os.Remove(filepath.Join(folder, entry.Name())) != nil {
			return
		}
	}
}
