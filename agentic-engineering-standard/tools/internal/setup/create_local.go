package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/project"
)

func (s *setup) addRepository() error {
	if s.exists(".git") {
		return nil
	}
	if s.check {
		s.need("agent-links", "git repository")
		return nil
	}
	if _, made := git(s.root, "init", "-q"); !made {
		return fmt.Errorf("git init failed in %s", s.root)
	}
	s.created = append(s.created, "git repository")
	return nil
}

func (s *setup) isTracked(name string) bool {
	_, tracked := git(s.root, "ls-files", "--error-unmatch", "--", name)
	return tracked
}

func (s *setup) addLocalFiles() error {
	if err := s.linkSkills(); err != nil {
		return err
	}
	entries := []string{".skills"}
	if s.uses(antigravity) || s.level == project.Client || s.exists(".agents") {
		entries = append(entries, ".agents/")
	}
	for cli, entry := range map[string]string{cursor: ".cursor/", copilot: ".github/copilot-instructions.md"} {
		if s.uses(cli) {
			entries = append(entries, entry)
		}
	}
	slices.Sort(entries)
	for _, entry := range entries {
		if err := s.ignore(entry); err != nil {
			return err
		}
	}
	return nil
}

func (s *setup) linkSkills() error {
	place := s.path(".skills")
	target, err := os.Readlink(place)
	isLink := err == nil
	switch {
	case isLink && target == s.skills, !isLink && project.Exists(place), s.level == project.Client && s.isTracked(".skills"):
		return nil
	case s.check && isLink:
		s.need("agent-links", ".skills link target mismatch")
		return nil
	case s.check:
		s.need("agent-links", ".skills link")
		return nil
	case isLink:
		if err := os.Remove(place); err != nil {
			return err
		}
	}
	s.created = append(s.created, ".skills -> "+s.skills)
	return os.Symlink(s.skills, place)
}

func (s *setup) ignoreFile() string {
	if s.level == project.Client {
		if name, found := git(s.root, "rev-parse", "--git-path", "info/exclude"); found {
			return name
		}
	}
	return ".gitignore"
}

func (s *setup) ignore(entry string) error {
	name := s.ignoreFile()
	text := s.read(name)
	if filepath.IsAbs(name) {
		data, err := os.ReadFile(name)
		if err == nil {
			text = string(data)
		}
	}
	plain := strings.TrimSuffix(entry, "/")
	isListed := slices.ContainsFunc(strings.Split(text, "\n"), func(line string) bool { return strings.TrimSuffix(strings.TrimSpace(line), "/") == plain })
	for _, form := range []string{entry, plain} {
		_, ignored := git(s.root, "-c", "core.excludesFile=/dev/null", "check-ignore", "-q", "--no-index", form)
		isListed = isListed || ignored
	}
	if isListed {
		return nil
	}
	if s.check {
		s.need("agent-links", entry+" in "+name)
		return nil
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	s.created = append(s.created, entry+" in "+name)
	return s.write(name, text+entry+"\n")
}
