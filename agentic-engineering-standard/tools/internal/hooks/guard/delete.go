package guard

import (
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

const deletes = "Deletes files recursively."

var scratchFolders = []string{"/tmp/", "/var/tmp/", "/private/tmp/"}

func deletesFolders(c shell.Command) string {
	isScratchOnly := func(targets []string) bool { return !c.Unsure && !c.ViaXargs && allScratch(c, targets) }
	switch c.Name() {
	case "rm":
		recursive := slices.Contains(c.Args, "--recursive") || hasLetter(c.Args[1:], "r") || hasLetter(c.Args[1:], "R")
		if recursive && !isScratchOnly(operands(c)) {
			return deletes
		}
	case "find":
		starts := c.Args[1:]
		if at := slices.IndexFunc(starts, func(arg string) bool { return strings.HasPrefix(arg, "-") }); at >= 0 {
			starts = starts[:at]
		}
		if findDeletes(c.Args) && !isScratchOnly(starts) {
			return deletes
		}
	}
	return ""
}

func findDeletes(args []string) bool {
	for index, arg := range args {
		runs := (arg == "-exec" || arg == "-execdir") && index+1 < len(args)
		if arg == "-delete" || (runs && filepath.Base(args[index+1]) == "rm") {
			return true
		}
	}
	return false
}

func allScratch(c shell.Command, targets []string) bool {
	for _, target := range targets {
		if slices.ContainsFunc(c.Located(target), func(path string) bool { return !isScratch(path) || !isScratch(resolved(path)) }) {
			return false
		}
	}
	return len(targets) > 0
}

func isScratch(path string) bool {
	return slices.ContainsFunc(scratchFolders, func(folder string) bool {
		inside, found := strings.CutPrefix(path, folder)
		first, _, _ := strings.Cut(inside, "/")
		return found && first != "" && !strings.ContainsAny(first, "*?[{$`")
	})
}
