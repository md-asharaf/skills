package setup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/project"
)

var (
	allCLIs  = []string{antigravity, claude, cursor, copilot}
	cliNames = map[string]string{"agy": antigravity, "gemini": antigravity, "cursor-agent": cursor}
	signs    = []struct {
		cli   string
		files []string
	}{
		{antigravity, []string{".agents/hooks.json", "GEMINI.md"}},
		{claude, []string{".claude", "CLAUDE.md"}},
		{cursor, []string{".cursor"}},
		{copilot, []string{".github/copilot-instructions.md"}},
	}
	programs = []struct {
		cli      string
		commands []string
		folders  []string
	}{
		{antigravity, []string{"agy", "gemini"}, []string{".gemini/antigravity-cli", ".gemini/config"}},
		{claude, []string{"claude"}, []string{".claude"}},
		{cursor, []string{"cursor", "cursor-agent"}, []string{".cursor"}},
	}
)

func readCLIs(values []string, skipUnknown bool) ([]string, error) {
	var found []string
	for _, name := range strings.FieldsFunc(strings.ToLower(strings.Join(values, ",")), func(letter rune) bool { return strings.ContainsRune(", \t\n\r", letter) }) {
		if known := cliNames[name]; known != "" {
			name = known
		}
		switch {
		case name == "all":
			found = append(found, allCLIs...)
		case slices.Contains(allCLIs, name):
			found = append(found, name)
		case name != "auto" && !skipUnknown:
			return nil, fmt.Errorf("unknown cli: %s (expected one of %s, all, auto)", name, strings.Join(allCLIs, ", "))
		}
	}
	var unique []string
	for _, name := range found {
		if !slices.Contains(unique, name) {
			unique = append(unique, name)
		}
	}
	return unique, nil
}

func savedCLIs(file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	found, err := readCLIs([]string{string(data)}, true)
	if err != nil {
		return nil
	}
	return found
}

func (s *setup) activeCLIs() []string {
	if saved := savedCLIs(s.path(".agents/clis")); len(saved) > 0 {
		return saved
	}
	var found []string
	for _, sign := range signs {
		if s.check && slices.ContainsFunc(sign.files, s.exists) {
			found = append(found, sign.cli)
		}
	}
	if len(found) > 0 {
		return found
	}
	if saved := savedCLIs(filepath.Join(s.home, ".config", "agentic-standards", "clis")); len(saved) > 0 {
		return saved
	}
	return installedCLIs(s.home)
}

func installedCLIs(home string) []string {
	var found []string
	for _, program := range programs {
		isInstalled := slices.ContainsFunc(program.commands, func(name string) bool { _, err := exec.LookPath(name); return err == nil })
		if isInstalled || slices.ContainsFunc(program.folders, func(name string) bool { return project.Exists(filepath.Join(home, name)) }) {
			found = append(found, program.cli)
		}
	}
	if len(found) == 0 {
		return []string{antigravity, claude}
	}
	return found
}

func (s *setup) rememberCLIs() error {
	text := strings.Join(s.clis, "\n") + "\n"
	if s.check || s.read(".agents/clis") == text {
		return nil
	}
	if err := s.write(".agents/clis", text); err != nil {
		return err
	}
	s.created = append(s.created, ".agents/clis ("+strings.Join(s.clis, ",")+")")
	return nil
}

func SaveCLIs(home string, values []string) (active []string, isSaved bool, err error) {
	chosen, err := readCLIs(values, false)
	if err != nil {
		return nil, false, err
	}
	place := filepath.Join(home, ".config", "agentic-standards", "clis")
	if len(chosen) == 0 && project.Exists(place) {
		if saved := savedCLIs(place); len(saved) > 0 {
			return saved, false, nil
		}
	}
	if len(chosen) == 0 {
		chosen = installedCLIs(home)
	}
	text := strings.Join(chosen, "\n") + "\n"
	if data, err := os.ReadFile(place); err == nil && string(data) == text {
		return chosen, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(place), 0o755); err != nil {
		return nil, false, err
	}
	return chosen, true, os.WriteFile(place, []byte(text), 0o644)
}
