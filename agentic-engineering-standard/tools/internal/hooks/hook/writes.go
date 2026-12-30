package hook

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/project"
	"agent-standards/internal/shell"
)

var runsNode = regexp.MustCompile(`^(node|bun|deno|tsx)$`)

type Written struct {
	Places []string
	IsSure bool
}

func (c Call) WrittenFiles() []Written {
	if c.Action == Read {
		return nil
	}
	var written []Written
	if !c.RunsShell() {
		for _, name := range c.Paths {
			written = append(written, Written{[]string{shell.Join(c.Dir, name)}, true})
		}
		return written
	}
	commands, err := shell.Parse(c.Command, c.Dir)
	if err != nil {
		return nil
	}
	for _, command := range commands {
		for _, target := range append(command.WriteTargets(), movedByGit(command)...) {
			isSure := !strings.Contains(target, "$")
			for _, name := range shell.Names(c.Command, target) {
				written = append(written, writtenAt(command.Located(name), isSure)...)
			}
		}
		for _, name := range quotedPaths(command) {
			written = append(written, Written{command.Located(name), false})
		}
	}
	return slices.DeleteFunc(written, func(file Written) bool { return len(file.Places) == 0 })
}

func writtenAt(places []string, isSure bool) []Written {
	var written []Written
	for _, place := range places {
		if !strings.ContainsAny(place, "*?[") {
			continue
		}
		files, err := filepath.Glob(place)
		if err != nil {
			continue
		}
		for _, file := range files {
			written = append(written, Written{[]string{file}, isSure})
		}
	}
	if len(written) == 0 {
		return []Written{{places, isSure}}
	}
	return written
}

func movedByGit(command shell.Command) []string {
	paths := command.GitPaths("mv")
	if len(paths) < 2 {
		return nil
	}
	target := paths[len(paths)-1]
	moved := []string{target}
	for _, source := range paths[:len(paths)-1] {
		moved = append(moved, path.Join(target, path.Base(source)))
	}
	return moved
}

func quotedPaths(command shell.Command) []string {
	quotes := []string{"'", `"`}
	if runsNode.MatchString(command.Name()) {
		quotes = append(quotes, "`")
	}
	return slices.DeleteFunc(command.ScriptPaths(), func(path string) bool {
		isQuoted := slices.ContainsFunc(quotes, func(quote string) bool { return strings.Contains(command.Script, quote+path+quote) })
		return !isQuoted || !slices.ContainsFunc(command.Located(path), func(place string) bool { return project.Exists(filepath.Dir(place)) })
	})
}
