package project_test

import (
	"path/filepath"
	"testing"

	"agent-standards/internal/project"
	"agent-standards/internal/testing/hooktest"
)

func TestLevel(t *testing.T) {
	for body, want := range map[string]string{`{"level":"light"}`: project.Light, `{"level":"loose"}`: project.Full, `{`: project.Full, `{}`: project.Full} {
		root := hooktest.Repo(t, map[string]string{project.SettingsFile: body})
		if got := project.Level(root); got != want {
			t.Errorf("%s gave %s", body, got)
		}
	}
	root := hooktest.Repo(t, map[string]string{project.LocalFile: `{"level":"client"}`, "a": "x"})
	hooktest.Commit(t, root)
	if got := project.Level(root); got != project.Client {
		t.Errorf("the local settings file gave %s", got)
	}
	tree := filepath.Join(t.TempDir(), "tree")
	hooktest.Git(t, root, "worktree", "add", "-q", tree)
	hooktest.Git(t, tree, "rm", "-q", "-f", project.LocalFile)
	if got := project.Level(tree); got != project.Client {
		t.Errorf("a worktree must follow the main folder, got %s", got)
	}
}

func TestSkillsFolder(t *testing.T) {
	built := t.TempDir()
	t.Setenv("HOME", "/home/someone")
	t.Cleanup(func() { project.BuiltFrom = "" })
	for _, item := range []struct{ source, builtFrom, want string }{
		{"", "", "/home/someone/coding/skills"},
		{"", built, built},
		{"", built + "/moved", "/home/someone/coding/skills"},
		{"/chosen", built, "/chosen"},
	} {
		t.Setenv("SKILLS_SOURCE", item.source)
		project.BuiltFrom = item.builtFrom
		if got := project.SkillsFolder(); got != item.want {
			t.Errorf("%+v: %s", item, got)
		}
	}
}

func TestIsCode(t *testing.T) {
	for name, want := range map[string]bool{"scripts/a.mts": true, "scripts/a.cts": true, "src/a.ts": true, "docs/a.md": false} {
		if got := project.IsCode(name); got != want {
			t.Errorf("%s gave %t", name, got)
		}
	}
}
