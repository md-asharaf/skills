package shell

import (
	"regexp"
	"slices"
	"strings"
)

var wrapperValueFlags = map[string]string{
	"sudo": "ughpCrtTUDR", "doas": "uC", "env": "uC", "nice": "n", "ionice": "cnp", "stdbuf": "ioe",
	"timeout": "sk", "xargs": "InPLdaEs", "exec": "a", "command": "", "builtin": "", "nohup": "", "setsid": "", "time": "fo", "strace": "eopsuEPXabI", "flock": "wE",
}

var wrapperLongValueFlags = []string{
	"--user", "--group", "--signal", "--kill-after", "--max-args", "--max-procs", "--unset", "--chdir", "--adjustment", "--delimiter", "--replace",
}

var (
	assignment    = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	duration      = regexp.MustCompile(`^\d[\d.]*[smhd]?$`)
	shellName     = regexp.MustCompile(`^(?:ba|z|da|k)?sh$`)
	interpreter   = regexp.MustCompile(`^(?:python[\d.]*|node|ruby|perl|php|deno|bun)$`)
	onlyDynamic   = regexp.MustCompile("^(?:`[^`]*`|\\$\\([^()]*\\))$")
	splitFlag     = regexp.MustCompile(`(?s)^(?:-[a-z0]*S|--split-string(?:=|$))(.*)$`)
	envValueFlags = []string{"-u", "-C", "--unset", "--chdir"}
	sshValueFlags = strings.Fields("-b -c -D -E -e -F -I -i -J -L -l -m -O -o -P -p -R -S -W -w -B")
	codeFlags     = []string{"-c", "-e", "-p", "-pe", "-ne", "--eval", "--print", "-r"}
)

func IsShell(name string) bool       { return shellName.MatchString(name) }
func IsInterpreter(name string) bool { return interpreter.MatchString(name) }

func givenCode(c Command) string {
	args := c.Args[min(1, len(c.Args)):]
	switch c.Name() {
	case "trap":
		if operands := Operands(args); len(operands) > 1 {
			return operands[0]
		}
	case "flock":
		return valueAfter(args, "-c")
	case "watch":
		return strings.Join(SkipOptions(args, []string{"-n", "--interval"}), " ")
	case "env":
		return splitString(args)
	}
	return ""
}

func splitString(args []string) string {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if found := splitFlag.FindStringSubmatch(arg); found != nil {
			return strings.TrimSpace(found[1] + " " + strings.Join(args[index+1:], " "))
		}
		if slices.Contains(envValueFlags, arg) {
			index++
		} else if !strings.HasPrefix(arg, "-") && !assignment.MatchString(arg) {
			return ""
		}
	}
	return ""
}

func (w *walker) remoteCommand(c Command, text string) {
	c.MayLeave = true
	rest := SkipOptions(c.Args[1:], sshValueFlags)
	if len(rest) == 1 {
		w.nested(text, c, "")
	} else if len(rest) > 1 {
		w.nested(strings.Join(rest[1:], " "), c, text)
	}
}

func unwrap(c Command, start string, inspect func(Command)) Command {
	for len(c.Args) > 0 {
		inspect(c)
		if onlyDynamic.MatchString(c.Args[0]) && len(c.Args) > 1 {
			c.Args = c.Args[1:]
			continue
		}
		name := c.Name()
		values, isWrapper := wrapperValueFlags[name]
		if !isWrapper || (name == "command" && len(c.Args) > 1 && strings.HasPrefix(c.Args[1], "-") && c.Args[1] != "-p") {
			return c
		}
		rest := c.Args[1:]
		c.ViaXargs = c.ViaXargs || name == "xargs"
		rest = c.skipWrapperFlags(rest, values, start)
		if name == "timeout" && len(rest) > 0 && duration.MatchString(rest[0]) {
			rest = rest[1:]
		}
		if name == "flock" && len(rest) > 0 {
			rest = SkipOptions(rest[1:], nil)
		}
		if len(rest) == 0 {
			return c
		}
		c.Args = rest
	}
	return c
}

