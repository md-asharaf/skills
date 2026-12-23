package guard

import (
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

const newDependency = "Adds a dependency; new dependencies need the user's approval."

type installer struct {
	verbs      []string
	valueFlags []string
}

var (
	nodeFlags  = []string{"-C", "--dir", "--cwd", "--prefix", "--filter", "-F", "--registry", "--workspace", "--cache", "--loglevel", "--omit", "--include", "--store-dir"}
	pipFlags   = []string{"-r", "--requirement", "-c", "--constraint", "-i", "--index-url", "--extra-index-url", "-t", "--target", "--python", "-f", "--find-links"}
	nodeVerbs  = []string{"add", "install", "i"}
	installers = map[string]installer{
		"npm": {nodeVerbs, append([]string{"-w"}, nodeFlags...)}, "pnpm": {nodeVerbs, nodeFlags}, "yarn": {nodeVerbs, nodeFlags}, "bun": {nodeVerbs, nodeFlags},
		"pip": {[]string{"install"}, pipFlags}, "pip3": {[]string{"install"}, pipFlags}, "uv": {[]string{"add", "install"}, pipFlags},
		"poetry": {[]string{"add"}, nil}, "pipenv": {[]string{"install"}, pipFlags}, "go": {[]string{"get"}, nil},
		"cargo": {[]string{"add", "install"}, []string{"--path", "--root"}}, "composer": {[]string{"require"}, nil},
		"bundle": {[]string{"add"}, nil}, "gem": {[]string{"install"}, nil},
	}
)

func addsDependency(c shell.Command) string {
	name := c.Name()
	args := c.Args[min(1, len(c.Args)):]
	if name == "dotnet" || name == "flutter" || name == "dart" {
		words := shell.Operands(args)
		added := slices.Index(words, "add")
		if added >= 0 && ((name == "dotnet" && slices.Contains(words, "package")) || (name != "dotnet" && words[0] == "pub")) {
			return newDependency
		}
		return ""
	}
	tool, known := installers[name]
	if !known {
		return ""
	}
	words, editable := installWords(args, tool.valueFlags)
	switch {
	case name == "yarn" && len(words) > 2 && words[0] == "workspace":
		words = words[2:]
	case name == "uv" && len(words) > 1 && words[0] == "pip":
		words = words[1:]
	}
	if len(words) == 0 || !slices.Contains(tool.verbs, words[0]) {
		return ""
	}
	if slices.ContainsFunc(append(words[1:], editable...), func(word string) bool { return !isLocal(word) }) {
		return newDependency
	}
	return ""
}

func installWords(args, valueFlags []string) (words, editable []string) {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		hasNext := index+1 < len(args)
		switch {
		case (arg == "-e" || arg == "--editable") && hasNext:
			index++
			editable = append(editable, args[index])
		case slices.Contains(valueFlags, arg) && hasNext:
			index++
		case arg != "" && !strings.HasPrefix(arg, "-"):
			words = append(words, arg)
		}
	}
	return words, editable
}

func isLocal(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/")
}
