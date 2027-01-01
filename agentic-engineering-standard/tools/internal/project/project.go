package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	Full   = "full"
	Light  = "light"
	Client = "client"

	SettingsFile = "agent-setup.json"
	LocalFile    = ".agents/setup.json"
)

var (
	Levels       = []string{Full, Light, Client}
	SkippedDirs  = []string{"node_modules", "dist", "build", ".next", "vendor", "target", ".venv", "venv", "__pycache__", "coverage", ".turbo", ".git", ".skills"}
	codeSuffixes = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs .vue .svelte .astro .py .ipynb .go .rs .java .kt .kts .scala .php .cs .fs" +
		" .dart .rb .swift .m .c .h .cc .cpp .hpp .ex .exs .sql .sh .bash .zsh .css .scss .sass .less .html")
)

var BuiltFrom string

type Settings struct {
	Level      string            `json:"level"`
	Checks     string            `json:"checks"`
	Exceptions map[string]string `json:"exceptions"`
}

func IsCode(path string) bool {
	return slices.Contains(codeSuffixes, strings.ToLower(filepath.Ext(path)))
}

func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func IsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func Root(start string) string {
	for folder := filepath.Clean(start); ; folder = filepath.Dir(folder) {
		if Exists(filepath.Join(folder, ".git")) {
			return folder
		}
		if folder == filepath.Dir(folder) {
			return ""
		}
	}
}

func mainWorktree(root string) string {
	marker := filepath.Join(root, ".git")
	if !IsFile(marker) {
		return ""
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		return ""
	}
	_, target, _ := strings.Cut(string(data), "gitdir:")
	folder := strings.TrimSpace(target)
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(root, folder)
	}
	parent := filepath.Dir(folder)
	if filepath.Base(parent) != "worktrees" || filepath.Base(filepath.Dir(parent)) != ".git" {
		return ""
	}
	return filepath.Dir(filepath.Dir(parent))
}

func SettingsPath(root string) string {
	places := []string{filepath.Join(root, SettingsFile), filepath.Join(root, LocalFile)}
	if main := mainWorktree(root); main != "" {
		places = append(places, filepath.Join(main, LocalFile))
	}
	for _, place := range places {
		if IsFile(place) {
			return place
		}
	}
	return ""
}

func Level(root string) string {
	data, err := os.ReadFile(SettingsPath(root))
	if err != nil {
		return Full
	}
	var settings struct {
		Level string `json:"level"`
	}
	if json.Unmarshal(data, &settings) != nil || !slices.Contains(Levels, settings.Level) {
		return Full
	}
	return settings.Level
}

func SkillsFolder() string {
	if folder := os.Getenv("SKILLS_SOURCE"); folder != "" {
		return folder
	}
	if BuiltFrom != "" && Exists(BuiltFrom) {
		return BuiltFrom
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "coding", "skills")
}
