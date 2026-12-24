package review

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/detect"
	"agent-standards/internal/project"
	"agent-standards/internal/rules"
)

const (
	mostNotes    = 15
	previewLines = 200
	mostNames    = 8
	serverRules  = ".skills/backend-engineering-standard/"
	uiRules      = ".skills/frontend-engineering-standard/"
)

var (
	serverPath   = regexp.MustCompile(`(?i)(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)(/|$)|\.sql$`)
	uiPath       = regexp.MustCompile(`(?i)(^|/)(web|frontend|ui|components?|pages?|screens?|widgets?|styles?)(/|$)|\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$`)
	sharedPath   = regexp.MustCompile(`(?i)(^|/)(packages|apps)/|(^|/)(pnpm-workspace\.yaml|turbo\.json|nx\.json|go\.work)$`)
	schemaPath   = regexp.MustCompile(`(?i)(^|/)(migrations?|drizzle|alembic|prisma)(/|$)|\.sql$`)
	testPath     = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.`)
	environment  = regexp.MustCompile(`\b(?:process\.env\.|os\.environ(?:\.get)?[\[(]["']|os\.(?:getenv|Getenv)\(["']|env::var\(["'])([A-Z][A-Z0-9_]+)`)
	settingName  = regexp.MustCompile(`^#?\s*(?:export\s+)?([A-Z][A-Z0-9_]*)=`)
	reviewLaw    = regexp.MustCompile(`(?i)enforced by:\s*[^|\n]*review`)
	openFixes    = regexp.MustCompile(`(?m)^- FIX:\s*(\d+)\s*\|`)
	standardsFor = []struct {
		pattern *regexp.Regexp
		file    string
	}{{serverPath, serverRules + "SKILL.md"}, {uiPath, uiRules + "SKILL.md"}, {sharedPath, ".skills/monorepo-engineering-standard/SKILL.md"}}
	rulesFor = []struct {
		pattern *regexp.Regexp
		folder  string
		names   []string
	}{
		{schemaPath, serverRules, []string{"db-migrations-lifecycle", "db-transactions-outbox", "db-concurrency-locks"}},
		{regexp.MustCompile(`(?i)(^|/)(repositor(y|ies)|models?|queries?)(/|$)|\.(repository|repo)\.`), serverRules, []string{"db-set-based-queries", "sec-boundary-isolation"}},
		{regexp.MustCompile(`(?i)(^|/)(controllers?|routes?|api|handlers?|services?|jobs?|adapters?|ports?)(/|$)|\.(controller|service|job|adapter)\.`), serverRules, []string{"arch-three-rings", "arch-file-roles", "api-domain-exceptions", "sec-boundary-isolation"}},
		{uiPath, uiRules, []string{"ui-primitives-props", "ui-five-view-states", "ui-design-tokens", "ui-plain-copy", "ui-visual-testing"}},
	}
)

type change struct {
	root      string
	files     []string
	untracked []string
	text      string
}

func Diff(args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("review-diff", flag.ContinueOnError)
	span := flags.String("range", "", "commit range (default: staged changes, else the working tree)")
	isShort := flags.Bool("no-diff", false, "leave out the diff itself")
	limit := flags.Int("max-files", 15, "warn above this number of changed files")
	isStrict := flags.Bool("strict", false, "fail on scope warnings")
	if err := flags.Parse(args); err != nil {
		return 2, err
	}
	root, err := filepath.Abs(flags.Arg(0))
	if err != nil {
		return 2, err
	}
	c, err := readChange(root, *span)
	if err != nil {
		return 2, err
	}
	if len(c.files) == 0 {
		_, err := fmt.Fprintln(out, "review-diff: no changed files found")
		return 0, err
	}
	warnings := c.scopeWarnings(*limit)
	text := strings.TrimPrefix(list("Changed files", c.files)+list("Required review specs", c.standards())+list("Suggested atomic rules", c.rules())+c.projectNotes()+list("Acceptance list", c.acceptanceTexts())+list("Scope warnings", warnings)+list("Sync reminders", c.reminders()), "\n")
	if fixes := openFixes.FindStringSubmatch(detect.Read(root, "docs/AUDIT_BACKLOG.md")); fixes != nil && fixes[1] != "0" {
		text += "\nAudit backlog open FIX items: " + fixes[1] + "\n"
	}
	if _, err := io.WriteString(out, text); err != nil {
		return 2, err
	}
	code, err := c.checkRules(out)
	if err != nil {
		return 2, err
	}
	if !*isShort {
		if _, err := io.WriteString(out, c.preview()); err != nil {
			return 2, err
		}
	}
	if code != 0 || *isStrict && len(warnings) > 0 {
		return 1, nil
	}
	return 0, nil
}

func readChange(root, span string) (change, error) {
	c := change{root: root}
	staged, err := git(root, "diff", "--cached", "--name-only", "-z")
	if err != nil {
		return c, err
	}
	var which []string
	switch {
	case span != "":
		which = []string{span}
	case staged != "":
		which = []string{"--cached"}
	default:
		listing, err := git(root, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return c, err
		}
		c.untracked = names(listing)
	}
	listing, err := git(root, append([]string{"diff", "--name-only", "-z"}, which...)...)
	if err != nil {
		return c, err
	}
	c.files = append(names(listing), c.untracked...)
	c.text, err = git(root, append([]string{"diff", "-U8"}, which...)...)
	return c, err
}

func names(listing string) []string {
	return strings.FieldsFunc(listing, func(letter rune) bool { return letter == 0 })
}

func list(title string, items []string) string {
	if len(items) == 0 {
		return ""
	}
	return "\n" + title + ":\n  - " + strings.Join(items, "\n  - ") + "\n"
}

func (c change) touches(pattern *regexp.Regexp) bool {
	return slices.ContainsFunc(c.files, pattern.MatchString)
}

func (c change) standards() []string {
	found := []string{".skills/agentic-engineering-standard/enforcement/REVIEW.md"}
	for _, standard := range standardsFor {
		if c.touches(standard.pattern) {
			found = append(found, standard.file)
		}
	}
	return found
}

func (c change) rules() []string {
	var found []string
	for _, group := range rulesFor {
		if !c.touches(group.pattern) {
			continue
		}
		for _, name := range group.names {
			if file := group.folder + "rules/" + name + ".md"; !slices.Contains(found, file) {
				found = append(found, file)
			}
		}
	}
	return found
}

func (c change) projectNotes() string {
	var laws, patterns, guides []string
	isPatterns := false
	for index, line := range strings.Split(detect.Read(c.root, "AGENTS.md"), "\n") {
		line = strings.TrimSpace(line)
		if reviewLaw.MatchString(line) {
			laws = append(laws, fmt.Sprintf("AGENTS.md:%d: %s", index+1, line))
		}
		if strings.HasPrefix(line, "## ") {
			isPatterns = strings.Contains(strings.ToLower(line), "patterns to copy")
			continue
		}
		isHeading := strings.HasPrefix(line, "| The change needs") || strings.HasPrefix(line, "| :---")
		if isPatterns && strings.HasPrefix(line, "|") && !isHeading && !strings.Contains(line, "<fill in") {
			patterns = append(patterns, line)
		}
	}
	for _, name := range c.files {
		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			for _, guide := range []string{folder + "/AGENTS.md", folder + "/CLAUDE.md"} {
				if project.IsFile(filepath.Join(c.root, guide)) {
					guides = append(guides, guide)
				}
			}
		}
	}
	slices.Sort(guides)
	guides = slices.Compact(guides)
	some := func(items []string) []string { return items[:min(len(items), mostNotes)] }
	return list("Project review-only laws", some(laws)) + list("Patterns to copy", some(patterns)) + list("Touched directory guides", some(guides))
}

type acceptanceLine struct {
	rules.AcceptanceLine
	file string
}

func (c change) acceptance() []acceptanceLine {
	var found []acceptanceLine
	isTaskChanged := slices.Contains(c.files, "TASK.md")
	for _, line := range rules.AcceptanceLines(detect.Read(c.root, "TASK.md")) {
		if isTaskChanged || !line.IsDone {
			found = append(found, acceptanceLine{line, "TASK.md"})
		}
	}
	for _, name := range c.files {
		if !strings.HasPrefix(name, "docs/designs/") {
			continue
		}
		for _, line := range rules.AcceptanceLines(detect.Read(c.root, name)) {
			found = append(found, acceptanceLine{line, name})
		}
	}
	return found
}

func (c change) acceptanceTexts() []string {
	var texts []string
	for _, line := range c.acceptance() {
		texts = append(texts, line.file+": "+line.Text)
	}
	return texts
}

func (c change) acceptanceReminder() string {
	if !c.needsAcceptance() {
		return ""
	}
	lines := c.acceptance()
	if len(lines) == 0 {
		return "acceptance: server or UI code changed and neither TASK.md nor a changed docs/designs/ file has `Must:` lines (agentic §7.1); fine only for a small fix with a regression test"
	}
	if slices.ContainsFunc(lines, func(line acceptanceLine) bool { return !line.IsDone || line.WasRun() }) {
		return ""
	}
	return "run: every line is ticked, but none was seen working on the running system (`proof: run: <what was done and seen>`, agentic §7.3); fine for a small fix outside auth, APIs and money, or when a named test goes through the running system"
}

func (c change) needsAcceptance() bool {
	return project.Level(c.root) == project.Full && slices.ContainsFunc(c.files, func(name string) bool {
		return project.IsCode(name) && !testPath.MatchString(name) && (serverPath.MatchString(name) || uiPath.MatchString(name))
	})
}

func (c change) scopeWarnings(limit int) []string {
	var warnings []string
	if c.touches(serverPath) && c.touches(uiPath) {
		warnings = append(warnings, "scope-split: diff mixes backend and frontend changes (agentic §6.3 — split commits, unless a shared contract changes on both sides)")
	}
	if limit > 0 && len(c.files) > limit {
		warnings = append(warnings, fmt.Sprintf("blast-radius: %d files changed (limit %d, agentic §5.4 — verify surgical scope)", len(c.files), limit))
	}
	return warnings
}

func (c change) addedText() string {
	var added strings.Builder
	name := ""
	for line := range strings.Lines(c.text) {
		if next, isName := strings.CutPrefix(line, "+++ b/"); isName {
			name = strings.TrimSpace(next)
		} else if strings.HasPrefix(line, "+") && !testPath.MatchString(name) {
			added.WriteString(line[1:])
		}
	}
	for _, name := range c.untracked {
		if !testPath.MatchString(name) {
			added.WriteString(detect.Read(c.root, name) + "\n")
		}
	}
	return added.String()
}

func (c change) newSettings() []string {
	var found []string
	for _, part := range strings.Split("\n"+c.text, "\ndiff --git ") {
		name, body, _ := strings.Cut(part, "\n")
		if isSettingsExample(name) {
			found = append(found, addedSettings(body)...)
		}
	}
	for _, name := range c.untracked {
		if isSettingsExample(name) {
			found = append(found, settingNames(detect.Read(c.root, name), "")...)
		}
	}
	return found
}

func isSettingsExample(name string) bool {
	return strings.HasSuffix(name, ".env.example")
}

func addedSettings(diff string) []string {
	removed := settingNames(diff, "-")
	return slices.DeleteFunc(settingNames(diff, "+"), func(name string) bool { return slices.Contains(removed, name) })
}

func settingNames(text, prefix string) []string {
	var found []string
	for line := range strings.Lines(text) {
		rest, isWanted := strings.CutPrefix(line, prefix)
		if match := settingName.FindStringSubmatch(rest); isWanted && match != nil {
			found = append(found, match[1])
		}
	}
	return found
}

func (c change) reminders() []string {
	var reminders, variables []string
	if !slices.Contains(c.files, ".env.example") {
		known := "\n" + detect.Read(c.root, ".env.example")
		for _, match := range environment.FindAllStringSubmatch(c.addedText(), -1) {
			if !strings.Contains(known, "\n"+match[1]+"=") && !slices.Contains(variables, match[1]) {
				variables = append(variables, match[1])
			}
		}
	}
	if len(variables) > 0 {
		reminders = append(reminders, "env-sync: new env lookup(s) ("+strings.Join(variables[:min(len(variables), mostNames)], ", ")+") without .env.example entry (agentic §8)")
	}
	if settings := c.newSettings(); len(settings) > 0 {
		reminders = append(reminders, "env-approval: new setting(s) ("+strings.Join(settings[:min(len(settings), mostNames)], ", ")+") in .env.example; a finding unless the owner approved the new setting (agentic §5.1)")
	}
	if reminder := c.acceptanceReminder(); reminder != "" {
		reminders = append(reminders, reminder)
	}
	if c.touches(schemaPath) {
		reminders = append(reminders, "migration-sync: schema/SQL changed — verify forward-only expand/contract, SPEC.md, and throwaway DB check")
	}
	return reminders
}

func (c change) checkRules(out io.Writer) (int, error) {
	var args []string
	for _, name := range c.files {
		if info, err := os.Stat(filepath.Join(c.root, name)); err == nil && info.Mode().IsRegular() {
			args = append(args, "--file", name)
		}
	}
	if len(args) == 0 {
		return 0, nil
	}
	return rules.Run(append(args, c.root), out)
}

func (c change) preview() string {
	text := ""
	if lines := strings.Split(strings.TrimRight(c.text, "\n"), "\n"); c.text != "" {
		text = "\nDiff preview:\n" + strings.Join(lines[:min(len(lines), previewLines)], "\n") + "\n"
		if len(lines) > previewLines {
			text += fmt.Sprintf("... (%d more lines; inspect per file)\n", len(lines)-previewLines)
		}
	}
	return text + list("Untracked new files (inspect first 150 lines)", c.untracked)
}
