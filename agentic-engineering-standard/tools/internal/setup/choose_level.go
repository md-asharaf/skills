package setup

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/detect"
	"agent-standards/internal/project"
	"agent-standards/internal/rules"
)

var (
	fullMemory = []string{"TASK.md", "docs/AUDIT_BACKLOG.md"}
	testName   = regexp.MustCompile(`(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.|(^|/)test_`)
	ownRule    = regexp.MustCompile(`(?i)enforced by[* \t]*:[* \t]*[^*<\s]`)
	ownRules   = regexp.MustCompile(`(?s)\n## [^\r\n]*This project's own rules\r?\n(.*?)(?:\n## |$)`)
	endings    = map[string][]string{
		"code":           strings.Fields(".ts .tsx .js .jsx .mjs .cjs .vue .svelte .py .go .rs .java .kt .php .cs .dart .rb .swift .c .cpp .ex"),
		"script":         strings.Fields(".sh .bash .zsh"),
		"infrastructure": strings.Fields(".tf .tofu"),
		"pages":          {".html"},
	}
	kinds = []struct{ trait, words string }{
		{"infrastructure", "infrastructure files"}, {"code", "a library or tool"}, {"script", "a few scripts"}, {"pages", "static web pages"},
	}
	tools = []struct {
		trait string
		words []string
		text  string
	}{
		{"script", []string{"shellcheck"}, "shell scripts: shellcheck"},
		{"infrastructure", []string{"tflint", "terraform validate", "tofu validate"}, "infrastructure: terraform fmt -check, terraform validate and tflint"},
		{"image", []string{"hadolint", "trivy"}, "Dockerfile: hadolint, and a trivy scan of the built image"},
		{"pages", []string{"html-validate", "htmlhint", "lychee"}, "web pages: html-validate and a link check such as lychee"},
		{"published", []string{"publint", "attw"}, "published package: publint, so that others can import it"},
	}
	commandFiles = strings.Fields("package.json Makefile justfile Taskfile.yml pyproject.toml tox.ini scripts/gates.sh .pre-commit-config.yaml lefthook.yml lefthook.yaml .husky/pre-commit")
)

type settings struct {
	fields  map[string]json.RawMessage
	level   string
	checks  string
	reasons map[string]string
	problem string
}

func readSettings(root string) settings {
	found := settings{level: project.Level(root)}
	place := project.SettingsPath(root)
	if place == "" {
		return found
	}
	data, err := os.ReadFile(place)
	if err != nil || json.Unmarshal(data, &found.fields) != nil || found.fields == nil {
		found.problem = filepath.Base(place) + " is not valid JSON"
		return found
	}
	if json.Unmarshal(found.fields["checks"], &found.checks) != nil {
		found.checks = ""
	}
	found.checks = strings.TrimSpace(found.checks)
	if json.Unmarshal(found.fields["exceptions"], &found.reasons) != nil {
		found.reasons = nil
	}
	return found
}

func (s *setup) hasFullMemory() bool {
	return !slices.ContainsFunc(fullMemory, func(name string) bool { return !s.exists(name) })
}

func (s *setup) isSetUp() bool {
	return s.exists(".skills") || len(s.settings.fields) > 0 || s.settings.problem != "" || s.hasFullMemory()
}

func (s *setup) saveLevel() error {
	if s.level == "" {
		return nil
	}
	saved := s.settings
	switch {
	case saved.problem != "":
		return fmt.Errorf("%s; fix it first, nothing was changed", saved.problem)
	case len(saved.fields) > 0 && saved.level != s.level:
		return fmt.Errorf("this project already has a saved setup level; the owner changes it in agent-setup.json (or .agents/setup.json)")
	case s.level != project.Full && len(saved.fields) == 0 && s.hasFullMemory():
		return fmt.Errorf("this project is set up at the full level; the owner lowers it by writing agent-setup.json")
	case saved.fields["level"] != nil:
		return nil
	}
	fields := map[string]json.RawMessage{"level": json.RawMessage(`"` + s.level + `"`)}
	maps.Copy(fields, saved.fields)
	text, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	name := project.SettingsFile
	if s.level == project.Client {
		name = project.LocalFile
	}
	return s.write(name, string(text)+"\n")
}

