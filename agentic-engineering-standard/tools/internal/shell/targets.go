package shell

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	awkWrite    = regexp.MustCompile(`>\s*"([^"]+)"`)
	scriptWrite = regexp.MustCompile(`open\([^)]*['"][wa]|write_text|write_bytes|writeFile|createWriteStream` +
		`|\.(?:unlink|rmdir|rename|replace)\(['")]|os\.(?:remove|unlink|rename|replace)|shutil\.(?:copy|copy2|copyfile|move|rmtree)`)
	methodWrite = regexp.MustCompile(`(\w+)\.write\(`)
	scriptPath  = regexp.MustCompile("(?:^|['\"`\\s=:,(\\[>])([^\\s'\"`;|&<>()\\[\\]]+\\.[A-Za-z0-9]{1,6})")
	inPlace     = regexp.MustCompile(`^(?:-[a-zA-Z]*i|--in-place)`)
	everyArg    = []string{"rm", "rmdir", "unlink", "mv", "tee", "truncate", "touch", "chmod", "chown", "patch"}
	copyTools   = []string{"cp", "install", "rsync", "ln"}
	editCode    = regexp.MustCompile(`^(?:-[a-zA-Z]*[ef]|--expression|--file)$`)
	streams     = []string{"stdout", "stderr", "buffer"}
)

func (c Command) WriteTargets() []string {
	targets := slices.Clone(c.Writes)
	if len(c.Args) == 0 {
		return targets
	}
	name, args := c.Name(), c.Args[1:]
	switch {
	case slices.Contains(everyArg, name):
		targets = append(targets, Operands(args)...)
	case slices.Contains(copyTools, name):
		targets = append(targets, copyTargets(args)...)
	case (name == "sed" || name == "perl" || name == "ruby") && slices.ContainsFunc(args, inPlace.MatchString):
		targets = append(targets, editedFiles(name, args)...)
	case name == "dd":
		for _, arg := range args {
			if file, isOutput := strings.CutPrefix(arg, "of="); isOutput {
				targets = append(targets, file)
			}
		}
	case name == "sort":
		targets = append(targets, valueAfter(args, "-o"))
	case name == "curl":
		targets = append(targets, valueAfter(args, "-o"), valueAfter(args, "--output"))
	case name == "wget":
		targets = append(targets, valueAfter(args, "-O"))
	case strings.HasSuffix(name, "awk"):
		for _, found := range awkWrite.FindAllStringSubmatch(strings.Join(args, " "), -1) {
			targets = append(targets, found[1])
		}
	}
	return slices.DeleteFunc(targets, func(target string) bool { return target == "" || target == "/dev/null" })
}

func (c Command) ScriptWrites() bool {
	if scriptWrite.MatchString(c.Script) {
		return true
	}
	for _, found := range methodWrite.FindAllStringSubmatch(c.Script, -1) {
		if !slices.Contains(streams, found[1]) {
			return true
		}
	}
	return false
}

func (c Command) ScriptPaths() []string {
	if !c.ScriptWrites() {
		return nil
	}
	var paths []string
	for _, found := range scriptPath.FindAllStringSubmatch(c.Script, -1) {
		paths = append(paths, found[1])
	}
	return paths
}

func (c Command) Located(target string) []string {
	var places []string
	for _, dir := range c.Dirs {
		places = append(places, Join(dir, target))
	}
	return places
}

func editedFiles(name string, args []string) []string {
	var files []string
	hasCode := false
	for index := 0; index < len(args); index++ {
		if editCode.MatchString(args[index]) {
			hasCode = true
			index++
		} else if args[index] != "" && !strings.HasPrefix(args[index], "-") {
			files = append(files, args[index])
		}
	}
	if name == "sed" && !hasCode && len(files) > 0 {
		return files[1:]
	}
	return files
}

func copyTargets(args []string) []string {
	folder := ""
	var operands []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if long, isLong := strings.CutPrefix(arg, "--target-directory="); isLong {
			folder = long
		} else if (arg == "-t" || arg == "--target-directory") && index+1 < len(args) {
			index++
			folder = args[index]
		} else if !strings.HasPrefix(arg, "-") {
			operands = append(operands, arg)
		}
	}
	if folder == "" {
		if len(operands) < 2 {
			return operands
		}
		folder = operands[len(operands)-1]
		operands = operands[:len(operands)-1]
	}
	targets := []string{folder}
	if len(operands) == 1 && filepath.Ext(folder) != "" && !strings.HasSuffix(folder, "/") && !strings.HasPrefix(filepath.Base(folder), ".") {
		return targets
	}
	for _, source := range operands {
		targets = append(targets, strings.TrimSuffix(folder, "/")+"/"+filepath.Base(source))
	}
	return targets
}
