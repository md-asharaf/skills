package setup

import (
	"time"

	"agent-standards/internal/project"
)

func (s *setup) addGuides() error {
	if s.level == project.Client {
		return nil
	}
	if err := s.createGuide("guides", "AGENTS.md", "agents-"+s.level); err != nil {
		return err
	}
	if s.uses(claude) {
		if err := s.createGuide("guides", "CLAUDE.md", "claude"); err != nil {
			return err
		}
	}
	if s.uses(antigravity) {
		return s.createGuide("guides", "GEMINI.md", "gemini")
	}
	return nil
}

func (s *setup) addToolFiles() error {
	if s.uses(copilot) {
		if err := s.createGuide("guides", ".github/copilot-instructions.md", "pointer"); err != nil {
			return err
		}
	}
	topics := []string{"tests"}
	if len(s.parts.Servers) > 0 {
		topics = append(topics, "backend-data", "backend-api")
	}
	if len(s.parts.UIs) > 0 {
		topics = append(topics, "frontend-ui")
	}
	for _, topic := range topics {
		if err := s.addTopic(topic); err != nil {
			return err
		}
	}
	return s.addHookFiles()
}

func (s *setup) addTopic(name string) error {
	if !s.uses(antigravity) {
		return nil
	}
	text, err := s.template("agent-rules/" + name + ".md")
	if err != nil {
		return err
	}
	return s.create("agent-links", ".agents/rules/"+name+".md", text)
}

func (s *setup) addMemory() error {
	if s.level != project.Full {
		return nil
	}
	guides := [][2]string{
		{"TASK.md", "task"}, {"SPEC.md", "spec"}, {"docs/README.md", "docs"}, {"docs/BACKLOG.md", "backlog"}, {"docs/AUDIT_BACKLOG.md", "audit"},
		{"docs/DECISIONS.md", "decisions"}, {"docs/archive/COMPLETED_" + time.Now().Format("2006_01") + ".md", "archive"},
	}
	for _, guide := range guides {
		hasOther := guide[0] == "SPEC.md" && s.exists("SPECS.md") || guide[1] == "archive" && len(s.matching("docs/archive/COMPLETED_*.md")) > 0
		if hasOther {
			continue
		}
		if err := s.createGuide("project-memory", guide[0], guide[1]); err != nil {
			return err
		}
	}
	for _, folder := range []string{"docs/designs", "docs/reports"} {
		if s.exists(folder) {
			continue
		}
		if s.check {
			s.need("project-memory", folder+"/")
			continue
		}
		s.created = append(s.created, folder+"/")
		if err := s.write(folder+"/.gitkeep", ""); err != nil {
			return err
		}
	}
	return nil
}
