package inspect

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"agent-standards/internal/detect"
	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/project"
	"agent-standards/internal/shell"
)

const (
	general  = "other code"
	backend  = "server code"
	frontend = "UI code"
	tests    = "tests"

	filesPerCall = 8
	keepMarkers  = 7 * 24 * time.Hour
	title        = "Open the rules first (hard rule 2). Read these files in full, at most %d in one call because longer output is cut off:"
	ending       = "Then open an existing file that already does the same kind of work and send this edit again. " +
		"This comes once for each kind of code, and once more after the conversation was compacted."
	compacted = "The conversation was compacted, and a summary does not keep the rules. Before the next edit of code, also in a copy of the project " +
		"outside its folder, where the check of opened rules does not look, read these files again in full (hard rule 2), at most %d in one call: %s."
)

var (
	unsafeName   = regexp.MustCompile(`[^\w-]`)
	pipelineFile = regexp.MustCompile(`(?i)(^|/)(\.github/workflows/[^/]+|\.gitlab-ci)\.ya?ml$`)
	testFile     = regexp.MustCompile(`(?i)\b(tests?|__tests__|e2e)/|(^|/)spec/|[._-](test|spec)\.|(^|/)(test_[^/]+|conftest)\.py$|\.github/workflows/|\.gitlab-ci|scripts/gates\.sh`)
	allAreas     = []string{backend, frontend, tests, general}
	areaRules    = map[string][]string{
		backend:  {"backend-engineering-standard/rules/*.md"},
		frontend: {"frontend-engineering-standard/rules/*.md"},
		tests:    {"agentic-engineering-standard/rules/process-fast-gates-safety.md", "agentic-engineering-standard/rules/process-tdd-decisions.md"},
		general:  {"agentic-engineering-standard/rules/code-invariants.md"},
	}
	readers  = strings.Fields("cat bat sed head tail less more nl awk gawk")
	searches = strings.Fields("glob grep find_by_name grep_search list_dir ls view_file_outline")
)

type target struct {
	root string
	name string
}

type openedFile struct {
	call string
	name string
}

type reading struct {
	compactions int
	opened      []openedFile
}

func Run(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	targets := codeTargets(call)
	transcript, session := call.Payload.Transcript(), call.Payload.Session()
	if session == "" && transcript != "" {
		session = strings.TrimSuffix(filepath.Base(transcript), filepath.Ext(transcript))
	}
	markers := markerFolder(cli)
	if len(targets) == 0 || session == "" || markers == "" {
		return hook.AllowTool(out, cli)
	}
	standards, read := standardsFolder(targets[0].root), readSoFar(call.Payload.Transcripts())
	prefix := filepath.Join(markers, unsafeName.ReplaceAllString(session+"-"+call.Payload.Agent()+"-"+strconv.Itoa(read.compactions), "_")+"-")
	unread := map[string][]string{}
	for _, area := range allAreas {
		if !project.Exists(prefix + area) {
			unread[area] = slices.DeleteFunc(filesOf(standards, area), read.hasOpened)
		}
	}
	wanted, others := split(targets, unread)
	if len(wanted) == 0 || slices.ContainsFunc(wanted, func(area string) bool { return os.WriteFile(prefix+area, nil, 0o644) != nil }) {
		return hook.AllowTool(out, cli)
	}
	return hook.AnswerTool(out, cli, "deny", explain(shownFolder(standards, targets[0].root), unread, wanted, others))
}

func AfterCompaction(root string) []string {
	standards, needed := standardsFolder(root), map[string]bool{tests: true, general: true}
	addParts(needed, detect.Find(root))
	var places []string
	for _, area := range allAreas {
		if !needed[area] {
			continue
		}
		for _, pattern := range areaRules[area] {
			files, err := filepath.Glob(filepath.Join(standards, pattern))
			if err != nil || len(files) == 0 {
				continue
			}
			place := shownFolder(standards, root) + "/" + pattern
			if strings.Contains(pattern, "*") {
				place += fmt.Sprintf(" (files: %d)", len(files))
			}
			places = append(places, place)
		}
	}
	if len(places) == 0 {
		return nil
	}
	return []string{fmt.Sprintf(compacted, filesPerCall, strings.Join(places, ", "))}
}

func addParts(needed map[string]bool, found detect.Parts) {
	isUnknown := len(found.Servers)+len(found.UIs) == 0
	needed[backend] = needed[backend] || isUnknown || len(found.Servers) > 0
	needed[frontend] = needed[frontend] || isUnknown || len(found.UIs) > 0
}

func codeTargets(call hook.Call) []target {
	home := project.Root(call.Dir)
	var found []target
	for _, written := range call.WrittenFiles() {
		if slices.ContainsFunc(written.Places, func(place string) bool { return !hasRules(place, home) }) {
			continue
		}
		root := project.Root(written.Places[0])
		if name, err := filepath.Rel(root, written.Places[0]); err == nil {
			found = append(found, target{root, filepath.ToSlash(name)})
		}
	}
	return found
}

