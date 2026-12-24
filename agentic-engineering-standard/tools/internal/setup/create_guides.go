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
	if s.uses(cursor) {
		if err := s.createGuide("guides", ".cursor/rules/standards.mdc", "cursor"); err != nil {
			return err
		}
	}
	topics := [][2]string{{"tests", "Test suite and CI rules"}}
	if len(s.parts.Servers) > 0 {
		topics = append(topics, [2]string{"backend-data", "Backend persistence and migration rules"}, [2]string{"backend-api", "Backend transport, service and API rules"})
	}
	if len(s.parts.UIs) > 0 {
		topics = append(topics, [2]string{"frontend-ui", "Frontend UI primitives, tokens, states and a11y rules"})
	}
	for _, topic := range topics {
		if err := s.addTopic(topic[0], topic[1]); err != nil {
			return err
		}
	}
	return s.addHookFiles()
}

func (s *setup) addTopic(name, about string) error {
	text, err := s.template("agent-rules/" + name + ".md")
	if err != nil {
		return err
	}
	if s.uses(antigravity) {
		if err := s.create("agent-links", ".agents/rules/"+name+".md", text); err != nil {
			return err
		}
	}
	if !s.uses(cursor) {
		return nil
	}
	body, globs := text, ""
	if parts := ruleHeader.FindStringSubmatch(text); parts != nil {
		body = parts[2]
		if line := globsLine.FindStringSubmatch(parts[1]); line != nil {
			globs = line[1]
		}
	}
	return s.create("agent-links", ".cursor/rules/"+name+".mdc", "---\ndescription: "+about+"\nglobs: "+globs+"\nalwaysApply: false\n---\n"+body)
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
		if guide[0] == "SPEC.md" && s.exists("SPECS.md") {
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
