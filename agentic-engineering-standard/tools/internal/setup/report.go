package setup

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/detect"
	"agent-standards/internal/project"
	"agent-standards/internal/rules"
	"agent-standards/internal/source"
)

const (
	required    = "required"
	recommended = "recommended"
	skippedHere = "skipped"
)

var (
	needs = map[string][3]string{
		"own-checks":     {required, recommended, skippedHere},
		"own-checks-ci":  {required, recommended, skippedHere},
		"ci-secret-scan": {required, recommended, skippedHere},
		"secret-scan":    {required, required, required},
		"types-and-lint": {recommended, recommended, skippedHere},
		"architecture":   {recommended, recommended, skippedHere},
		"migrations":     {recommended, recommended, skippedHere},
		"ui-checks":      {recommended, recommended, skippedHere},
		"spelling":       {recommended, skippedHere, skippedHere},
		"rule-check":     {required, skippedHere, skippedHere},
		"rule-answers":   {required, skippedHere, skippedHere},
		"project-memory": {required, skippedHere, skippedHere},
		"guides":         {required, required, skippedHere},
		"ci":             {required, skippedHere, skippedHere},
		"commit-message": {required, skippedHere, skippedHere},
		"gates":          {required, skippedHere, skippedHere},
		"agent-links":    {required, required, required},
	}
	excusedAs  = map[string]string{"own-checks": "gates", "own-checks-ci": "ci"}
	coreMemory = strings.Fields("AGENTS.md TASK.md SPEC.md docs/README.md docs/BACKLOG.md docs/AUDIT_BACKLOG.md docs/DECISIONS.md")
)

func (s *setup) inspect() {
	s.files = detect.Files(s.root)
	s.checkHookFiles()
	s.checkPointers()
	s.checkGates()
	s.checkLanguages()
	s.checkMemory()
	s.checkRuleAnswers()
	s.checkMachine()
	s.checkDeclaredChecks()
	for _, repeated := range s.repeatedChecks() {
		s.tell(repeated)
	}
	if left := s.leftovers(); len(left) > 0 {
		s.tell("Not needed any more, remove them yourself: " + strings.Join(left, ", "))
	}
	if s.exists(".codex") {
		s.tell("Codex is not supported any more; remove .codex yourself if you do not use it")
	}
}

func (s *setup) checkMemory() {
	if s.exists("AGENTS.md") {
		var out bytes.Buffer
		if code, err := rules.Run([]string{"--skip-code", s.root}, &out); err != nil || code != 0 {
			s.ruleLines = strings.Split(strings.TrimSpace(out.String()), "\n")
			s.need("rule-check", "project rules or memory checks failed (see the lines above)")
		}
	}
	present := slices.DeleteFunc(slices.Clone(coreMemory), func(name string) bool { return !s.exists(name) })
	var untracked []string
	for _, name := range present {
		_, ignored := git(s.root, "check-ignore", "-q", name)
		s.localOnly = s.localOnly || ignored
		if !ignored && !s.isTracked(name) {
			untracked = append(untracked, name)
		}
	}
	if s.localOnly {
		s.tell("Core guidance or memory files (AGENTS.md, SPEC.md, TASK.md, docs/) are ignored by Git; cross-device continuity is unverified until approved files are tracked")
	}
	if _, hasCommit := git(s.root, "rev-parse", "--verify", "HEAD"); hasCommit && len(untracked) > 0 {
		s.tell("Track project memory in Git: git add " + strings.Join(untracked, " "))
	}
}

func LayerIsCurrent(standard string) bool {
	wanted, err := os.ReadFile(filepath.Join(standard, "enforcement", "managed-settings.json"))
	if err != nil {
		return false
	}
	current, err := os.ReadFile(filepath.Join(managedFolder(), "managed-settings.json"))
	if err != nil || !bytes.Equal(bytes.ReplaceAll(wanted, []byte("/etc/claude-code"), []byte(managedFolder())), current) {
		return false
	}
	built, err := exec.Command(InstalledProgram(), "version").Output()
	latest, readErr := source.Fingerprint(filepath.Join(standard, "tools"))
	return err == nil && readErr == nil && strings.TrimSpace(string(built)) == latest
}

func (s *setup) checkMachine() {
	scripts := filepath.Join(s.standard, "scripts")
	if !LayerIsCurrent(s.standard) {
		s.tell("Install or update the managed layer (machine-wide): run " + scripts + "/managed-layer.sh install (asks for sudo, writes " + managedFolder() + "). New hook files do nothing until then")
	}
	if s.uses(claude) || s.uses(antigravity) {
		if absent := s.absentAgents(); len(absent) > 0 {
			s.tell("Link standard subagent(s) (" + strings.Join(absent, ", ") + "): run " + scripts + "/install-machine.sh")
		}
	}
	changes, _ := git(s.root, "status", "--porcelain")
	ahead, _ := git(s.root, "rev-list", "--count", "@{u}..HEAD")
	if remotes, _ := git(s.root, "remote"); !s.check && remotes != "" && s.level != project.Client {
		s.tell("On the remote: protect the default branch, require the CI check, require your review for .github/ changes")
	}
	if len(s.created) > 0 || changes != "" || ahead != "" && ahead != "0" {
		s.tell("Push yourself after reading the diff: ! git push")
	}
}

