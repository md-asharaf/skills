package rules

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const (
	taskLines  = 40
	agentBytes = 12000
)

var warningRules = []string{"fn-length"}

var defaults = limits{lines: 80, nesting: 4, params: 5, fileLines: 800}

type options struct {
	root                                                           string
	files                                                          []string
	allow                                                          string
	staged, untracked, skipCode, skipQuality, record, requireTests bool
}

func parse(args []string) (options, error) {
	var chosen options
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.BoolVar(&chosen.staged, "staged", false, "check only staged files")
	flags.BoolVar(&chosen.untracked, "include-untracked", false, "also check untracked files that git does not ignore")
	flags.BoolVar(&chosen.skipCode, "skip-code", false, "skip code checks")
	flags.BoolVar(&chosen.skipQuality, "skip-quality", false, "skip size and nesting limits")
	flags.BoolVar(&chosen.record, "record-known", false, "record existing code problems, so that only new ones are reported")
	flags.BoolVar(&chosen.requireTests, "require-tests", false, "fail when source files change without tests")
	flags.StringVar(&chosen.allow, "allow", "scripts/checks/rules-allow.txt", "file with lines of '<glob> [rule]'")
	flags.Func("file", "check only this file (repeatable)", func(name string) error {
		chosen.files = append(chosen.files, name)
		return nil
	})
	var places []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return chosen, err
		}
		if args = flags.Args(); len(args) > 0 {
			places, args = append(places, args[0]), args[1:]
		}
	}
	if len(places) > 1 {
		return chosen, fmt.Errorf("name one project folder, got %s", strings.Join(places, ", "))
	}
	chosen.root = strings.Join(append(places, "."), "\x00")
	chosen.root, _, _ = strings.Cut(chosen.root, "\x00")
	return chosen, nil
}

func Run(args []string, out io.Writer) (int, error) {
	chosen, err := parse(args)
	if err != nil {
		return 2, err
	}
	full, err := filepath.Abs(chosen.root)
	if err == nil {
		full, err = filepath.EvalSymlinks(full)
	}
	if err != nil {
		return 2, err
	}
	p := project{root: full, staged: chosen.staged}
	allow := p.allowances(chosen.allow)
	names := p.named(chosen.files)
	task, docs, agents := MemoryScope(names)
	if chosen.files == nil {
		names = p.files(chosen.untracked)
		task, docs, agents = true, true, true
	}
	var problems []string
	if !chosen.skipCode {
		problems = p.checkCode(names, allow, chosen)
	}
	problems, warnings := splitWarnings(problems)
	if chosen.record {
		recorded, files, err := p.recordKnown(problems)
		if err != nil {
			return 2, err
		}
		_, err = fmt.Fprintf(out, "recorded %d existing problem(s) in %d file(s)\n", recorded, files)
		return 0, err
	}
	problems = p.dropKnown(problems)
	if chosen.requireTests {
		problems = append(problems, p.untestedChange(names, allow)...)
	}
	if agents {
		problems = append(problems, checkAgentFiles(full, agentBytes, allow)...)
	}
	if task {
		problems = append(problems, checkTask(full, taskLines)...)
	}
	if docs {
		problems = append(problems, checkDocs(full, allow)...)
	}
	return report(out, problems, warnings)
}

func splitWarnings(found []string) (problems, warnings []string) {
	for _, item := range found {
		if parts := problemLine.FindStringSubmatch(item); parts != nil && slices.Contains(warningRules, parts[2]) {
			warnings = append(warnings, "warning: "+item)
		} else {
			problems = append(problems, item)
		}
	}
	return problems, warnings
}

func report(out io.Writer, problems, warnings []string) (int, error) {
	for _, problem := range slices.Concat(warnings, problems) {
		if _, err := fmt.Fprintln(out, problem); err != nil {
			return 2, err
		}
	}
	_, err := fmt.Fprintf(out, "check-rules: %d problem(s), %d warning(s)\n", len(problems), len(warnings))
	return min(1, len(problems)), err
}

func Files(root string, names []string) []string {
	p := project{root: root}
	allow := p.allowances("scripts/checks/rules-allow.txt")
	names = p.named(names)
	task, docs, agents := MemoryScope(names)
	problems, _ := splitWarnings(p.checkCode(names, allow, options{files: names}))
	problems = p.dropKnown(problems)
	if agents {
		problems = append(problems, checkAgentFiles(root, agentBytes, allow)...)
	}
	if task {
		problems = append(problems, checkTask(root, taskLines)...)
	}
	if docs {
		problems = append(problems, checkDocs(root, allow)...)
	}
	return problems
}

func inParallel[T any](count int, work func(index int) T) []T {
	results := make([]T, count)
	slots := make(chan bool, max(2, runtime.NumCPU()/2))
	failures := make(chan error, count)
	var group sync.WaitGroup
	for index := range count {
		slots <- true
		group.Go(func() {
			defer func() {
				if cause := recover(); cause != nil {
					failures <- fmt.Errorf("item %d: %v", index, cause)
				}
				<-slots
			}()
			results[index] = work(index)
		})
	}
	group.Wait()
	select {
	case failure := <-failures:
		panic(failure)
	default:
		return results
	}
}

func (p project) loadAll(names []string) []sourceFile {
	loaded := inParallel(len(names), func(index int) sourceFile {
		file, found := p.load(names[index])
		if !found {
			return sourceFile{}
		}
		return file
	})
	return slices.DeleteFunc(loaded, func(file sourceFile) bool { return file.path == "" })
}

func (p project) checkCode(names []string, allow allowances, chosen options) []string {
	files := p.loadAll(names)
	results := inParallel(len(files), func(index int) []string { return checkFile(files[index], allow, chosen.skipQuality) })
	problems := slices.Concat(results...)
	if chosen.skipQuality || chosen.files != nil {
		return problems
	}
	compared := files
	if p.staged {
		onDisk := project{root: p.root}
		others := slices.DeleteFunc(onDisk.tracked(false), func(name string) bool { return slices.Contains(names, name) })
		compared = append(slices.Clone(files), onDisk.loadAll(others)...)
	}
	slices.SortFunc(compared, func(first, second sourceFile) int { return strings.Compare(first.path, second.path) })
	return append(problems, checkDuplicates(compared, names, p.staged, allow)...)
}

func checkFile(file sourceFile, allow allowances, skipQuality bool) []string {
	problems := checkPieces(file, allow)
	if isMisplacedTest(file) && !allow.covers(file.path, "test-path") {
		problems = append(problems, file.path+":1 test-path: tests live under tests/, never inside src/ (process-tdd-decisions.md)")
	}
	if file.isTest {
		return append(problems, checkTests(file, allow)...)
	}
	if skipQuality {
		return problems
	}
	return append(problems, checkQuality(file, allow, defaults)...)
}
