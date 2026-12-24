package machine

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"agent-standards/internal/project"
	"agent-standards/internal/setup"
)

const commitGate = `#!/usr/bin/env bash
set -euo pipefail
gate=%[1]q
[ -x "$gate" ] || { echo "review-gate: $gate is not installed; run managed-layer.sh install" >&2; exit 1; }
"$gate" review-gate check
exec %[2]q
`

var skillFolders = map[string]string{"claude": ".claude/skills", "antigravity": ".gemini/config/skills", "cursor": ".cursor/skills"}

type installer struct {
	home, skills, standard string
	clis                   []string
	done, todo             []string
}

func Install(args []string, out io.Writer) (int, error) {
	var chosen []string
	flags := flag.NewFlagSet("machine", flag.ContinueOnError)
	flags.Func("cli", "active tools, such as claude,cursor or all (repeatable)", func(value string) error {
		chosen = append(chosen, value)
		return nil
	})
	isRemoval := flags.Bool("remove", false, "take away the links and the hard rules that this program added")
	if err := flags.Parse(args); err != nil {
		return 2, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return 2, err
	}
	i := installer{home: home, skills: os.Getenv("SKILLS_SOURCE")}
	i.standard = filepath.Join(i.skills, "agentic-engineering-standard")
	if !project.Exists(filepath.Join(i.skills, ".git")) {
		return 2, fmt.Errorf("skills repository not found at %q; set SKILLS_SOURCE", i.skills)
	}
	if *isRemoval {
		if err := i.remove(); err != nil {
			return 2, err
		}
		return 0, i.print(out, "Removed from this machine", "  - ", "  (nothing left to remove)")
	}
	isSaved := false
	if i.clis, isSaved, err = setup.SaveCLIs(home, chosen); err != nil {
		return 2, err
	}
	if isSaved {
		i.done = append(i.done, "saved the active tools: "+strings.Join(i.clis, ", "))
	}
	for _, step := range []func() error{i.linkSkills, i.linkAgents, i.linkSwitch, i.addGitHooks, i.addHardRules, i.updateSettings} {
		if err := step(); err != nil {
			return 2, err
		}
	}
	i.todo = append(i.todo, "", "Then start your agent in any project and run /project-setup")
	return 0, i.print(out, "Machine setup (clis: "+strings.Join(i.clis, ",")+")", "  + ", "  (already up to date)")
}

func (i *installer) print(out io.Writer, title, mark, nothing string) error {
	lines := []string{title}
	for _, text := range i.done {
		lines = append(lines, mark+text)
	}
	if len(i.done) == 0 {
		lines = append(lines, nothing)
	}
	_, err := io.WriteString(out, strings.Join(append(lines, i.todo...), "\n")+"\n")
	return err
}

func (i *installer) uses(cli string) bool { return slices.Contains(i.clis, cli) }

func (i *installer) linkAll(files []string, folders ...string) error {
	for _, folder := range folders {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		if err := removeDeadLinks(folder); err != nil {
			return err
		}
		for _, file := range files {
			if err := i.link(file, filepath.Join(folder, filepath.Base(file))); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeDeadLinks(folder string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		place := filepath.Join(folder, entry.Name())
		if entry.Type()&os.ModeSymlink == 0 || project.Exists(place) {
			continue
		}
		if err := os.Remove(place); err != nil {
			return err
		}
	}
	return nil
}

func (i *installer) link(target, place string) error {
	wanted, err := filepath.EvalSymlinks(target)
	if err != nil {
		return err
	}
	if current, err := filepath.EvalSymlinks(place); err == nil && current == wanted {
		return nil
	}
	if info, err := os.Lstat(place); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			i.todo = append(i.todo, place+" is your own file and was kept; it hides "+target)
			return nil
		}
		if err := os.Remove(place); err != nil {
			return err
		}
	}
	i.done = append(i.done, "linked "+place)
	return os.Symlink(target, place)
}

