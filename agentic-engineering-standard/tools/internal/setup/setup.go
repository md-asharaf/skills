package setup

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"time"

	"agent-standards/internal/detect"
	"agent-standards/internal/project"
)

const (
	antigravity = "antigravity"
	claude      = "claude"
	cursor      = "cursor"
	copilot     = "copilot"
)

//go:embed guides.tmpl
var guideFiles embed.FS

type options struct {
	check                bool
	level                string
	clis, servers, uis   []string
	folder, skills, home string
}

type item struct {
	check string
	text  string
}

type setup struct {
	options
	root         string
	standard     string
	settings     settings
	isFirst      bool
	parts        detect.Parts
	files        []string
	guides       *template.Template
	created      []string
	missing      []item
	owner        []string
	ruleLines    []string
	changedRules []string
	localOnly    bool
}

func Run(args []string, out io.Writer) (int, error) {
	chosen, err := parse(args)
	if err != nil {
		return 2, err
	}
	if children := separateRepositories(chosen.folder); len(children) > 0 {
		return runEach(chosen, children, out)
	}
	return runOne(chosen, out)
}

func parse(args []string) (options, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return options{}, err
	}
	chosen := options{home: home, skills: os.Getenv("SKILLS_SOURCE")}
	if chosen.skills == "" {
		chosen.skills = filepath.Join(home, "coding", "skills")
	}
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	repeated := func(list *[]string) func(string) error {
		return func(value string) error {
			*list = append(*list, value)
			return nil
		}
	}
	flags.BoolVar(&chosen.check, "check", false, "only report, change nothing")
	flags.StringVar(&chosen.level, "level", "", "full, light or client")
	flags.Func("cli", "active tools, such as claude,cursor or all (repeatable)", repeated(&chosen.clis))
	flags.Func("backend", "folder with server code (repeatable)", repeated(&chosen.servers))
	flags.Func("frontend", "folder with UI code (repeatable)", repeated(&chosen.uis))
	var places []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return chosen, err
		}
		if args = flags.Args(); len(args) > 0 {
			places, args = append(places, args[0]), args[1:]
		}
	}
	if chosen.level != "" && !slices.Contains(project.Levels, chosen.level) {
		return chosen, fmt.Errorf("--level must be full, light or client")
	}
	if len(places) > 1 {
		return chosen, fmt.Errorf("name one project folder, got %s", strings.Join(places, ", "))
	}
	if chosen.clis, err = readCLIs(chosen.clis, false); err != nil {
		return chosen, err
	}
	folder, err := filepath.Abs(strings.Join(places, ""))
	if err == nil {
		folder, err = filepath.EvalSymlinks(folder)
	}
	chosen.folder = folder
	return chosen, err
}

func separateRepositories(folder string) []string {
	if _, inside := git(folder, "rev-parse", "--git-dir"); inside {
		return nil
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	var found []string
	for _, entry := range entries {
		if entry.IsDir() && project.Exists(filepath.Join(folder, entry.Name(), ".git")) {
			found = append(found, entry.Name())
		}
	}
	return found
}

func runEach(chosen options, children []string, out io.Writer) (int, error) {
	folder, status := chosen.folder, 0
	if err := printLines(out, fmt.Sprintf("%s is a folder of %d separate repositories: %s. Setting up each one on its own; nothing is created in this folder.", folder, len(children), strings.Join(children, " ")), ""); err != nil {
		return 2, err
	}
	for _, child := range children {
		chosen.folder = filepath.Join(folder, child)
		code, err := runOne(chosen, out)
		if err != nil {
			return code, err
		}
		status = max(status, code)
		if err := printLines(out, ""); err != nil {
			return 2, err
		}
	}
	return status, nil
}

func newSetup(chosen options, guides *template.Template) setup {
	s := setup{options: chosen, root: chosen.folder, guides: guides, standard: filepath.Join(chosen.skills, "agentic-engineering-standard")}
	s.settings = readSettings(s.root)
	s.isFirst = !s.isSetUp()
	return s
}

func runOne(chosen options, out io.Writer) (int, error) {
	guides, err := template.ParseFS(guideFiles, "guides.tmpl")
	if err != nil {
		return 2, err
	}
	s := newSetup(chosen, guides)
	if s.isFirst && s.level == "" {
		return 1, printLines(out, s.askLevel()...)
	}
	if !s.check {
		if err := s.saveLevel(); err != nil {
			return 2, err
		}
	}
	if s.level == "" {
		s.level = s.settings.level
	}
	if err := s.apply(); err != nil {
		return 2, err
	}
	s.inspect()
	return s.report(out)
}

func (s *setup) apply() error {
	if s.clis == nil {
		s.clis = s.activeCLIs()
	} else if err := s.rememberCLIs(); err != nil {
		return err
	}
	s.parts = detect.Find(s.root)
	if len(s.servers)+len(s.uis) > 0 {
		s.parts.Servers, s.parts.UIs = s.servers, s.uis
	}
	steps := []func() error{s.addRepository, s.addLocalFiles, s.addGuides, s.addToolFiles, s.addMemory, s.addChecks, s.addHooks, s.addFolderPointers}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (s *setup) uses(cli string) bool { return slices.Contains(s.clis, cli) }

func (s *setup) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(s.root, name)
}

func (s *setup) read(name string) string { return detect.Read(s.root, name) }

func (s *setup) exists(name string) bool { return project.Exists(s.path(name)) }

func (s *setup) need(check, text string) { s.missing = append(s.missing, item{check, text}) }

func (s *setup) tell(text string) { s.owner = append(s.owner, text) }

func (s *setup) guide(name string) (string, error) {
	var text strings.Builder
	now := time.Now()
	err := s.guides.ExecuteTemplate(&text, name, struct {
		Today, Month string
		Servers, UIs []string
		Workspace    bool
	}{now.Format("2006-01-02"), now.Format("2006-01"), s.parts.Servers, s.parts.UIs, s.parts.Workspace})
	return text.String(), err
}

func (s *setup) template(name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(s.standard, "enforcement", "templates", name))
	return strings.ReplaceAll(string(data), "/etc/claude-code", managedFolder()), err
}

func git(root string, args ...string) (string, bool) {
	command := exec.Command("git", args...)
	command.Dir = root
	answer, err := command.Output()
	return strings.TrimSpace(string(answer)), err == nil
}

func printLines(out io.Writer, lines ...string) error {
	_, err := io.WriteString(out, strings.Join(lines, "\n")+"\n")
	return err
}
