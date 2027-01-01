package setup

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/detect"
	"agent-standards/internal/project"
)

var (
	ciPatterns    = strings.Fields(".github/workflows/*.y*ml .gitlab-ci.yml .gitlab-ci.yaml .circleci/config.yml Jenkinsfile azure-pipelines.yml bitbucket-pipelines.yml")
	placeholder   = regexp.MustCompile(`fill_in|REPLACE_WITH_TOOLCHAIN|Replace this step`)
	delegates     = regexp.MustCompile(`^(?:(?:node|npx|pnpm|bun|npm)\b.*verify-all\.m[jt]s|make\s+check|nox|mage)\b`)
	toolchain     = regexp.MustCompile(`(?:^|[;\s|&])(?:pnpm|npm|yarn|bun|npx|pytest|unittest|ruff|mypy|go\s+(?:test|vet)|cargo\s+(?:test|clippy)|mvn|gradle|dotnet\s+test|phpunit|rspec|flutter\s+test|dart\s+test|swift\s+test|mix\s+(?:test|credo|compile)|deno\s+(?:test|check|lint)|(?:node\s+(?:-\S+\s+)*|\./)(?:\S*/)?verify-all\.m[jt]s|make\s+[\w-]+|nox|mage)\b`)
	otherChecks   = regexp.MustCompile(`cspell|gitleaks|scripts/checks/rules|semgrep`)
	stagedScan    = regexp.MustCompile(`\bgitleaks\s+(?:git|protect)\b.*\s--staged\b|^-?\s*id:\s*gitleaks\b`)
	gatesScan     = regexp.MustCompile(`^(?:exec\s+)?gitleaks\s+git(?:\s+--pre-commit)?\s+--staged(?:\s|$)`)
	fullScan      = regexp.MustCompile(`^(?:exec\s+)?gitleaks\s+git(?:\s|$)`)
	ciScan        = regexp.MustCompile(`(?:^|[\s{;])(?:-\s+)?(?:run:|script:|command:)?\s*(?:exec\s+|(?:bash|sh)\s+['"]?)?(?:\./)?gitleaks\s+git(?:[\s;"']|$)`)
	rulesCall     = regexp.MustCompile(`^(?:exec\s+)?go\s+run\s+-C\s+scripts/checks/rules(?:\s|$)`)
	messageRule   = regexp.MustCompile(`(?m)commitlint|conventional|grep|awk|sed|python3|node|exec\s+\./|^\./`)
	alwaysPass    = regexp.MustCompile(`(?m)^\s*exit\s+0(?:\s|$)`)
	usesLefthook  = regexp.MustCompile(`lefthook["']?\s+run\b`)
	usesPreCommit = regexp.MustCompile(`\bpre_commit\b|\bhook-impl\b|\bpre-commit\s+run\b`)
	replaced      = []string{"scripts/gates.sh", "pre-commit hook does not run scripts/gates.sh", "pre-commit hook running ./scripts/gates.sh", "CI does not run scripts/gates.sh"}
)

type gates struct {
	text       string
	isRunnable bool
}

func isExecutable(place string) bool {
	info, err := os.Stat(place)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func (g gates) has(mode string) bool {
	return regexp.MustCompile(`(?m)^\s*` + mode + `\)`).MatchString(g.text)
}

func (g gates) isSplit() bool { return g.has("static") && g.has("runtime") }

func (g gates) branch(mode string) []string {
	start, isInside := regexp.MustCompile(`^\s*`+mode+`\)`), false
	var lines []string
	for _, line := range strings.Split(g.text, "\n") {
		isInside = isInside || start.MatchString(line)
		if isInside {
			lines = append(lines, line)
		}
		if isInside && strings.HasPrefix(strings.TrimSpace(line), ";;") {
			break
		}
	}
	return commandLines(strings.Join(lines, "\n"))
}

func commandLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		isLabel := slices.Contains([]string{"", ";;", "staged)", "ci)", "static)", "runtime)"}, line)
		if isLabel || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "echo ") || strings.HasPrefix(line, "printf ") {
			continue
		}
		if rest, isBounded := strings.CutPrefix(line, "run_bounded "); isBounded {
			_, line, _ = strings.Cut(strings.TrimSpace(rest), " ")
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func anyLine(lines []string, patterns ...*regexp.Regexp) bool {
	return slices.ContainsFunc(lines, func(line string) bool {
		return slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return pattern.MatchString(line) })
	})
}

func (s *setup) calls(names []string, mode string) bool {
	return s.anyMatches(names, regexp.MustCompile(`(?m)(?:^|[\s{;])(?:-\s+)?(?:run:|script:|command:|entry:)?\s*(?:exec\s+|(?:bash|sh)\s+['"]?)?(?:\./)?scripts/gates\.sh\s+`+mode+`(?:['"]?(?:[\s;}]|$))`))
}

