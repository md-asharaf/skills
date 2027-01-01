package rules

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	SkippedDirs = []string{"node_modules", "dist", "build", ".next", "vendor", "target", ".venv", "venv", "__pycache__", "coverage", ".turbo", ".git", ".skills"}
	untracked   = []string{"build", "target"}
	testPath    = regexp.MustCompile(`(?i:(^|[/.])(tests?|__tests__|spec)/|[._-](test|spec)\.|(^|/)(test_[^/]+|tests|conftest)\.py$)|(^|/)src/[a-z]\w*Test/(java|kotlin|scala)/|[a-z0-9]Tests/.*\.(cs|fs|swift)$`)
)

type sourceFile struct {
	path   string
	suffix string
	text   string
	isTest bool
	pieces []piece
}

type project struct {
	root   string
	staged bool
}

func IsTest(name string) bool { return testPath.MatchString(name) }

func git(root string, args ...string) (string, bool) {
	command := exec.CommandContext(context.Background(), "git", args...)
	command.Dir = root
	answer, err := command.Output()
	return string(answer), err == nil
}

func isSkipped(path string, tracked bool) bool {
	return slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool {
		return slices.Contains(SkippedDirs, part) && (!tracked || !slices.Contains(untracked, part))
	})
}

func gitNames(root string, args ...string) ([]string, bool) {
	listing, answered := git(root, append(args, "-z")...)
	names := strings.Split(listing, "\x00")
	return slices.DeleteFunc(names, func(name string) bool { return name == "" || isSkipped(name, true) }), answered
}

func (p project) files(withUntracked bool) []string {
	if p.staged {
		names, _ := gitNames(p.root, "diff", "--cached", "--name-only", "--diff-filter=ACMR")
		return names
	}
	return p.tracked(withUntracked)
}

func (p project) tracked(withUntracked bool) []string {
	names, answered := gitNames(p.root, "ls-files")
	if !answered {
		return p.walk()
	}
	if withUntracked {
		more, _ := gitNames(p.root, "ls-files", "--others", "--exclude-standard")
		names = append(names, more...)
	}
	return names
}

func (p project) walk() []string {
	var names []string
	err := filepath.WalkDir(p.root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && slices.Contains(SkippedDirs, entry.Name()) {
			return filepath.SkipDir
		}
		if name, relErr := filepath.Rel(p.root, path); relErr == nil && !entry.IsDir() {
			names = append(names, filepath.ToSlash(name))
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return names
}

func (p project) named(raw []string) []string {
	var names []string
	for _, name := range raw {
		if !filepath.IsAbs(name) {
			name = filepath.Join(p.root, name)
		}
		actual, err := filepath.EvalSymlinks(name)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(p.root, actual)
		info, statErr := os.Stat(actual)
		if err != nil || statErr != nil || !info.Mode().IsRegular() || strings.HasPrefix(relative, "..") {
			continue
		}
		if relative = filepath.ToSlash(relative); !isSkipped(relative, true) && !slices.Contains(names, relative) {
			names = append(names, relative)
		}
	}
	return names
}

func (p project) read(name string) (string, bool) {
	if p.staged {
		text, found := git(p.root, "show", ":./"+name)
		return strings.ToValidUTF8(text, "\uFFFD"), found
	}
	return readFile(filepath.Join(p.root, name))
}

func readFile(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	data, err := os.ReadFile(path)
	return strings.ToValidUTF8(string(data), "\uFFFD"), err == nil
}

func (p project) load(name string) (sourceFile, bool) {
	suffix := strings.ToLower(filepath.Ext(name))
	if !isSource(suffix) {
		return sourceFile{}, false
	}
	text, found := p.read(name)
	return sourceFile{path: name, suffix: suffix, text: text, isTest: IsTest(name), pieces: scan(text, suffix)}, found
}

func lineCount(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
}
