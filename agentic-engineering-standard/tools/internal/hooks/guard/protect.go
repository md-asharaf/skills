package guard

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

type protection []*regexp.Regexp

var ownPaths = protection{
	regexp.MustCompile(`^/etc/claude-code(?:/|$)|^/Library/Application Support/ClaudeCode(?:/|$)`),
	regexp.MustCompile(`(?:^|/)\.claude/settings(?:\.local)?\.json$`),
	regexp.MustCompile(`(?:^|/)\.(?:agents|cursor)/hooks\.json$`),
	regexp.MustCompile(`(?:^|/)\.(?:agents|claude)/protected-paths\.txt$`),
	regexp.MustCompile(`(?:^|/)\.(?:agents|claude|cursor)(?:$|/[^/]*[*?\[{])`),
	regexp.MustCompile(`(?:^|/)\.husky(?:/|$)|(?:^|/)\.git/(?:hooks(?:/|$)|config$)`),
	regexp.MustCompile(`agentic-engineering-standard/(?:agents|tools)(?:/|$)`),
}

var projectLists = []string{".agents/protected-paths.txt", ".claude/protected-paths.txt"}

func protectedPaths(dir string) protection {
	for folder := filepath.Clean(dir); ; folder = filepath.Dir(folder) {
		var own protection
		for _, list := range projectLists {
			own = append(own, listedPaths(filepath.Join(folder, list))...)
		}
		_, err := os.Stat(filepath.Join(folder, ".git"))
		if len(own) > 0 || err == nil || folder == filepath.Dir(folder) {
			return append(slices.Clone(ownPaths), own...)
		}
	}
}

func listedPaths(file string) protection {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var found protection
	for line := range strings.Lines(string(data)) {
		name, _, _ := strings.Cut(line, "#")
		if name = strings.TrimSpace(name); name != "" {
			found = append(found, regexp.MustCompile(regexp.QuoteMeta(name)))
		}
	}
	return found
}

func (p protection) matches(path string) bool {
	return slices.ContainsFunc(p, func(pattern *regexp.Regexp) bool { return pattern.MatchString(path) })
}

func (p protection) covers(path string, dirs []string) bool {
	if p.matches(path) {
		return true
	}
	for _, dir := range dirs {
		located := shell.Join(dir, os.ExpandEnv(path))
		if p.matches(located) || p.matches(resolved(located)) {
			return true
		}
	}
	return false
}

func (p protection) changedBy(c shell.Command) bool {
	targets := c.WriteTargets()
	if _, verb, args := splitGit(c); verb == "mv" || verb == "rm" {
		targets = append(targets, shell.Operands(args)...)
	}
	if c.ScriptWrites() {
		targets = append(targets, pieces(c.Script)...)
	}
	return slices.ContainsFunc(targets, func(target string) bool {
		if strings.Contains(target, "$(") || strings.Contains(target, "`") {
			return slices.ContainsFunc(pieces(target), p.matches)
		}
		return p.covers(target, c.Dirs)
	})
}

func pieces(text string) []string {
	return strings.FieldsFunc(text, func(letter rune) bool { return strings.ContainsRune(" \t\n'\"`()[],;=<>|&", letter) })
}

func resolved(path string) string {
	if actual, err := filepath.EvalSymlinks(path); err == nil {
		return actual
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolved(parent), filepath.Base(path))
}