func (s *setup) belongsToOthers() bool {
	own, _ := git(s.root, "config", "user.email")
	authors, _ := git(s.root, "log", "-n", "500", "--format=%ae")
	return own != "" && authors != "" && !slices.Contains(strings.Fields(strings.ToLower(authors)), strings.ToLower(own))
}

func (s *setup) suggestLevel() (level, reason string) {
	if s.belongsToOthers() {
		return project.Client, "none of its recent commits are yours"
	}
	parts := detect.Find(s.root)
	switch {
	case len(parts.Servers) > 0 && len(parts.UIs) > 0:
		return project.Full, "it has a server and a UI"
	case len(parts.Servers) > 0:
		return project.Full, "it has a server"
	case len(parts.UIs) > 0:
		return project.Full, "it has a UI"
	}
	traits := s.traits()
	for _, kind := range kinds {
		if traits[kind.trait] {
			return project.Light, "it looks like " + kind.words
		}
	}
	return project.Light, "it looks like notes or documents"
}

func (s *setup) askLevel() []string {
	level, reason := s.suggestLevel()
	return []string{
		"Nothing was created: this project has no setup level yet (" + s.root + ").",
		"Suggested level: " + level + ", because " + reason + ".",
		"  full    your products: task and decision files, checks at commit and in CI",
		"  light   scripts, libraries, prototypes: a short guide and a secret scan",
		"  client  other people's repositories: local help only, nothing git can see",
		"Choose with: setup --level " + level,
	}
}

func (s *setup) traits() map[string]bool {
	found := map[string]bool{}
	for _, name := range detect.Files(s.root) {
		for trait, suffixes := range endings {
			found[trait] = found[trait] || slices.Contains(suffixes, strings.ToLower(filepath.Ext(name)))
		}
		found["image"] = found["image"] || strings.HasPrefix(filepath.Base(name), "Dockerfile")
		found["tested"] = found["tested"] || testName.MatchString(name)
	}
	found["pages"] = found["pages"] && !s.exists("package.json")
	var about map[string]json.RawMessage
	if json.Unmarshal([]byte(s.read("package.json")), &about) == nil {
		isShared := slices.ContainsFunc([]string{"exports", "main", "types", "bin"}, func(name string) bool { return about[name] != nil })
		found["published"] = isShared && about["name"] != nil && string(about["private"]) != "true"
	}
	return found
}

func (s *setup) advice(commands []string) []string {
	traits := s.traits()
	known := strings.Join(commands, "\n")
	for _, name := range commandFiles {
		known += "\n" + s.read(name)
	}
	var found []string
	for _, tool := range tools {
		if traits[tool.trait] && !slices.ContainsFunc(tool.words, func(word string) bool { return strings.Contains(known, word) }) {
			found = append(found, tool.text)
		}
	}
	if traits["code"] && !traits["tested"] {
		found = append(found, "no tests found: start with the part that would hurt most if it broke")
	}
	hasChecks := s.settings.checks != "" || s.level == project.Full
	if !hasChecks && (traits["code"] || traits["script"] || traits["infrastructure"]) {
		found = append(found, "one command that runs this project's checks, saved as `checks` in agent-setup.json and run before each commit")
	}
	if s.level == project.Full && s.exists("AGENTS.md") && !namesOwnRule(s.read("AGENTS.md")) {
		found = append(found, "AGENTS.md names no rule of its own: find what can go wrong in this project and give each rule its own check (project-setup step 5)")
	}
	return found
}

func namesOwnRule(guide string) bool {
	if own := ownRules.FindStringSubmatch(guide); own != nil {
		guide = own[1]
	}
	return ownRule.MatchString(guide)
}

func (s *setup) settingsProblems() []string {
	if s.settings.problem != "" {
		return []string{s.settings.problem}
	}
	problems := rules.SettingsProblems(s.settings.fields)
	if len(s.settings.reasons) > 0 && s.level != project.Client && !s.exists(project.SettingsFile) {
		problems = append(problems, "exceptions belong in the tracked agent-setup.json, not in .agents/setup.json")
	}
	return problems
}
