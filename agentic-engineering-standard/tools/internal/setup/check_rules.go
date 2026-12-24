package setup

import (
	"fmt"
	"strings"

	"agent-standards/internal/coverage"
	"agent-standards/internal/project"
)

func (s *setup) checkRuleAnswers() {
	if s.level != project.Full {
		return
	}
	found, err := coverage.Check(s.root, s.skills, s.standards())
	if err != nil {
		s.need("rule-answers", err.Error())
		return
	}
	if len(found.Open) > 0 {
		s.need("rule-answers", listed("rule files without an answer in "+coverage.File, found.Open))
	}
	if len(found.Wrong) > 0 {
		s.need("rule-answers", listed("answers that do not hold in "+coverage.File, found.Wrong))
	}
	if len(found.Changed) > 0 {
		s.changedRules = []string{listed("rule files changed since they were answered in "+coverage.File, found.Changed)}
	}
}

func (s *setup) standards() []string {
	parts := []string{"agentic"}
	if len(s.parts.Servers) > 0 {
		parts = append(parts, "backend")
	}
	if len(s.parts.UIs) > 0 {
		parts = append(parts, "frontend")
	}
	if s.parts.Workspace {
		parts = append(parts, "monorepo")
	}
	return parts
}

func listed(title string, names []string) string {
	return fmt.Sprintf("%s (%d): %s", title, len(names), strings.Join(names, ", "))
}
