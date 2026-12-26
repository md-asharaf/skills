package shell

import (
	"regexp"
	"slices"
	"strings"
)

var (
	hostOptions    = []string{"-H", "--host", "--context", "--url", "--connection"}
	composeOptions = []string{"-f", "--file", "-p", "--project-name", "--profile", "--env-file", "--project-directory"}
	execOptions    = []string{"-u", "--user", "-w", "--workdir", "-e", "--env", "--index"}
	execSwitch     = regexp.MustCompile(`^(?:-[itTd]+|--interactive|--tty|--no-TTY|--detach)$`)
	harmlessValue  = regexp.MustCompile(`^(?:PGPASSWORD|PGUSER|PGOPTIONS|PGPORT|PGAPPNAME|PGTZ|REDISCLI_AUTH|LANG|LC_ALL|TZ)(?:=|$)`)
)

func containerValues(name string) []string {
	if slices.Contains(containerTools, name) {
		return hostOptions
	}
	return nil
}

func isLocalExec(name string, own []string) bool {
	if name == "docker" && len(own) > 0 && own[0] == "compose" {
		own = own[1:]
		name = "docker-compose"
	}
	if name == "docker-compose" {
		own = skipKnown(own, composeOptions)
	}
	if name == "kubectl" || len(own) == 0 || own[0] != "exec" {
		return false
	}
	rest := skipKnown(own[1:], execOptions)
	return len(rest) == 1 && !strings.HasPrefix(rest[0], "-") || len(rest) == 2 && rest[1] == "--"
}

func skipKnown(args, withValue []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		option, value, isJoined := strings.Cut(args[0], "=")
		isKnown := slices.Contains(withValue, option)
		if !isKnown && !execSwitch.MatchString(option) {
			return args
		}
		args = args[1:]
		if isKnown && !isJoined && len(args) > 0 {
			value, args = args[0], args[1:]
		}
		if (option == "-e" || option == "--env") && !harmlessValue.MatchString(value) {
			return []string{option}
		}
	}
	return args
}
