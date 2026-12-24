package rules

import (
	"bytes"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

func TestAcceptanceLines(t *testing.T) {
	const open = "- [ ] Must: the order is saved once | fails when: two rows after a double click"
	done := strings.Replace(open, "[ ]", "[x]", 1)
	cases := []struct{ name, line, problem string }{
		{"planned", open, ""},
		{"proven by a test", done + " | proof: orders.test.ts \"saves once\"", ""},
		{"proven by a run", strings.Replace(done, "[x]", "[X]", 1) + " | proof: pressed Save twice, one row in the list", ""},
		{"no failure named", "- [ ] Must: the order is saved", "says what a failure looks like"},
		{"empty failure", "- [ ] Must: the order is saved | fails when: ", "says what a failure looks like"},
		{"ticked without proof", done, "names its proof"},
		{"ticked with an empty proof", done + " | proof:  ", "names its proof"},
		{"open question", open + " | open: what happens to a closed shop?", ""},
		{"ticked with an open question", done + " | proof: a.test.ts | open: closed shop?", "open question"},
		{"bold", "- [x] **Must:** works", "is written as"},
		{"star and small letters", "* [x] must: works", "is written as"},
		{"plain step that starts with must", "- [x] Must have an index", ""},
		{"other example", "~~~\n- [x] Must: works\n~~~", ""},
		{"plain step", "- [x] Write the migration", ""},
		{"example", "```markdown\n- [x] Must: works\n```", ""},
	}
	for _, item := range cases {
		for _, name := range []string{"TASK.md", "docs/designs/orders.md"} {
			root := hooktest.Repo(t, map[string]string{name: "# Title\n" + item.line + "\n"})
			got := strings.Join(checkAcceptance(root), "\n")
			if (item.problem == "") != (got == "") || !strings.Contains(got, item.problem) || got != "" && !strings.HasPrefix(got, name+":2 ") {
				t.Errorf("%s in %s: %q", item.name, name, got)
			}
		}
	}
}

func TestAcceptanceIsPartOfTheCheck(t *testing.T) {
	const name = "docs/designs/orders.md"
	root := hooktest.Repo(t, map[string]string{name: "- [x] Must: works | fails when: error\n"})
	var out bytes.Buffer
	code, err := Run([]string{"--include-untracked", root}, &out)
	hooktest.Must(t, err)
	if code != 1 || !strings.Contains(out.String(), "names its proof") {
		t.Errorf("commit and CI: %s", out.String())
	}
	if found := Files(root, []string{name}); len(found) != 1 {
		t.Errorf("after an edit: %v", found)
	}
}