func (s *setup) callsAll(names []string, g gates) bool {
	return s.calls(names, "ci") && g.has("ci") || s.calls(names, "static") && s.calls(names, "runtime") && g.isSplit()
}

func (s *setup) checkGates() {
	g := gates{s.read(gatesFile), isExecutable(s.path(gatesFile))}
	if g.isRunnable {
		s.checkGateScript(g)
	} else {
		s.need("gates", "scripts/gates.sh with 'staged' and 'ci' modes, called by both the pre-commit hook and CI (template: "+filepath.Join(s.standard, "enforcement/templates/checks/gates.sh")+")")
	}
	s.checkGitHook()
	s.checkMessageHook()
	s.checkCI(g)
	s.checkSpelling(g)
}

func (s *setup) checkGateScript(g gates) {
	ci := g.branch("ci")
	if !g.has("ci") {
		ci = append(g.branch("static"), g.branch("runtime")...)
	}
	if !g.has("staged") || !g.has("ci") && !g.isSplit() {
		s.need("gates", "scripts/gates.sh is missing staged or ci modes")
	} else if placeholder.MatchString(g.text) {
		s.need("gates", "scripts/gates.sh still contains an unfilled gate placeholder")
	}
	if !anyLine(g.branch("staged"), gatesScan, delegates) {
		s.need("secret-scan", "scripts/gates.sh staged mode does not run gitleaks git --staged")
	}
	if !anyLine(g.branch("staged"), rulesCall, delegates) || !anyLine(ci, rulesCall, delegates) {
		s.need("rule-check", "scripts/gates.sh does not run the rule check in "+ruleChecker)
	}
	hasTools := slices.ContainsFunc(commandLines(g.text), func(line string) bool { return !otherChecks.MatchString(line) && toolchain.MatchString(line) })
	if len(s.parts.Languages) > 0 && !hasTools {
		s.need("gates", "scripts/gates.sh does not run any test or toolchain gate for "+strings.Join(s.parts.Languages, ", "))
	}
}

func (s *setup) hooksFolder() string {
	if folder, found := git(s.root, "rev-parse", "--git-path", "hooks"); found {
		return folder
	}
	return ".git/hooks"
}

func (s *setup) checkGitHook() {
	own := s.hooksFolder() + "/pre-commit"
	candidates := s.matching(hookManagers...)
	if len(candidates) == 0 && isExecutable(s.path(own)) {
		candidates = []string{own}
	}
	switch {
	case len(candidates) > 0:
		if !slices.ContainsFunc(candidates, func(name string) bool { return s.callsStaged(name) }) {
			s.need("gates", "pre-commit hook does not run scripts/gates.sh staged")
		}
	case project.IsFile(s.path(own)):
		s.need("gates", ".git/hooks/pre-commit is not executable")
	default:
		s.need("gates", "pre-commit hook running ./scripts/gates.sh staged (template: "+filepath.Join(s.standard, "enforcement/templates/git-hooks/pre-commit")+")")
	}
}

func (s *setup) callsStaged(name string) bool {
	return regexp.MustCompile(`(?m)(?:^|[\s{;])(?:-\s+)?(?:run:|entry:)?\s*(?:exec\s+|(?:bash|sh)\s+['"]?)?(?:\./)?scripts/gates\.sh\s+staged(?:['"]?(?:[\s;}]|$))`).MatchString(s.readAny(name))
}

func (s *setup) readAny(name string) string {
	if !filepath.IsAbs(name) {
		return s.read(name)
	}
	return detect.Read(filepath.Dir(name), filepath.Base(name))
}

func (s *setup) checkMessageHook() {
	for _, name := range hookManagers[1:] {
		if strings.Contains(s.read(name), "commit-msg") {
			return
		}
	}
	name, own := ".husky/commit-msg", s.hooksFolder()+"/commit-msg"
	if !s.exists(name) {
		name = own
		if s.exists(own) && !isExecutable(s.path(own)) {
			s.need("commit-message", ".git/hooks/commit-msg is not executable")
			return
		}
	}
	text := s.readAny(name)
	switch hasRule := messageRule.MatchString(text); {
	case text == "":
		s.need("commit-message", "commit-msg hook, single-line Conventional Commit (template: "+filepath.Join(s.standard, "enforcement/templates/git-hooks/commit-msg")+")")
	case !hasRule && alwaysPass.MatchString(text):
		s.need("commit-message", "commit-msg hook is inert (must enforce single-line Conventional Commits)")
	case !hasRule:
		s.need("commit-message", "commit-msg hook does not enforce single-line Conventional Commits")
	}
}

