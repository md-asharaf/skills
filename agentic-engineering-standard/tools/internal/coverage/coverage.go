package coverage

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/project"
)

const (
	File          = "scripts/checks/rule-coverage.json"
	standard      = "-engineering-standard"
	versionLength = 8
)

var (
	backlogs  = []string{"docs/AUDIT_BACKLOG.md", "docs/BACKLOG.md"}
	agentWork = []string{"process-git-memory.md", "process-inspection-verification.md", "process-token-hygiene.md"}
)

type answer struct {
	Version string   `json:"version"`
	Gate    []string `json:"gate"`
	Review  string   `json:"review"`
	Gap     string   `json:"gap"`
	Skip    string   `json:"skip"`
}

type Result struct {
	Open    []string
	Changed []string
	Wrong   []string
}

func Check(root, skills string, parts []string) (Result, error) {
	var found Result
	answers, err := read(root)
	if err != nil {
		return found, err
	}
	names := slices.Sorted(maps.Keys(answers))
	for _, name := range names {
		if part, _, isStandard := strings.Cut(name, standard+"/"); isStandard && !slices.Contains(parts, part) {
			parts = append(slices.Clone(parts), part)
		}
	}
	versions, err := ruleVersions(skills, parts)
	if err != nil {
		return found, err
	}
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		given, isAnswered := answers[name]
		switch {
		case !isAnswered:
			found.Open = append(found.Open, name+" "+versions[name])
		case given.Version != versions[name]:
			found.Changed = append(found.Changed, name+" "+versions[name])
		}
	}
	for _, name := range names {
		if versions[name] == "" {
			found.Wrong = append(found.Wrong, name+": no such rule file")
			continue
		}
		for _, problem := range answers[name].problems(root) {
			found.Wrong = append(found.Wrong, name+": "+problem)
		}
	}
	return found, nil
}

func read(root string) (map[string]answer, error) {
	data, err := os.ReadFile(filepath.Join(root, File))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var answers map[string]answer
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&answers); err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", File, err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("%s cannot be read: text after the first object", File)
	}
	return answers, nil
}

func ruleVersions(skills string, parts []string) (map[string]string, error) {
	versions := map[string]string{}
	for _, part := range parts {
		places, err := filepath.Glob(filepath.Join(skills, part+standard, "rules", "*.md"))
		if err != nil {
			return nil, err
		}
		for _, place := range places {
			if slices.Contains(agentWork, filepath.Base(place)) {
				continue
			}
			data, err := os.ReadFile(place)
			if err != nil {
				return nil, err
			}
			versions[part+standard+"/rules/"+filepath.Base(place)] = version(string(data))
		}
	}
	return versions, nil
}

func version(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if rest, hasHeader := strings.CutPrefix(text, "---\n"); hasHeader {
		if _, body, isClosed := strings.Cut(rest, "\n---\n"); isClosed {
			text = body
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(text))))[:versionLength]
}

func (a answer) problems(root string) []string {
	if len(a.Gate) == 0 && strings.TrimSpace(a.Review+a.Gap+a.Skip) == "" {
		return []string{"has no gate, review, gap or skip"}
	}
	var found []string
	for _, gate := range a.Gate {
		if problem := gateProblem(root, gate); problem != "" {
			found = append(found, problem)
		}
	}
	if a.Gap != "" && !isLogged(root, a.Gap) {
		found = append(found, "gap "+a.Gap+" is not in "+strings.Join(backlogs, " or "))
	}
	return found
}

func gateProblem(root, gate string) string {
	name, wanted, _ := strings.Cut(gate, ": ")
	place := filepath.Join(root, name)
	if !filepath.IsLocal(name) || !project.IsFile(place) {
		return "gate " + name + " does not exist"
	}
	data, err := os.ReadFile(place)
	if err != nil || !strings.Contains(string(data), wanted) {
		return "gate " + name + " does not contain " + wanted
	}
	return ""
}

func isLogged(root, id string) bool {
	whole := regexp.MustCompile(`(?:^|[^\w-])` + regexp.QuoteMeta(id) + `(?:[^\w-]|$)`)
	return slices.ContainsFunc(backlogs, func(name string) bool {
		data, err := os.ReadFile(filepath.Join(root, name))
		return err == nil && whole.Match(data)
	})
}
