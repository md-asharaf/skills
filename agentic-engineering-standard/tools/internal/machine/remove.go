package machine

import (
	"os"
	"path/filepath"
	"strings"

	"agent-standards/internal/project"
)

func (i *installer) remove() error {
	folders := []string{filepath.Join(i.home, ".local/bin"), filepath.Join(i.home, ".agents/skills"), filepath.Join(i.home, ".agents/agents"), filepath.Join(i.home, ".claude/agents")}
	for _, folder := range skillFolders {
		folders = append(folders, filepath.Join(i.home, folder))
	}
	for _, folder := range folders {
		if err := i.removeLinks(folder); err != nil {
			return err
		}
	}
	if err := i.removeHardRules(); err != nil {
		return err
	}
	saved := filepath.Join(i.home, ".config/agentic-standards/clis")
	if project.Exists(saved) {
		i.done = append(i.done, saved)
		if err := os.Remove(saved); err != nil {
			return err
		}
	}
	i.todo = append(i.todo,
		"Left for you:",
		"  the global hooks: "+filepath.Join(i.standard, "scripts/managed-layer.sh")+" remove",
		"  the permission rules in ~/.claude/settings.json and ~/.gemini/antigravity-cli/settings.json, because they may also be your own",
		"  the files and the .skills link in each project, and this folder: "+i.skills)
	return nil
}

func (i *installer) removeLinks(folder string) error {
	entries, err := os.ReadDir(folder)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		place := filepath.Join(folder, entry.Name())
		target, err := os.Readlink(place)
		if err != nil || !strings.HasPrefix(target, i.skills+string(filepath.Separator)) {
			continue
		}
		if err := os.Remove(place); err != nil {
			return err
		}
		i.done = append(i.done, place)
	}
	return nil
}

func (i *installer) removeHardRules() error {
	guide := filepath.Join(i.home, ".claude/CLAUDE.md")
	data, err := os.ReadFile(guide)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	text := strings.Replace(string(data), i.guideText(), "", 1)
	for _, line := range i.imports() {
		text = strings.ReplaceAll(text, line+"\n", "")
	}
	if text == string(data) {
		return nil
	}
	i.done = append(i.done, "the hard rules in "+guide)
	return os.WriteFile(guide, []byte(text), 0o644)
}
