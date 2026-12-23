package shell

import (
	"maps"
	"os"
	"slices"

	"mvdan.cc/sh/v3/syntax"
)

type variable struct {
	value    string
	isUnsure bool
}

type variables map[string]variable

var replacers = []string{"read", "unset", "mapfile", "readarray", "getopts", "printf"}

func (v variables) copied() variables {
	made := make(variables, len(v))
	for name, item := range v {
		made[name] = item
	}
	return made
}

func (v variables) addNew(from variables) {
	for name, item := range from {
		_, isOutside := os.LookupEnv(name)
		if _, known := v[name]; !known && !isOutside && name != "PWD" && name != "HOME" {
			v[name] = item
		}
	}
}

func changesFolder(stmt *syntax.Stmt) bool {
	call, isCall := stmt.Cmd.(*syntax.CallExpr)
	return isCall && len(call.Args) > 0 && call.Args[0].Lit() == "cd"
}

func onlyAssigns(stmt *syntax.Stmt) bool {
	call, isCall := stmt.Cmd.(*syntax.CallExpr)
	return isCall && len(call.Args) == 0
}

func (w *walker) markUnsure(name string) {
	w.variables[name] = variable{w.variables[name].value, true}
}

func (w *walker) markChanged(before variables) {
	for name, item := range w.variables {
		if before[name] != item {
			w.markUnsure(name)
		}
	}
}

func (w *walker) markAll() {
	for name := range w.variables {
		w.markUnsure(name)
	}
}

func changedNames(file *syntax.File, outer map[string]bool) map[string]bool {
	changed, count := maps.Clone(outer), map[string]int{}
	if changed == nil {
		changed = map[string]bool{}
	}
	syntax.Walk(file, func(node syntax.Node) bool {
		switch found := node.(type) {
		case *syntax.Assign:
			if found.Name != nil && !found.Naked {
				count[found.Name.Value]++
			}
		case *syntax.WordIter:
			count[found.Name.Value]++
		case *syntax.CallExpr:
			if words := literals(found.Args); slices.ContainsFunc(words, func(word string) bool { return slices.Contains(replacers, word) }) {
				for _, word := range words {
					changed[word] = true
				}
			}
		}
		return true
	})
	for name, times := range count {
		changed[name] = changed[name] || times > 1
	}
	return changed
}

func literals(words []*syntax.Word) []string {
	var found []string
	for _, word := range words {
		if text := word.Lit(); text != "" {
			found = append(found, text)
		}
	}
	return found
}
