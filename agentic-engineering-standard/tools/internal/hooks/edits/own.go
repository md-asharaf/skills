package edits

import (
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/shell"
)

func ownFiles(call hook.Call, root string, names []string) []string {
	transcripts := call.Payload.Transcripts()
	if len(transcripts) == 0 {
		return names
	}
	var own ownership
	for _, transcript := range append(transcripts, call.Payload.SubagentTranscripts()...) {
		err := hook.EachEntry(transcript, func(entry hook.Entry, _ int) {
			for _, use := range entry.Calls() {
				own.add(use)
			}
		})
		if err != nil {
			return names
		}
	}
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !own.has(filepath.Join(root, name)) })
}

type ownership struct {
	written []string
	staged  []string
}

func (o *ownership) add(use hook.Call) {
	for _, file := range use.WrittenFiles() {
		for _, place := range file.Places {
			o.written = append(o.written, actualPlace(place))
		}
	}
	if use.RunsShell() && strings.Contains(use.Command, "git") {
		o.staged = append(o.staged, stagedPlaces(use)...)
	}
}

func (o *ownership) has(place string) bool {
	return slices.Contains(o.written, place) || slices.ContainsFunc(o.staged, func(given string) bool { return place == given || strings.HasPrefix(place, given+"/") })
}

func stagedPlaces(use hook.Call) []string {
	commands, err := shell.Parse(use.Command, use.Dir)
	if err != nil {
		return nil
	}
	var places []string
	for _, command := range commands {
		for _, name := range command.GitPaths("add") {
			for _, place := range command.Located(name) {
				places = append(places, actualPlace(place))
			}
		}
	}
	return places
}

func actualPlace(place string) string {
	if actual, err := filepath.EvalSymlinks(place); err == nil {
		return actual
	}
	return place
}
