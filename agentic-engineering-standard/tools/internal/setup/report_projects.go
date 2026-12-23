package setup

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	"agent-standards/internal/project"
)

const (
	deepestProject = 5
	mostGaps       = 5
)

var (
	setUpSigns   = []string{".skills", project.SettingsFile, project.LocalFile}
	otherFolders = strings.Fields("node_modules vendor dist build target venv")
)

func Overview(args []string, out io.Writer) (int, error) {
	flags := flag.NewFlagSet("projects", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return 2, err
	}
	chosen, err := parse([]string{"--check"})
	if err != nil {
		return 2, err
	}
	base := flags.Arg(0)
	if base == "" {
		base = filepath.Join(chosen.home, "coding")
	}
	if base, err = filepath.Abs(base); err != nil {
		return 2, err
	}
	projects, err := findProjects(base, chosen.skills)
	if err != nil {
		return 2, err
	}
	if len(projects) == 0 {
		return 0, printLines(out, "No set-up projects found in "+base)
	}
	status := 0
	for _, root := range projects {
		chosen.folder = root
		isReady, lines, err := describe(base, chosen)
		if err != nil {
			return 2, err
		}
		if !isReady {
			status = 1
		}
		if err := printLines(out, lines...); err != nil {
			return 2, err
		}
	}
	return status, nil
}

func findProjects(base, skills string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(base, func(place string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		name, err := filepath.Rel(base, place)
		if err != nil {
			return err
		}
		isOther := name != "." && (slices.Contains(otherFolders, entry.Name()) || strings.HasPrefix(entry.Name(), "."))
		if place == skills || isOther || strings.Count(name, "/") >= deepestProject {
			return filepath.SkipDir
		}
		if !project.Exists(filepath.Join(place, ".git")) {
			return nil
		}
		if slices.ContainsFunc(setUpSigns, func(sign string) bool { return project.Exists(filepath.Join(place, sign)) }) {
			found = append(found, place)
		}
		return filepath.SkipDir
	})
	return found, err
}

func describe(base string, chosen options) (bool, []string, error) {
	guides, err := template.ParseFS(guideFiles, "guides.tmpl")
	if err != nil {
		return false, nil, err
	}
	s := newSetup(chosen, guides)
	s.level = s.settings.level
	if err := s.apply(); err != nil {
		return false, nil, err
	}
	s.inspect()
	found := s.sorted()
	name, err := filepath.Rel(base, s.root)
	if err != nil {
		return false, nil, err
	}
	if name == "." {
		name = filepath.Base(s.root)
	}
	missing := found[required]
	state := "ready"
	if len(missing) > 0 {
		state = fmt.Sprintf("missing %d", len(missing))
	}
	lines := []string{fmt.Sprintf("%-36s %-7s %-11s %d recommended", name, s.level, state, len(found[recommended]))}
	for _, text := range missing[:min(len(missing), mostGaps)] {
		lines = append(lines, "    missing: "+text)
	}
	for _, text := range s.owner {
		if rest, isUpdate := strings.CutPrefix(text, "Optional update: "); isUpdate {
			lines = append(lines, "    outdated: "+rest)
		}
	}
	for _, text := range found["excepted"] {
		lines = append(lines, "    exception: "+text)
	}
	return len(missing) == 0, lines, nil
}

func forbiddenCommands() [][2]string {
	return [][2]string{{"push", "git push origin main"}, {"skipping hooks", "git commit --no-verify -m x"}, {"real migration", "npx drizzle-kit migrate"}, {"wrapped push", "cd /tmp && sudo -n git push"}}
}

func readFile(name string) string {
	data, err := os.ReadFile(name)
	if err != nil {
		return ""
	}
	return string(data)
}
