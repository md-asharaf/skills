package setup

import (
	"os"
	"path/filepath"
	"regexp"
)

const (
	hardRules   = ".skills/agentic-engineering-standard/HARD-RULES.md"
	reviewList  = ".skills/agentic-engineering-standard/enforcement/REVIEW.md"
	serverRules = "backend-engineering-standard"
	uiRules     = "frontend-engineering-standard"
	repoRules   = "monorepo-engineering-standard"
	ruleChecker = "scripts/checks/rules"
	oldChecker  = "scripts/checks/check-rules.py"
	knownList   = "scripts/checks/known-problems.json"
	semgrepFile = "scripts/checks/semgrep.yml"
	gatesFile   = "scripts/gates.sh"
)

var (
	codeProblem  = regexp.MustCompile(`:\d+ [a-z-]+: `)
	semgrepRule  = regexp.MustCompile(`(?m)^  - id: ([\w.-]+)$`)
	ruleHeader   = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n(.*)$`)
	globsLine    = regexp.MustCompile(`(?m)^globs:\s*(.*)$`)
	spellConfigs = []string{"cspell.json", ".cspell.json", "cspell.config.*"}
	hookManagers = []string{".husky/pre-commit", "lefthook.yml", "lefthook.yaml", ".pre-commit-config.yaml"}
)

func (s *setup) write(name, text string) error {
	place := s.path(name)
	if err := os.MkdirAll(filepath.Dir(place), 0o755); err != nil {
		return err
	}
	return os.WriteFile(place, []byte(text), 0o644)
}

func (s *setup) create(check, name, text string) error {
	if _, err := os.Lstat(s.path(name)); err == nil {
		return nil
	}
	if s.check {
		s.need(check, name)
		return nil
	}
	s.created = append(s.created, name)
	return s.write(name, text)
}

func (s *setup) createGuide(check, name, guide string) error {
	text, err := s.guide(guide)
	if err != nil {
		return err
	}
	return s.create(check, name, text)
}

func (s *setup) createProgram(name, text string) error {
	if s.check || s.exists(name) {
		return nil
	}
	if err := s.create("gates", name, text); err != nil {
		return err
	}
	return os.Chmod(s.path(name), 0o755)
}
