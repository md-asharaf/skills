package changes

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

type values map[string]json.RawMessage

var dependencyGroups = []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"}

func packageChanges(before, after string) (string, bool) {
	var old, current values
	if json.Unmarshal([]byte(before), &old) != nil || json.Unmarshal([]byte(after), &current) != nil || old == nil || current == nil {
		return "", false
	}
	oldPackages, packages := old.entries(dependencyGroups...), current.entries(dependencyGroups...)
	groups := []struct {
		word  string
		names []string
	}{
		{"added", without(packages, oldPackages)},
		{"removed", without(oldPackages, packages)},
		{"updated", slices.DeleteFunc(differing(oldPackages, packages), func(name string) bool { return oldPackages[name] == nil || packages[name] == nil })},
		{"changed script", differing(old.entries("scripts"), current.entries("scripts"))},
		{"changed", slices.DeleteFunc(differing(old, current), func(name string) bool { return name == "scripts" || slices.Contains(dependencyGroups, name) })},
	}
	var parts []string
	for _, group := range groups {
		if len(group.names) > 0 {
			parts = append(parts, group.word+" "+strings.Join(group.names, ", "))
		}
	}
	return strings.Join(parts, "; "), true
}

func (v values) entries(groups ...string) values {
	all := values{}
	for _, group := range groups {
		var found values
		if json.Unmarshal(v[group], &found) == nil {
			maps.Copy(all, found)
		}
	}
	return all
}

func without(first, second values) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(first)) {
		if second[name] == nil {
			names = append(names, name)
		}
	}
	return names
}

func differing(old, current values) []string {
	all := maps.Clone(old)
	maps.Copy(all, current)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(all)), func(name string) bool { return bytes.Equal(compact(old[name]), compact(current[name])) })
}

func compact(value json.RawMessage) []byte {
	var short bytes.Buffer
	if value == nil || json.Compact(&short, value) != nil {
		return nil
	}
	return short.Bytes()
}
