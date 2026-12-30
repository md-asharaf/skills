package setup

import (
	"path"
	"path/filepath"
	"strings"

	"agent-standards/internal/project"
)

const inspectionNote = "Name the rule files read and the existing pattern followed in the closing report."

func skillIndex(standard string) string { return ".skills/" + standard + "/SKILL.md" }

func (s *setup) addFolderPointers() error {
	if s.level == project.Client {
		return nil
	}
	for _, folder := range s.parts.Servers {
		if err := s.point(folder, serverRules, "Server rules"); err != nil {
			return err
		}
	}
	for _, folder := range s.parts.UIs {
		if err := s.point(folder, uiRules, "UI rules"); err != nil {
			return err
		}
	}
	if s.parts.Workspace {
		if err := s.point(".", repoRules, "Repository rules"); err != nil {
			return err
		}
	}
	return s.addSharedPointers()
}

func (s *setup) point(folder, standard, title string) error {
	if !s.exists(folder) {
		return nil
	}
	index, err := filepath.Rel(s.path(folder), s.path(skillIndex(standard)))
	if err != nil {
		return err
	}
	rules := "the index `" + filepath.ToSlash(index) + "` and all its `rules/*.md` files"
	line := "Read " + rules + " before the first edit, at most 8 in one call."
	if standard == repoRules {
		line = "Before changing the workspace, packages or pipeline, read " + rules + "."
	}
	var names []string
	if s.uses(claude) {
		names = append(names, "CLAUDE.md")
	}
	if folder != "." {
		names = append(names, "AGENTS.md")
	}
	for _, name := range names {
		if err := s.pointFrom(path.Join(folder, name), standard, title, line); err != nil {
			return err
		}
	}
	return nil
}

func (s *setup) pointFrom(name, standard, title, line string) error {
	text := s.read(name)
	if strings.Contains(text, standard+"/SKILL.md") {
		return nil
	}
	label := name + " pointer to " + standard
	if s.check {
		s.need("guides", label)
		return nil
	}
	s.created = append(s.created, label)
	switch heading, rest, _ := strings.Cut(text, "\n"); {
	case text == "":
		text = "# " + title + "\n\n" + line + "\n\n" + inspectionNote + "\n"
	case strings.HasPrefix(heading, "#"):
		text = heading + "\n\n" + line + "\n\n" + strings.TrimLeft(rest, "\n")
	default:
		text = line + "\n\n" + text
	}
	return s.write(name, text)
}

func (s *setup) addSharedPointers() error {
	if s.check {
		return nil
	}
	lines := [][2]string{}
	if len(s.parts.Servers) > 0 {
		lines = append(lines, [2]string{serverRules, "Server code"})
	}
	if len(s.parts.UIs) > 0 {
		lines = append(lines, [2]string{uiRules, "UI code"})
	}
	for _, name := range s.sharedGuides() {
		text := s.read(name)
		for _, line := range lines {
			index := skillIndex(line[0])
			if text == "" || strings.Contains(text, index) {
				continue
			}
			text = strings.TrimRight(text, "\n") + "\n" + line[1] + " also follows `" + index + "` (read all its rules/*.md before the first edit, at most 8 in one call).\n"
			s.created = append(s.created, name+" pointer to "+index)
			if err := s.write(name, text); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *setup) sharedGuides() []string {
	var names []string
	for _, guide := range [][2]string{{antigravity, "GEMINI.md"}, {copilot, ".github/copilot-instructions.md"}} {
		if s.uses(guide[0]) {
			names = append(names, guide[1])
		}
	}
	return names
}

func (s *setup) checkPointers() {
	wants := func(name string, texts ...string) {
		for _, text := range texts {
			if s.exists(name) && !strings.Contains(s.read(name), text) {
				s.need("guides", name+" is missing required instruction: "+text)
			}
		}
	}
	if s.level == project.Full {
		wants("AGENTS.md", "SPEC.md")
	}
	wants("AGENTS.md", hardRules, reviewList)
	if s.uses(claude) {
		wants("CLAUDE.md", "@AGENTS.md")
	}
	for _, name := range s.sharedGuides() {
		wants(name, "HARD-RULES.md", reviewList)
		if name == "GEMINI.md" {
			wants(name, "@AGENTS.md")
		} else {
			wants(name, "AGENTS.md")
		}
		if len(s.parts.Servers) > 0 {
			wants(name, skillIndex(serverRules))
		}
		if len(s.parts.UIs) > 0 {
			wants(name, skillIndex(uiRules))
		}
	}
}