func (c *Command) skipWrapperFlags(rest []string, values, start string) []string {
	for len(rest) > 0 {
		flag := rest[0]
		if assignment.MatchString(flag) {
			c.Assignments = append(slices.Clone(c.Assignments), flag)
			rest = rest[1:]
			continue
		}
		if !strings.HasPrefix(flag, "-") {
			return rest
		}
		rest = rest[1:]
		if flag == "--" {
			return rest
		}
		takesValue := slices.Contains(wrapperLongValueFlags, flag) || (len(flag) == 2 && strings.Contains(values, flag[1:]))
		if takesValue && len(rest) > 0 {
			if flag == "-C" || flag == "--chdir" {
				c.Dirs = union([]string{Join(start, rest[0])}, []string{start})
			}
			rest = rest[1:]
		}
	}
	return rest
}

func (w *walker) expand(c Command, text string) {
	c = unwrap(c, w.start, func(step Command) {
		if step.Name() == "ssh" {
			w.remoteCommand(step, text)
		} else {
			w.nested(givenCode(step), step, "")
		}
	})
	if len(c.Args) == 0 {
		w.record(c)
		return
	}
	name := c.Name()
	switch {
	case name == "eval":
		w.nested(strings.Join(c.Args[1:], " "), c, "")
	case name == "su":
		w.nested(valueAfter(c.Args, "-c"), c, "")
	case (name == "source" || name == ".") && len(c.Args) > 1:
		if IsInput(c.Args[1]) {
			w.nested(text, c, "")
		}
		w.markAll()
	case IsShell(name):
		w.shellCommand(c, text)
	case IsInterpreter(name):
		c.Script = w.interpreterCommand(c, text)
	case name == "git" && slices.Contains(c.Args, "bisect") && slices.Contains(c.Args, "run"):
		w.inner(c, c.Args[slices.Index(c.Args, "run")+1:], text)
	case name == "find":
		w.findCommand(c)
	default:
		if inner := runnerArguments(name, c.Args[1:]); len(inner) > 0 {
			w.inner(c, inner, text)
		}
	}
	w.record(c)
}

func (w *walker) inner(outer Command, args []string, text string) {
	if w.depth >= maxDepth {
		w.record(Command{Unread: strings.Join(args, " "), Dirs: outer.Dirs})
		return
	}
	w.depth++
	next := outer
	next.Args, next.Writes, next.Script, next.Sources = args, nil, "", nil
	if slices.Contains(containerTools, outer.Name()) {
		next.InContainer = true
		next.MayLeave = outer.MayLeave || !isLocalExec(outer.Name(), outer.Args[1:len(outer.Args)-len(args)])
	}
	w.expand(next, text)
	w.depth--
}

func (w *walker) shellCommand(c Command, text string) {
	switch call := ReadShell(c.Args[1:]); {
	case call.HasCode:
		w.nested(call.Code, c, "")
	case call.ReadsInput:
		w.nested(text, c, "")
	case !strings.HasPrefix(call.Script[0], "<("):
		w.inner(c, call.Script, text)
	}
}

func (w *walker) interpreterCommand(c Command, text string) string {
	for index := 1; index < len(c.Args); index++ {
		arg := c.Args[index]
		hasNext := index+1 < len(c.Args)
		if slices.Contains(codeFlags, arg) && hasNext {
			return c.Args[index+1]
		}
		if arg == "-m" && hasNext {
			w.inner(c, c.Args[index+1:], text)
			return ""
		}
		if arg == "-" {
			return text
		}
		if !strings.HasPrefix(arg, "-") {
			if inner := runnerArguments(c.Name(), c.Args[1:]); len(inner) > 0 {
				w.inner(c, inner, text)
			} else if c.Name() != "bun" && c.Name() != "deno" {
				w.inner(c, c.Args[index:], text)
			}
			return ""
		}
	}
	return text
}

func (w *walker) findCommand(c Command) {
	for index, arg := range c.Args {
		if arg != "-exec" && arg != "-execdir" && arg != "-ok" {
			continue
		}
		end := index + 1
		for end < len(c.Args) && c.Args[end] != ";" && c.Args[end] != "+" {
			end++
		}
		if end > index+1 {
			w.inner(c, c.Args[index+1:end], "")
		}
	}
}

func valueAfter(args []string, flag string) string {
	if at := slices.Index(args, flag); at >= 0 && at+1 < len(args) {
		return args[at+1]
	}
	return ""
}
