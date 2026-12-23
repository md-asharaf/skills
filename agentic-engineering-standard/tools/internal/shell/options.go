package shell

import (
	"slices"
	"strings"
)

type ShellCall struct {
	HasCode    bool
	ReadsInput bool
	Code       string
	Script     []string
}

const longestCluster = 4

var inputFiles = []string{"-", "/dev/stdin", "/dev/fd/0", "/proc/self/fd/0"}

func IsInput(name string) bool { return slices.Contains(inputFiles, name) }

func ReadShell(args []string) ShellCall {
	letters, rest := shellOptions(args)
	call := ShellCall{HasCode: strings.Contains(letters, "c"), Script: rest}
	switch {
	case call.HasCode && len(rest) > 0:
		call.Code = rest[0]
	case !call.HasCode:
		call.ReadsInput = len(rest) == 0 || strings.Contains(letters, "s") || IsInput(rest[0])
	}
	return call
}

func shellOptions(args []string) (letters string, rest []string) {
	for index := 0; index < len(args); index++ {
		switch arg := args[index]; {
		case arg == "--" || arg == "-":
			return letters, args[index+1:]
		case arg == "--rcfile" || arg == "--init-file":
			index++
		case strings.HasPrefix(arg, "--"):
		case len(arg) > 1 && (arg[0] == '-' || arg[0] == '+'):
			at := strings.IndexAny(arg, "oO")
			if at > 0 && len(arg)-at > longestCluster {
				arg = arg[:at]
			} else if at > 0 {
				index++
			}
			if arg[0] == '-' {
				letters += arg[1:]
			}
		default:
			return letters, args[index:]
		}
	}
	return letters, nil
}
