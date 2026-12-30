package detect

import (
	"regexp"
	"strings"

	"agent-standards/internal/project"
)

var (
	shellFile    = regexp.MustCompile(`(?i)\.(sh|bash|zsh)$`)
	uiFile       = regexp.MustCompile(`(?i)\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$`)
	uiFolder     = regexp.MustCompile(`(?i)(^|/)(web|frontend|ui|components?|pages?|screens?|widgets?|styles?)/`)
	dataFile     = regexp.MustCompile(`(?i)(^|/)migrations?/|\.sql$`)
	serverPart   = regexp.MustCompile(`(?i)^(api|server|functions)/`)
	serverFolder = regexp.MustCompile(`(?i)(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)/|\.sql$`)
)

func (p Parts) Sides(name string) (isServer, isUI bool) {
	if !project.IsCode(name) || shellFile.MatchString(name) {
		return false, false
	}
	if uiFile.MatchString(name) {
		return false, true
	}
	server, _ := closest(p.Servers, name)
	ui, insideUI := closest(p.UIs, name)
	switch {
	case server < 0 && ui < 0:
		return serverFolder.MatchString(name), uiFolder.MatchString(name)
	case dataFile.MatchString(name), server < 0 && serverPart.MatchString(insideUI):
		return true, false
	}
	return server >= ui, ui >= server
}

func closest(folders []string, name string) (depth int, inside string) {
	depth = -1
	for _, folder := range folders {
		rest, isInside := strings.CutPrefix(name, folder+"/")
		if folder == "." {
			rest, isInside = name, true
		}
		if length := len(strings.TrimPrefix(folder, ".")); isInside && length > depth {
			depth, inside = length, rest
		}
	}
	return depth, inside
}