func (s *setup) absentAgents() []string {
	files, err := filepath.Glob(filepath.Join(s.standard, "agents", "*.md"))
	if err != nil {
		return nil
	}
	var absent []string
	for _, file := range files {
		name := filepath.Base(file)
		if !project.Exists(filepath.Join(s.home, ".claude", "agents", name)) && !project.Exists(filepath.Join(s.home, ".agents", "agents", name)) {
			absent = append(absent, name)
		}
	}
	return absent
}

func (s *setup) sorted() map[string][]string {
	found := map[string][]string{}
	problems := s.settingsProblems()
	for _, problem := range problems {
		found[required] = append(found[required], "agent-setup.json: "+problem)
	}
	reasons := s.settings.reasons
	if len(problems) > 0 {
		reasons = nil
	}
	for _, item := range s.missing {
		name := cmp.Or(excusedAs[item.check], item.check)
		need := needs[item.check][slices.Index(project.Levels, s.level)]
		if reason := reasons[name]; reason != "" && need != skippedHere {
			found["excepted"] = append(found["excepted"], name+": "+reason+" ("+item.text+")")
		} else {
			found[need] = append(found[need], item.text)
		}
	}
	if s.level == project.Client {
		return found
	}
	for _, name := range rules.CodeRules {
		if reasons[name] != "" {
			found["excepted"] = append(found["excepted"], name+": "+reasons[name]+" (not checked while editing or at commit)")
		}
	}
	found["excepted"] = append(found["excepted"], append(s.pathsExcepted(), s.oldProblems()...)...)
	commands := s.commandsOf(append(s.installedHooks(), s.matching(ciPatterns...)...), "staged", "ci", "static", "runtime")
	found[recommended] = append(found[recommended], s.advice(commands)...)
	found[recommended] = append(found[recommended], s.changedRules...)
	return found
}

func (s *setup) pathsExcepted() []string {
	var found []string
	paths, unexplained := map[string]int{}, map[string]int{}
	for _, item := range rules.AllowedPaths(s.read(allowList)) {
		rule := cmp.Or(item.Rule, "every rule")
		if strings.Trim(item.Glob, "*/") == "" {
			found = append(found, rule+" is off for every file ("+allowList+")")
			continue
		}
		paths[rule]++
		if item.Reason == "" {
			unexplained[rule]++
		}
	}
	for _, rule := range slices.Sorted(maps.Keys(paths)) {
		found = append(found, fmt.Sprintf("%s is off for %d pattern(s), %d without a reason (%s)", rule, paths[rule], unexplained[rule], allowList))
	}
	return found
}

func (s *setup) oldProblems() []string {
	known, total := rules.KnownProblems(s.read(knownList)), 0
	var parts []string
	for _, rule := range slices.Sorted(maps.Keys(known)) {
		total += known[rule]
		parts = append(parts, fmt.Sprintf("%s %d", rule, known[rule]))
	}
	if total == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d old problem(s) are not reported: %s (%s)", total, strings.Join(parts, ", "), knownList)}
}

func (s *setup) report(out io.Writer) (int, error) {
	found := s.sorted()
	mode := "setup"
	if s.check {
		mode = "check"
	}
	named := func(names []string) string { return cmp.Or(strings.Join(names, " "), "none") }
	lines := append(slices.Clone(s.ruleLines),
		fmt.Sprintf("Project setup report (%s, mode: %s, level: %s, clis: %s)", s.root, mode, s.level, strings.Join(s.clis, ",")),
		fmt.Sprintf("Detected: %s; server parts: %s; UI parts: %s", cmp.Or(strings.Join(s.parts.Languages, ", "), "none detected"), named(s.parts.Servers), named(s.parts.UIs)))
	for _, part := range []struct {
		title, mark string
		items       []string
	}{{"Created", "+", s.created}, {"Still missing", "-", found[required]}, {"Recommended", "~", found[recommended]}, {"Allowed exceptions", "=", found["excepted"]}, {"Owner actions", "!", s.owner}} {
		lines = append(lines, "", fmt.Sprintf("%s (%d):", part.title, len(part.items)))
		for _, text := range part.items {
			lines = append(lines, "  "+part.mark+" "+text)
		}
	}
	code := 0
	switch {
	case !s.check:
	case len(found[required]) > 0:
		lines = append(lines, "Setup check failed")
		code = 1
	case s.localOnly:
		lines = append(lines, "Setup check passed locally; cross-device continuity unverified")
	default:
		lines = append(lines, "Setup check passed")
	}
	return code, printLines(out, lines...)
}
