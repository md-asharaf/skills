package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

const (
	maxDepth   = 8
	maxFolders = 64
	maxValue   = 4096
	maxRead    = 2000
)

type Command struct {
	Args        []string
	Assignments []string
	Writes      []string
	Script      string
	Upstream    []string
	Sources     []string
	Dirs        []string
	ViaXargs    bool
	Unread      string
	Unsure      bool
	InContainer bool
	MayLeave    bool
}

func (c Command) Name() string {
	if len(c.Args) == 0 {
		return ""
	}
	return filepath.Base(c.Args[0])
}

type input struct {
	names []string
	text  string
}

type walker struct {
	source    string
	start     string
	piped     string
	depth     int
	variables variables
	outer     Command
	sawUnsure bool
	changing  map[string]bool
	commands  *[]Command
}

func Parse(source, dir string) ([]Command, error) {
	commands := []Command{}
	w := walker{source: source, start: dir, variables: variables{}, commands: &commands}
	err := w.run([]string{dir})
	return commands, err
}

func (w *walker) run(dirs []string) error {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(w.source), "")
	if err != nil {
		file, err = syntax.NewParser(syntax.Variant(syntax.LangZsh)).Parse(strings.NewReader(w.source), "")
	}
	if err != nil {
		return err
	}
	w.changing = changedNames(file, w.changing)
	w.statements(file.Stmts, dirs, input{text: w.piped})
	return nil
}

func (w *walker) nested(source string, outer Command, piped string) {
	dirs := outer.Dirs
	if source == "" {
		return
	}
	if w.depth >= maxDepth {
		w.record(Command{Unread: source, Dirs: dirs})
		return
	}
	child := *w
	sharesShell := outer.Name() == "eval" || outer.Name() == "trap"
	child.variables = w.variables.copied()
	if !sharesShell {
		child.markAll()
	}
	for _, item := range outer.Assignments {
		name, value, _ := strings.Cut(item, "=")
		child.variables[name] = variable{value, outer.Unsure}
	}
	child.source = source
	child.piped = piped
	child.depth++
	child.outer = Command{
		Assignments: slices.Concat(w.outer.Assignments, outer.Assignments), Unsure: w.outer.Unsure || outer.Unsure,
		InContainer: w.outer.InContainer || outer.InContainer, MayLeave: w.outer.MayLeave || outer.MayLeave,
	}
	if child.run(dirs) != nil {
		w.record(Command{Unread: source, Dirs: dirs})
	}
	if outer.Name() == "eval" {
		w.variables = child.variables
	}
}

func (w *walker) record(c Command) {
	c.Assignments = slices.Concat(w.outer.Assignments, c.Assignments)
	c.Unsure = c.Unsure || w.outer.Unsure
	c.InContainer, c.MayLeave = c.InContainer || w.outer.InContainer, c.MayLeave || w.outer.MayLeave
	*w.commands = append(*w.commands, c)
}

func (w *walker) statements(list []*syntax.Stmt, dirs []string, in input) []string {
	for _, stmt := range list {
		dirs = w.statement(stmt, dirs, in)
	}
	return dirs
}

func (w *walker) statement(stmt *syntax.Stmt, dirs []string, in input) []string {
	if len(*w.commands) >= maxRead {
		if len(*w.commands) == maxRead {
			w.record(Command{Unread: w.source, Dirs: dirs})
		}
		return dirs
	}
	writes, body := w.redirects(stmt.Redirs, dirs)
	if body != "" {
		in.text = body
	}
	if stmt.Background || stmt.Coprocess {
		defer w.markChanged(w.variables.copied())
	}
	var after []string
	if call, ok := stmt.Cmd.(*syntax.CallExpr); ok {
		after = w.call(call, writes, dirs, in)
	} else {
		if len(writes) > 0 {
			w.record(Command{Writes: writes, Dirs: dirs})
		}
		after = w.compound(stmt.Cmd, dirs, in)
	}
	if stmt.Background || stmt.Coprocess {
		return dirs
	}
	return after
}