func hasRules(place, home string) bool {
	if strings.HasPrefix(place, "$") || !project.IsCode(place) && !pipelineFile.MatchString(place) {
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

func standardsFolder(root string) string {
	if linked := filepath.Join(root, ".skills"); project.Exists(linked) {
		return linked
	}
	return project.SkillsFolder()
}

func shownFolder(standards, root string) string {
	if name, err := filepath.Rel(root, standards); err == nil && filepath.IsLocal(name) {
		return filepath.ToSlash(name)
	}
	return standards
}

func filesOf(standards, area string) []string {
	var names []string
	for _, pattern := range areaRules[area] {
		places, err := filepath.Glob(filepath.Join(standards, pattern))
		if err != nil {
			continue
		}
		for _, place := range places {
			names = append(names, path.Join(path.Dir(pattern), filepath.Base(place)))
		}
	}
	return names
}

func split(targets []target, unread map[string][]string) (wanted, others []string) {
	touched := map[string]bool{}
	hasPart := map[string]bool{tests: true}
	for _, item := range targets {
		touched[tests] = touched[tests] || testFile.MatchString(item.name)
		touched[general] = touched[general] || project.IsCode(item.name)
	}
	if len(unread[backend])+len(unread[frontend]) > 0 {
		parts := map[string]detect.Parts{}
		for _, item := range targets {
			if _, known := parts[item.root]; !known {
				parts[item.root] = detect.Find(item.root)
			}
			isServer, isUI := parts[item.root].Sides(item.name)
			touched[backend], touched[frontend] = touched[backend] || isServer, touched[frontend] || isUI
		}
		for _, found := range parts {
			addParts(hasPart, found)
		}
	}
	for _, area := range allAreas {
		if len(unread[area]) == 0 {
			continue
		}
		if touched[area] {
			wanted = append(wanted, area)
		} else if hasPart[area] {
			others = append(others, area)
		}
	}
	return wanted, others
}

func readSoFar(transcripts []string) reading {
	var all reading
	for _, file := range transcripts {
		var here reading
		err := hook.EachEntry(file, func(entry hook.Entry, _ int) {
			if entry.IsBoundary() {
				here = reading{compactions: here.compactions + 1}
			}
			for _, call := range entry.Calls() {
				for _, name := range openedNames(call) {
					here.opened = append(here.opened, openedFile{call.ID, name})
				}
			}
			if cut := entry.CutOff(); len(cut) > 0 {
				here.opened = slices.DeleteFunc(here.opened, func(file openedFile) bool { return slices.Contains(cut, file.call) })
			}
		})
		if err != nil {
			break
		}
		all.compactions = max(all.compactions, here.compactions)
		all.opened = append(all.opened, here.opened...)
	}
	return all
}

func (r reading) hasOpened(rule string) bool {
	return slices.ContainsFunc(r.opened, func(file openedFile) bool {
		parts, wanted := strings.Split(file.name, "/"), strings.Split(rule, "/")
		count := min(len(parts), len(wanted))
		if strings.ContainsAny(file.name, "*?[") && count < len(wanted) {
			return false
		}
		isMatch, err := path.Match(strings.Join(parts[len(parts)-count:], "/"), strings.Join(wanted[len(wanted)-count:], "/"))
		return err == nil && isMatch
	})
}

func openedNames(call hook.Call) []string {
	if slices.Contains(searches, call.Tool) {
		return nil
	}
	if call.Action == hook.Read {
		return call.Paths
	}
	if call.Action != hook.Shell || !strings.Contains(call.Command, "rules") {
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
			for _, name := range shell.Names(call.Command, operand) {
				if strings.Contains(name, "$") {
					found = append(found, knownEnd(name))
				} else {
					found = append(found, command.Located(name)...)
				}
			}
		}
	}
	return found
}

func knownEnd(name string) string {
	parts := strings.Split(name, "/")
	for index := len(parts) - 1; index >= 0; index-- {
		if strings.Contains(parts[index], "$") {
			return strings.Join(parts[index+1:], "/")
		}
	}
	return name
}

func explain(standards string, unread map[string][]string, wanted, others []string) string {
	lines := []string{fmt.Sprintf(title, filesPerCall)}
	for _, area := range wanted {
		names := make([]string, 0, len(unread[area]))
		for _, name := range unread[area] {
			names = append(names, path.Base(name))
		}
		lines = append(lines, "- "+standards+"/"+path.Dir(unread[area][0])+"/: "+strings.Join(names, " "))
	}
	for _, area := range others {
		lines = append(lines, "If the task also touches "+area+", read now too: "+standards+"/"+strings.Join(areaRules[area], ", "+standards+"/"))
	}
	return strings.Join(append(lines, ending), "\n")
}

func markerFolder(cli string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	folder := filepath.Join(home, ".cache", "agentic-inspection-log", cli)
	removeOld(folder)
	if os.MkdirAll(folder, 0o755) != nil {
		return ""
	}
	return folder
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
