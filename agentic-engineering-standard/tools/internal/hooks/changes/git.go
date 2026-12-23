package changes

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const gitTimeout = 3 * time.Second

func git(root string, args ...string) (string, bool) {
	return gitWith(root, nil, args...)
}

func gitWith(root string, settings map[string]string, args ...string) (string, bool) {
	limit, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	command := exec.CommandContext(limit, "git", args...)
	command.Dir = root
	all := map[string]string{"core.quotePath": "false", "core.fsmonitor": "false"}
	for name, value := range settings {
		all[name] = value
	}
	command.Env = append(os.Environ(), fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(all)))
	index := 0
	for name, value := range all {
		command.Env = append(command.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", index, name), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", index, value))
		index++
	}
	answer, err := command.Output()
	return string(answer), err == nil
}

func compare(root string, args ...string) (string, bool) {
	filters, _ := git(root, "config", "--name-only", "--get-regexp", `^filter\..*\.(clean|process|required)$`)
	settings := map[string]string{}
	for name := range strings.FieldsSeq(filters) {
		settings[name] = ""
		if strings.HasSuffix(name, ".required") {
			settings[name] = "false"
		}
	}
	return gitWith(root, settings, append([]string{"diff", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all"}, args...)...)
}

func lastSharedCommit(root string) string {
	if shared, found := git(root, "merge-base", "HEAD", "@{upstream}"); found && shared != "" {
		return strings.TrimSpace(shared)
	}
	head, _ := git(root, "rev-parse", "HEAD")
	newest := strings.TrimSpace(head)
	first := newest
	if remotes, _ := git(root, "remote"); remotes != "" {
		commits, answered := git(root, "rev-list", "--topo-order", "HEAD", "--not", "--remotes")
		if !answered {
			return ""
		}
		own := strings.Fields(commits)
		if len(own) == 0 {
			return newest
		}
		first = own[len(own)-1]
	}
	parent, found := git(root, "rev-parse", "--verify", "--quiet", first+"~1")
	if !found {
		parent, _ = git(root, "hash-object", "-t", "tree", os.DevNull)
	}
	return strings.TrimSpace(parent)
}