func (s *setup) checkCI(g gates) {
	files := s.matching(ciPatterns...)
	if len(files) == 0 {
		s.need("ci", "CI that runs the gates (template: "+filepath.Join(s.standard, "enforcement/templates/ci/verify.yml")+")")
		return
	}
	if s.anyMatches(files, regexp.MustCompile(`REPLACE_WITH_TOOLCHAIN|Replace this step with the setup actions`)) {
		s.need("ci", "CI still has the template Toolchain step: replace it with the project's language setup")
	}
	if !g.isRunnable || !s.callsAll(files, g) {
		s.need("ci", "CI does not run scripts/gates.sh ci")
	}
	hasScan := s.anyMatches(files, ciScan)
	if g.isRunnable {
		hasScan = hasScan || s.calls(files, "ci") && anyLine(g.branch("ci"), fullScan)
		hasScan = hasScan || s.calls(files, "static") && s.calls(files, "runtime") && anyLine(g.branch("static"), fullScan)
	}
	if !hasScan {
		s.need("ci-secret-scan", "CI does not run gitleaks git")
	}
}

func (s *setup) checkSpelling(g gates) {
	configs := s.matching(spellConfigs...)
	switch {
	case len(configs) == 0:
		s.need("spelling", "jargon check: cspell with flagWords in the hook and CI (template: "+filepath.Join(s.standard, "enforcement/templates/checks/cspell.json")+"; run with --report flagged)")
	case !s.anyMatches(configs, regexp.MustCompile(`flagWords`)):
		s.need("spelling", "cspell configuration is missing flagWords")
	case g.isRunnable && !anyLine(commandLines(g.text), regexp.MustCompile(`cspell`), delegates):
		s.need("spelling", "scripts/gates.sh does not run cspell")
	}
}

func (s *setup) installedHooks() []string {
	own := s.hooksFolder() + "/pre-commit"
	if !isExecutable(s.path(own)) {
		return nil
	}
	starts := strings.Join(commandLines(s.readAny(own)), "\n")
	hasLefthook := usesLefthook.MatchString(starts)
	used := map[string]bool{".husky/pre-commit": strings.Contains(own, ".husky/"), "lefthook.yml": hasLefthook, "lefthook.yaml": hasLefthook, ".pre-commit-config.yaml": usesPreCommit.MatchString(starts)}
	found := []string{own}
	for _, name := range hookManagers {
		if used[name] && s.exists(name) {
			found = append(found, name)
		}
	}
	return found
}

func (s *setup) commandsOf(files []string, modes ...string) []string {
	g := gates{text: s.read(gatesFile)}
	var lines []string
	for _, name := range files {
		lines = append(lines, commandLines(s.readAny(name))...)
	}
	for _, mode := range modes {
		if slices.ContainsFunc(files, func(name string) bool {
			return s.calls([]string{name}, mode) || mode == "staged" && s.callsStaged(name)
		}) {
			lines = append(lines, g.branch(mode)...)
		}
	}
	return lines
}

func (s *setup) checkDeclaredChecks() {
	installed := s.installedHooks()
	lines := s.commandsOf(installed, "staged")
	if command := s.settings.checks; command != "" {
		s.missing = slices.DeleteFunc(s.missing, func(found item) bool {
			return slices.ContainsFunc(replaced, func(start string) bool { return strings.HasPrefix(found.text, start) })
		})
		isRun := func(lines []string) bool {
			return anyLine(lines, regexp.MustCompile(`(?:^|[^\w-])`+regexp.QuoteMeta(command)+`(?:$|[^\w-])`))
		}
		if !isRun(lines) {
			s.need("own-checks", "pre-commit hook does not run `"+command+"`")
		}
		if files := s.matching(ciPatterns...); len(files) > 0 && !isRun(s.commandsOf(files, "ci", "static", "runtime")) {
			s.need("own-checks-ci", "CI does not run `"+command+"`")
		}
	}
	if anyLine(lines, stagedScan, gatesScan, delegates) {
		return
	}
	if s.level == project.Client && len(installed) > 1 {
		s.tell("No secret scan runs before a commit here: " + installed[1] + " belongs to them and has none. Run `gitleaks git --staged` yourself before each commit, or propose it to them")
		return
	}
	hint := ""
	for _, name := range hookManagers {
		if hint == "" && s.exists(name) && !slices.Contains(installed, name) {
			hint = "; " + name + " is not installed in this copy, run its install command"
		}
	}
	s.need("secret-scan", "secret scan before each commit (gitleaks git --staged in a pre-commit hook that git runs"+hint+")")
}