func (i *installer) linkSkills() error {
	files, err := filepath.Glob(filepath.Join(i.skills, "*", "SKILL.md"))
	if err != nil {
		return err
	}
	for index, file := range files {
		files[index] = filepath.Dir(file)
	}
	folders := []string{filepath.Join(i.home, ".agents/skills")}
	for cli, folder := range skillFolders {
		if i.uses(cli) {
			folders = append(folders, filepath.Join(i.home, folder))
		}
	}
	return i.linkAll(files, folders...)
}

func (i *installer) linkAgents() error {
	files, err := filepath.Glob(filepath.Join(i.standard, "agents", "*.md"))
	if err != nil {
		return err
	}
	folders := []string{filepath.Join(i.home, ".agents/agents")}
	if i.uses("claude") {
		folders = append(folders, filepath.Join(i.home, ".claude/agents"))
	}
	return i.linkAll(files, folders...)
}

func (i *installer) linkSwitch() error {
	folder := filepath.Join(i.home, ".local/bin")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	return i.link(filepath.Join(i.standard, "scripts/claude-guard.sh"), filepath.Join(folder, "claude-guard"))
}

func (i *installer) addGitHooks() error {
	scripts := filepath.Join(i.standard, "scripts")
	folder := filepath.Join(i.skills, ".git/hooks")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	if program := setup.InstalledProgram(); project.Exists(program) {
		check := filepath.Join(scripts, "check-skills.sh")
		old := []string{
			fmt.Sprintf("#!/usr/bin/env bash\nexec \"%s\"\n", check),
			fmt.Sprintf(pythonGate, check),
		}
		if err := i.addGitHook(filepath.Join(folder, "pre-commit"), fmt.Sprintf(commitGate, program, check), old); err != nil {
			return err
		}
		merge := fmt.Sprintf("#!/usr/bin/env bash\nexec \"%s/pre-commit\"\n", folder)
		if err := i.addGitHook(filepath.Join(folder, "pre-merge-commit"), merge, nil); err != nil {
			return err
		}
	}
	if !setup.LayerIsCurrent(i.standard) {
		i.todo = append(i.todo, "Install or update the managed layer, then run this again: "+filepath.Join(scripts, "managed-layer.sh")+" install")
	}
	message := filepath.Join(folder, "commit-msg")
	const run = "#!/usr/bin/env bash\nexec bash \"%s/enforcement/templates/%s\" \"$1\"\n"
	before := fmt.Sprintf(run, i.standard, "commit-msg")
	return i.addGitHook(message, fmt.Sprintf(run, i.standard, "git-hooks/commit-msg"), []string{before})
}

func (i *installer) addGitHook(place, wanted string, old []string) error {
	current, err := os.ReadFile(place)
	switch {
	case err == nil && string(current) == wanted:
		return os.Chmod(place, 0o755)
	case err == nil && !slices.Contains(old, string(current)):
		i.todo = append(i.todo, place+" differs from the generated hook and was kept. Unless it already does, make it run these lines before any `exec`:", wanted)
		return nil
	case err != nil && !os.IsNotExist(err):
		return err
	}
	if err := os.WriteFile(place, []byte(wanted), 0o755); err != nil {
		return err
	}
	i.done = append(i.done, "installed "+place)
	return os.Chmod(place, 0o755)
}

func (i *installer) imports() []string {
	full := "@" + filepath.Join(i.standard, "HARD-RULES.md")
	return []string{full, strings.Replace(full, "@"+i.home+"/", "@~/", 1)}
}

func (i *installer) guideText() string {
	return "\n# Global rules (every project on this machine)\n\nAlways loaded: the hard rules below. Area standards load through each project's guides (run /project-setup in a project). Enforcement: " + filepath.Join(i.standard, "enforcement/README.md") + ".\n" + i.imports()[0] + "\n"
}

func (i *installer) addHardRules() error {
	if !i.uses("claude") {
		return nil
	}
	guide := filepath.Join(i.home, ".claude/CLAUDE.md")
	data, err := os.ReadFile(guide)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if slices.ContainsFunc(i.imports(), func(line string) bool { return bytes.Contains(data, []byte(line)) }) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(guide), 0o755); err != nil {
		return err
	}
	i.done = append(i.done, "added the hard rules to "+guide)
	return os.WriteFile(guide, append(data, i.guideText()...), 0o644)
}