func (w *walker) compound(command syntax.Command, dirs []string, in input) []string {
	switch command.(type) {
	case *syntax.WhileClause, *syntax.ForClause, *syntax.Subshell, *syntax.IfClause, *syntax.CaseClause, *syntax.FuncDecl:
	default:
		return w.parts(command, dirs, in)
	}
	defer w.markChanged(w.variables.copied())
	return w.parts(command, dirs, in)
}

func (w *walker) parts(command syntax.Command, dirs []string, in input) []string {
	switch found := command.(type) {
	case *syntax.BinaryCmd:
		return w.binary(found, dirs, in)
	case *syntax.Subshell:
		w.statements(found.Stmts, dirs, in)
	case *syntax.Block:
		return w.statements(found.Stmts, dirs, in)
	case *syntax.IfClause:
		return w.branches(found, dirs, in)
	case *syntax.WhileClause:
		inside := w.statements(found.Cond, dirs, in)
		return union(dirs, w.statements(found.Do, inside, in))
	case *syntax.ForClause:
		w.substitutions(found.Loop, dirs)
		return union(dirs, w.statements(found.Do, dirs, in))
	case *syntax.CaseClause:
		w.substitutions(found.Word, dirs)
		after := dirs
		for _, item := range found.Items {
			after = union(after, w.statements(item.Stmts, dirs, in))
		}
		return after
	case *syntax.TimeClause:
		if found.Stmt != nil {
			return w.statement(found.Stmt, dirs, in)
		}
	case *syntax.FuncDecl:
		w.statement(found.Body, dirs, in)
	case *syntax.DeclClause:
		w.declare(found, dirs)
	case nil:
	default:
		w.substitutions(found, dirs)
	}
	return dirs
}

func (w *walker) branches(clause *syntax.IfClause, dirs []string, in input) []string {
	inside := w.statements(clause.Cond, dirs, in)
	after := union(inside, w.statements(clause.Then, inside, in))
	if clause.Else != nil {
		after = union(after, w.branches(clause.Else, inside, in))
	}
	return after
}

func (w *walker) binary(command *syntax.BinaryCmd, dirs []string, in input) []string {
	if command.Op == syntax.AndStmt || command.Op == syntax.OrStmt {
		steps := chain(command)
		after := w.statement(steps[0], dirs, in)
		before := w.variables.copied()
		isCertain := command.Op == syntax.AndStmt && changesFolder(steps[0])
		for _, step := range steps[1:] {
			after = union(after, w.statement(step, after, in))
			if isCertain && onlyAssigns(step) {
				before.addNew(w.variables)
			} else {
				isCertain = isCertain && changesFolder(step)
			}
		}
		w.markChanged(before)
		return after
	}
	defer w.markChanged(w.variables.copied())
	first := len(*w.commands)
	w.statement(command.X, dirs, in)
	w.statement(command.Y, dirs, input{names: append(slices.Clone(in.names), names((*w.commands)[first:])...), text: pipedText(command.X)})
	return dirs
}

func chain(command *syntax.BinaryCmd) []*syntax.Stmt {
	left, isBinary := command.X.Cmd.(*syntax.BinaryCmd)
	if isBinary && command.Op == syntax.AndStmt && left.Op == syntax.AndStmt && !command.X.Negated && len(command.X.Redirs) == 0 {
		return append(chain(left), command.Y)
	}
	return []*syntax.Stmt{command.X, command.Y}
}

func (w *walker) declare(clause *syntax.DeclClause, dirs []string) {
	declared := Command{Args: []string{clause.Variant.Value}, Dirs: dirs}
	for _, assign := range clause.Args {
		if assign.Name != nil {
			declared.Assignments = append(declared.Assignments, w.assignment(assign))
		}
		w.substitutions(assign, dirs)
	}
	w.record(declared)
}

func (w *walker) assignment(assign *syntax.Assign) string {
	name, value := assign.Name.Value, ""
	if known, isKnown := w.variables[name]; isKnown && assign.Naked {
		return name + "=" + known.value
	}
	w.sawUnsure = false
	if assign.Value != nil {
		value = w.text(assign.Value)
	}
	if assign.Append {
		value = w.variables[name].value + value
	}
	if len(value) > maxValue {
		value = "$" + name
	}
	w.variables[name] = variable{value, w.sawUnsure || assign.Append || assign.Index != nil}
	return name + "=" + value
}

