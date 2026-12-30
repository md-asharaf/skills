package shell

import (
	"slices"
	"strings"
)

var gitValueFlags = []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env", "--super-prefix"}

func (c Command) Git() (global []string, verb string, args []string) {
	if c.Name() != "git" {
		return nil, "", nil
	}
	args = c.Args[1:]
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		taken := 1
		if slices.Contains(gitValueFlags, args[0]) && len(args) > 1 {
			taken = 2
		}
		global = append(global, args[:taken]...)
		args = args[taken:]
	}
	if len(args) == 0 {
		return global, "", nil
	}
	return global, args[0], args[1:]
}

func (c Command) GitPaths(verb string) []string {
	global, found, args := c.Git()
	if found != verb {
		return nil
	}
	folder := "."
	for index := 0; index+1 < len(global); index++ {
		if global[index] == "-C" {
			folder = Join(folder, global[index+1])
		}
	}
	var paths []string
	for _, name := range Operands(args) {
		paths = append(paths, Join(folder, name))
	}
	if len(paths) == 0 {
		return []string{folder}
	}
	return paths
}
