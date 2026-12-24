package examples

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	Folder = "scripts/checks/semgrep-examples"
	Rules  = "scripts/checks/semgrep.yml"
)

var heading = regexp.MustCompile(`^--- (bad|good): (\S+)\s*$`)

type example struct {
	rule, file, body string
	isBad            bool
}

func read(root string) ([]example, []string, error) {
	rules, err := os.ReadFile(filepath.Join(root, Rules))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	places, err := filepath.Glob(filepath.Join(root, Folder, "*.txt"))
	if err != nil {
		return nil, nil, err
	}
	var found []example
	var problems []string
	for _, place := range places {
		rule := strings.TrimSuffix(filepath.Base(place), ".txt")
		text, err := os.ReadFile(place)
		if err != nil {
			return nil, nil, err
		}
		if !regexp.MustCompile(`(?m)\bid:\s*["']?` + regexp.QuoteMeta(rule) + `["']?\s*$`).Match(rules) {
			problems = append(problems, rule+".txt belongs to no rule in "+Rules+"; remove it with the rule")
			continue
		}
		examples, isWhole := split(rule, string(text))
		if !isWhole {
			problems = append(problems, rule+".txt starts without `--- bad: <file>` or `--- good: <file>`")
		}
		problems = append(problems, incomplete(rule, examples)...)
		found = append(found, examples...)
	}
	return found, append(problems, misplaced(found)...), nil
}

func split(rule, text string) ([]example, bool) {
	var found []example
	isWhole := true
	for line := range strings.Lines(text) {
		if match := heading.FindStringSubmatch(strings.TrimRight(line, "\r\n")); match != nil {
			found = append(found, example{rule: rule, file: filepath.Clean(match[2]), isBad: match[1] == "bad"})
		} else if len(found) > 0 {
			found[len(found)-1].body += line
		} else if strings.TrimSpace(line) != "" {
			isWhole = false
		}
	}
	return found, isWhole
}

func incomplete(rule string, found []example) []string {
	var problems []string
	for _, kind := range []string{"bad", "good"} {
		if !slices.ContainsFunc(found, func(item example) bool {
			return item.isBad == (kind == "bad") && strings.TrimSpace(item.body) != ""
		}) {
			problems = append(problems, rule+".txt has no "+kind+" example")
		}
	}
	return problems
}

func misplaced(found []example) []string {
	var problems []string
	used := map[string]bool{}
	for _, item := range found {
		if !filepath.IsLocal(item.file) {
			problems = append(problems, item.rule+": "+item.file+" leaves the project")
		}
		if used[item.file] {
			problems = append(problems, item.rule+": "+item.file+" is used twice; give each example its own file name")
		}
		used[item.file] = true
	}
	return problems
}

func Run(args []string, out io.Writer) (int, error) {
	root, err := filepath.Abs(strings.Join(args, " "))
	if err != nil {
		return 2, err
	}
	found, problems, err := read(root)
	if err != nil {
		return 2, err
	}
	if len(problems) == 0 && len(found) > 0 {
		if problems, err = try(root, found); err != nil {
			return 2, err
		}
	}
	for _, problem := range problems {
		if _, err := fmt.Fprintln(out, Folder+": "+problem); err != nil {
			return 2, err
		}
	}
	rules := map[string]bool{}
	for _, item := range found {
		rules[item.rule] = true
	}
	_, err = fmt.Fprintf(out, "semgrep examples: %d rule(s) checked, %d problem(s)\n", len(rules), len(problems))
	return min(1, len(problems)), err
}

func try(root string, found []example) (problems []string, err error) {
	folder, err := os.MkdirTemp("", "semgrep-examples-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	for _, item := range found {
		place := filepath.Join(folder, item.file)
		if err := os.MkdirAll(filepath.Dir(place), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(place, []byte(item.body), 0o644); err != nil {
			return nil, err
		}
	}
	caught, err := scan(folder, filepath.Join(root, Rules))
	if err != nil {
		return nil, err
	}
	for _, item := range found {
		isCaught := slices.ContainsFunc(caught[item.file], func(check string) bool {
			return check == item.rule || strings.HasSuffix(check, "."+item.rule)
		})
		if item.isBad && !isCaught {
			problems = append(problems, item.rule+" does not catch its bad example "+item.file)
		}
		if !item.isBad && isCaught {
			problems = append(problems, item.rule+" refuses its good example "+item.file)
		}
	}
	return problems, nil
}

func scan(folder, rules string) (map[string][]string, error) {
	command := exec.Command("semgrep", "scan", "--metrics=off", "--disable-version-check", "--no-git-ignore", "--jobs", "2", "--json", "--quiet", "--config", rules, ".")
	command.Dir = folder
	answer, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("semgrep could not run %s: %w %s", Rules, err, answer)
	}
	var report struct {
		Results []struct {
			Path  string `json:"path"`
			Check string `json:"check_id"`
		} `json:"results"`
	}
	if err := json.Unmarshal(answer, &report); err != nil {
		return nil, err
	}
	caught := map[string][]string{}
	for _, item := range report.Results {
		name := filepath.Clean(item.Path)
		caught[name] = append(caught[name], item.Check)
	}
	return caught, nil
}
