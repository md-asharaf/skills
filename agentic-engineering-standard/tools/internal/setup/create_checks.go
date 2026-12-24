package setup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/detect"
	"agent-standards/internal/examples"
	"agent-standards/internal/project"
	"agent-standards/internal/rules"
)

func (s *setup) addChecks() error {
	if s.level != project.Full {
		return nil
	}
	if err := s.addRuleChecker(); err != nil {
		return err
	}
	if err := s.addSemgrep(); err != nil || s.check {
		return err
	}
	if s.settings.checks == "" {
		text, err := s.template("checks/gates.sh")
		if err != nil {
			return err
		}
		if err := s.createProgram(gatesFile, text); err != nil {
			return err
		}
	}
	if len(s.matching(spellConfigs...)) > 0 {
		return nil
	}
	text, err := s.template("checks/cspell.json")
	if err != nil {
		return err
	}
	return s.create("spelling", "cspell.json", text)
}

func (s *setup) addRuleChecker() error {
	if s.exists(ruleChecker) || s.exists(oldChecker) && (s.check || s.settings.checks != "" || s.exists(gatesFile)) {
		return nil
	}
	if s.check {
		s.need("rule-check", ruleChecker+" (language-independent rule check)")
		return nil
	}
	if err := s.copyProgram("rules", ruleChecker); err != nil {
		return err
	}
	s.created = append(s.created, ruleChecker+"/")
	return s.recordOldProblems()
}

func (s *setup) copyProgram(name, folder string) error {
	source := filepath.Join(s.standard, "tools", "internal", name)
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			return err
		}
		if err := s.write(folder+"/"+entry.Name(), strings.Replace(string(data), "package "+name+"\n", "package main\n", 1)); err != nil {
			return err
		}
	}
	for file, template := range map[string]string{"main.go": "checks/rules-main.go.txt", "go.mod": "checks/rules-go.mod.txt"} {
		text, err := s.template(template)
		if err != nil {
			return err
		}
		if err := s.write(folder+"/"+file, text); err != nil {
			return err
		}
	}
	return nil
}

func (s *setup) recordOldProblems() error {
	if s.exists(knownList) {
		return nil
	}
	var out strings.Builder
	if !s.isFirst {
		_, err := rules.Run([]string{"--include-untracked", s.root}, &out)
		if codeProblem.MatchString(strings.ReplaceAll(out.String(), "warning: ", "")) {
			s.tell("Existing code already breaks some rules: approve running the rule check with --record-known, so only new problems are reported")
		}
		return err
	}
	_, err := rules.Run([]string{"--include-untracked", "--record-known", s.root}, &out)
	if err == nil && s.exists(knownList) {
		s.created = append(s.created, knownList)
		s.tell("Existing code: " + strings.TrimSpace(out.String()) + " in " + knownList + ", so only new ones are reported. Lower the list as old code is fixed")
	}
	return err
}

func (s *setup) addSemgrep() error {
	if s.exists(semgrepFile) {
		return nil
	}
	text, err := s.template("checks/semgrep.yml")
	if err != nil {
		return err
	}
	wanted := fittingRules(text, s.parts)
	if wanted == "" {
		return nil
	}
	if err := s.create("architecture", semgrepFile, wanted); err != nil || s.check || s.exists(examples.Folder) {
		return err
	}
	return s.addExamples(wanted)
}

func (s *setup) addExamples(rules string) error {
	if err := s.copyProgram("examples", examples.Folder); err != nil {
		return err
	}
	s.created = append(s.created, examples.Folder+"/")
	if s.settings.checks != "" || s.exists(gatesFile) {
		s.tell("Run the examples of the semgrep rules in your own checks: go run -C " + examples.Folder + " . ../../..")
	}
	for _, match := range semgrepRule.FindAllStringSubmatch(rules, -1) {
		name := match[1]
		text, err := s.template("checks/semgrep-examples/" + name + ".txt")
		if err != nil {
			return err
		}
		if err := s.write(examples.Folder+"/"+name+".txt", text); err != nil {
			return err
		}
	}
	return nil
}

func fittingRules(text string, parts detect.Parts) string {
	hasServer := len(parts.Servers) > 0
	isCode := hasServer || len(parts.UIs) == 0
	uses := func(names ...string) bool {
		return isCode && slices.ContainsFunc(names, func(name string) bool { return slices.Contains(parts.Languages, name) })
	}
	fits := map[string]bool{"ts": uses("typescript", "javascript", "deno"), "py": uses("python"), "go": uses("go"), "ui": len(parts.UIs) > 0 && parts.JSX, "idempotency": hasServer}
	wanted := ""
	starts := semgrepRule.FindAllStringSubmatchIndex(text, -1)
	for index, at := range starts {
		end := len(text)
		if index+1 < len(starts) {
			end = starts[index+1][0]
		}
		if group, _, _ := strings.Cut(text[at[2]:at[3]], "-"); fits[group] {
			wanted += text[at[0]:end]
		}
	}
	if wanted == "" {
		return ""
	}
	return "rules:\n" + wanted
}

func (s *setup) addHooks() error {
	if s.check || slices.ContainsFunc(append([]string{".husky"}, hookManagers...), s.exists) {
		return nil
	}
	folder, _ := git(s.root, "rev-parse", "--git-path", "hooks")
	common, _ := git(s.root, "rev-parse", "--git-common-dir")
	if folder == "" || folder != common+"/hooks" {
		return nil
	}
	name := "pre-commit"
	if s.level != project.Full || s.settings.checks != "" {
		name = "pre-commit-secrets"
	}
	text, err := s.template("git-hooks/" + name)
	if err != nil {
		return err
	}
	if s.settings.checks != "" {
		text = strings.ReplaceAll(text, "\nexec ", "\n") + s.settings.checks + "\n"
	}
	if err := s.createProgram(folder+"/pre-commit", text); err != nil || s.level != project.Full {
		return err
	}
	text, err = s.template("git-hooks/commit-msg")
	if err != nil {
		return err
	}
	return s.createProgram(folder+"/commit-msg", text)
}