func (w *walker) redirects(list []*syntax.Redirect, dirs []string) ([]string, string) {
	var writes []string
	body := ""
	for _, redirect := range list {
		if redirect.Word != nil {
			w.substitutions(redirect.Word, dirs)
		}
		switch redirect.Op {
		case syntax.RdrOut, syntax.AppOut, syntax.RdrInOut, syntax.RdrClob, syntax.RdrAll, syntax.AppAll:
			if target := w.text(redirect.Word); target != "/dev/null" {
				writes = append(writes, target)
			}
		case syntax.Hdoc, syntax.DashHdoc:
			if redirect.Hdoc != nil {
				w.substitutions(redirect.Hdoc, dirs)
				body = w.text(redirect.Hdoc)
			}
		case syntax.WordHdoc:
			body = w.text(redirect.Word)
		}
	}
	return writes, body
}

func (w *walker) call(call *syntax.CallExpr, writes, dirs []string, in input) []string {
	made := Command{Writes: writes, Upstream: in.names, Dirs: dirs}
	first := len(*w.commands)
	saved := w.variables
	if len(call.Args) > 0 {
		w.variables = saved.copied()
	}
	for _, assign := range call.Assigns {
		w.substitutions(assign, dirs)
		made.Assignments = append(made.Assignments, w.assignment(assign))
	}
	w.variables = restoreAfterCall(saved, w.variables, len(call.Args) > 0)
	for _, word := range call.Args {
		w.substitutions(word, dirs)
		w.sawUnsure = false
		value := w.text(word)
		made.Unsure = made.Unsure || w.sawUnsure
		if value != "" || isQuoted(word) {
			made.Args = append(made.Args, value)
		}
	}
	made.Sources = names((*w.commands)[first:])
	w.expand(made, in.text)
	return w.changeDir(made, dirs)
}

func restoreAfterCall(before, after variables, hasCommand bool) variables {
	if hasCommand {
		return before
	}
	return after
}

func (w *walker) substitutions(node syntax.Node, dirs []string) {
	defer w.markChanged(w.variables.copied())
	syntax.Walk(node, func(child syntax.Node) bool {
		switch found := child.(type) {
		case *syntax.CmdSubst:
			w.statements(found.Stmts, dirs, input{})
			return false
		case *syntax.ProcSubst:
			w.statements(found.Stmts, dirs, input{})
			return false
		}
		return true
	})
}

func (w *walker) changeDir(c Command, dirs []string) []string {
	switch c.Name() {
	case "popd":
		return []string{w.start}
	case "cd", "pushd":
	default:
		return dirs
	}
	operands := Operands(c.Args[1:])
	target, _ := os.UserHomeDir()
	if len(operands) > 0 {
		target = operands[0]
	}
	if slices.Contains(c.Args[1:], "-") || strings.ContainsAny(target, "$`") {
		return []string{w.start}
	}
	var after []string
	for _, dir := range dirs {
		moved := Join(dir, target)
		if info, err := os.Stat(moved); len(dirs) < maxFolders && (err != nil || !info.IsDir()) {
			after = append(after, dir)
		}
		after = append(after, moved)
	}
	if c.Unsure {
		after = append(after, w.start)
	}
	return union(after, nil)
}

func Join(dir, target string) string {
	if target == "~" || strings.HasPrefix(target, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			target = home + target[1:]
		}
	}
	if filepath.IsAbs(target) || strings.HasPrefix(target, "$") {
		return filepath.Clean(target)
	}
	return filepath.Join(dir, target)
}

func Operands(args []string) []string {
	var found []string
	for _, arg := range args {
		if arg != "" && !strings.HasPrefix(arg, "-") {
			found = append(found, arg)
		}
	}
	return found
}

func names(commands []Command) []string {
	var found []string
	for _, command := range commands {
		if name := command.Name(); name != "" {
			found = append(found, name)
		}
	}
	return found
}

func union(first, second []string) []string {
	var all []string
	for _, item := range append(slices.Clone(first), second...) {
		if !slices.Contains(all, item) {
			all = append(all, item)
		}
	}
	return all
}
