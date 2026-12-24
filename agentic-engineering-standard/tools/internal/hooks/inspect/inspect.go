package inspect

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
	reason      = "Inspection log first (owner rule 1, hard rule 2): before the first code edit of this session, " +
		"write the Primary Source Inspection Log in chat, naming the standard or spec sections you read " +
		"and the existing pattern file you follow (with its path). Send it as its own message, then retry this edit. " +
		"This reminder is shown once per session and area, and again after each compaction. " +
		"When the task will also touch other kinds of files, read and name their rules in the same log, and it will not stop you again for them: " +
		"server .skills/backend-engineering-standard/SKILL.md; UI .skills/frontend-engineering-standard/SKILL.md; tests and CI " +
		".skills/agentic-engineering-standard/rules/process-fast-gates-safety.md or process-tdd-decisions.md."
)

var (
	logHeading    = regexp.MustCompile(`(?i)inspection\s+log`)
	fileReference = regexp.MustCompile("[\\w.-]+/[\\w./-]*\\.\\w{1,6}\\b|`[\\w./-]+\\.\\w{1,6}`")
	unsafeName    = regexp.MustCompile(`[^\w-]`)
	pipelineFile  = regexp.MustCompile(`(?i)(^|/)(\.github/workflows/[^/]+|\.gitlab-ci)\.ya?ml$`)
	testRules     = regexp.MustCompile(`process-fast-gates-safety|process-tdd-decisions|test-backend-matrix|ui-visual-testing`)
	areaHints     = map[string]*regexp.Regexp{
		backend:  regexp.MustCompile(`(?i)(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)(/|$)|\.sql$`),
		frontend: regexp.MustCompile(`(?i)(^|/)(web|frontend|ui|components?|pages?|app|screens?|widgets?|styles?)(/|$)|\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$`),
		tests:    regexp.MustCompile(`(?i)\b(tests?|__tests__|e2e)/|(^|/)spec/|[._-](test|spec)\.|(^|/)(test_[^/]+|conftest)\.py$|\.github/workflows/|\.gitlab-ci|scripts/gates\.sh`),
	}
	areaRules = map[string][]string{
		backend:  {".skills/backend-engineering-standard/SKILL.md"},
		frontend: {".skills/frontend-engineering-standard/SKILL.md"},
		tests:    {".skills/agentic-engineering-standard/rules/process-fast-gates-safety.md", ".skills/agentic-engineering-standard/rules/process-tdd-decisions.md"},
	}
)

func Run(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	targets := codeTargets(call)
	if len(targets) == 0 {
		return hook.AllowTool(out, cli)
	}
	wanted := areas(targets)
	transcript, session := call.Payload.Transcript(), call.Payload.Session()
	boundaries := 0
	if project.IsFile(transcript) {
		var texts []string
		texts, boundaries = assistantTexts(transcript)
		wanted = missing(wanted, texts)
		if full := filepath.Join(filepath.Dir(transcript), "transcript_full.jsonl"); len(wanted) > 0 && project.IsFile(full) {
			texts, more := assistantTexts(full)
			wanted, boundaries = missing(wanted, texts), max(boundaries, more)
		}
		if session == "" {
			session = strings.TrimSuffix(filepath.Base(transcript), filepath.Ext(transcript))
		}
	}
	if len(wanted) == 0 || session == "" || !remind(cli, unsafeName.ReplaceAllString(session, "_")+"-"+strconv.Itoa(boundaries), wanted) {
		return hook.AllowTool(out, cli)
	}
	return hook.AnswerTool(out, cli, "deny", explain(wanted))
}

func codeTargets(call hook.Call) []string {
	if call.Action == hook.Read {
		return nil
	}
	if !call.RunsShell() {
		return codeFiles(call.Paths, []string{call.Dir})
	}
	commands, err := shell.Parse(call.Command, call.Dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, command := range commands {
		found = append(found, codeFiles(command.WriteTargets(), command.Dirs)...)
		for _, path := range codeFiles(command.ScriptPaths(), command.Dirs) {
			if !isMethod(path) && slices.ContainsFunc(command.Located(path), func(place string) bool { return project.Exists(filepath.Dir(place)) }) {
				found = append(found, path)
			}
		}
	}
	return found
}

func isMethod(path string) bool {
	suffix := filepath.Ext(path)
	return suffix != strings.ToLower(suffix) && suffix != strings.ToUpper(suffix)
}

func codeFiles(paths, dirs []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool {
		inRepository := slices.ContainsFunc(dirs, func(dir string) bool {
			return project.Root(shell.Join(dir, path)) != "" || strings.HasPrefix(path, "$") && project.Root(dir) != ""
		})
		return !project.IsCode(path) && !pipelineFile.MatchString(path) || !inRepository
	})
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

func assistantTexts(transcript string) (texts []string, boundaries int) {
	err := hook.EachEntry(transcript, func(entry hook.Entry, _ int) {
		if entry.IsBoundary() {
			texts = nil
			boundaries++
		} else if text := entry.AssistantText(); text != "" {
			texts = append(texts, text)
		}
	})
	if err != nil {
		return nil, 0
	}
	return texts, boundaries
}

func missing(wanted, texts []string) []string {
	return slices.DeleteFunc(slices.Clone(wanted), func(area string) bool {
		return slices.ContainsFunc(texts, func(text string) bool {
			if !logHeading.MatchString(text) || !fileReference.MatchString(text) {
				return false
			}
			if area == tests {
				return testRules.MatchString(text)
			}
			return area == general || strings.Contains(text, area+"-engineering-standard") || areaHints[area].MatchString(text)
		})
	})
}

func explain(wanted []string) string {
	var standards []string
	for _, area := range wanted {
		standards = append(standards, areaRules[area]...)
	}
	if len(standards) == 0 {
		return reason
	}
	return reason + " Area standard(s) to check for this target: " + strings.Join(standards, ", ") + "."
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
