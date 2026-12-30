package shell

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

const mostNames = 1000

var (
	loop    = regexp.MustCompile(`\bfor\s+(\w+)\s+in\s+([^;\n]+)`)
	choices = regexp.MustCompile(`^(.*?)\{([^{}]*,[^{}]*)\}(.*)$`)
)

func Names(source, word string) []string {
	names := []string{word}
	values := loopValues(source)
	for _, variable := range slices.Sorted(maps.Keys(values)) {
		mark := regexp.MustCompile(`\$` + variable + `\b`)
		var next []string
		for _, name := range names {
			if !mark.MatchString(name) {
				next = append(next, name)
				continue
			}
			for _, value := range values[variable] {
				next = append(next, mark.ReplaceAllLiteralString(name, value))
			}
		}
		names = next[:min(len(next), mostNames)]
	}
	var opened []string
	for _, name := range names {
		opened = append(opened, openChoices(name)...)
	}
	slices.Sort(opened)
	return slices.Compact(opened)
}

func loopValues(source string) map[string][]string {
	values := map[string][]string{}
	for _, found := range loop.FindAllStringSubmatch(strings.ReplaceAll(source, "\\\n", " "), -1) {
		for _, value := range strings.Fields(found[2]) {
			values[found[1]] = append(values[found[1]], strings.Trim(value, `"'`))
		}
	}
	return values
}

func openChoices(name string) []string {
	found := choices.FindStringSubmatch(name)
	if found == nil {
		return []string{name}
	}
	var names []string
	for choice := range strings.SplitSeq(found[2], ",") {
		names = append(names, openChoices(found[1]+choice+found[3])...)
	}
	return names
}
