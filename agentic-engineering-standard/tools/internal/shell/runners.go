package shell

import (
	"slices"
	"strings"
)

var runnerVerbs = map[string][]string{
	"pnpm": {"exec", "dlx"}, "npm": {"exec", "x"}, "yarn": {"exec", "dlx"}, "bun": {"x"},
	"poetry": {"run"}, "uv": {"run"}, "pipenv": {"run"}, "bundle": {"exec"},
	"docker": {"exec", "run"}, "podman": {"exec", "run"}, "docker-compose": {"exec", "run"}, "kubectl": {"exec"},
}

var directRunners = []string{"npx", "bunx", "pnpx", "uvx"}

var containerTools = []string{"docker", "podman", "docker-compose", "kubectl"}

var optionsWithValue = []string{
	"--filter", "-F", "-C", "--dir", "--cwd", "--prefix", "--registry", "--workspace", "--loglevel", "--omit", "--include", "--cache",
	"-p", "--package", "-u", "--user", "-e", "--env", "--env-file", "-w", "--workdir", "-v", "--volume", "-n", "--namespace",
	"-c", "--container", "-f", "--file", "--project-name", "--profile", "--name", "--network", "--with", "--entrypoint",
}

func SkipOptions(args []string, withValue []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		flag := args[0]
		args = args[1:]
		if flag == "--" {
			return args
		}
		if slices.Contains(withValue, flag) && len(args) > 0 {
			args = args[1:]
		}
	}
	return args
}

func SkipValues(args []string) []string {
	var kept []string
	for index := 0; index < len(args); index++ {
		if slices.Contains(optionsWithValue, args[index]) {
			index++
		} else if !strings.HasPrefix(args[index], "-") {
			kept = append(kept, args[index])
		}
	}
	return kept
}

func runnerArguments(name string, args []string) []string {
	if slices.Contains(directRunners, name) {
		return SkipOptions(args, optionsWithValue)
	}
	verbs, isRunner := runnerVerbs[name]
	if !isRunner {
		return nil
	}
	args = SkipOptions(args, slices.Concat(optionsWithValue, containerValues(name)))
	if len(args) > 0 && args[0] == "compose" {
		args = SkipOptions(args[1:], optionsWithValue)
	}
	if len(args) > 1 && args[0] == "workspace" {
		args = args[2:]
	}
	if len(args) == 0 || !slices.Contains(verbs, args[0]) {
		return nil
	}
	args = SkipOptions(args[1:], optionsWithValue)
	if slices.Contains(containerTools, name) && len(args) > 0 {
		args = SkipOptions(args[1:], nil)
	}
	return args
}
