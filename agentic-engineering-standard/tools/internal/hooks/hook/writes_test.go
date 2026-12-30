package hook

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

func written(t *testing.T, root, tool, key, value string) []string {
	t.Helper()
	data, err := json.Marshal(map[string]string{"cwd": root, "tool_name": tool, key: value})
	hooktest.Must(t, err)
	var found []string
	for _, places := range ReadCall(strings.NewReader(string(data))).WrittenFiles() {
		for _, place := range places.Places {
			name, err := filepath.Rel(root, place)
			if err != nil {
				name = place
			}
			found = append(found, name)
		}
	}
	return found
}

func TestWrittenFiles(t *testing.T) {
	root := hooktest.Repo(t, map[string]string{"src/a.ts": "x\n"})
	script := func(body string) string { return "python3 - <<'E'\n" + body + "\nE" }
	for _, item := range []struct{ tool, key, value, want string }{
		{"Edit", "file_path", "src/a.ts", "src/a.ts"},
		{"Write", "file_path", filepath.Join(root, "src/b.ts"), "src/b.ts"},
		{"Read", "file_path", "src/a.ts", ""},
		{"Bash", "command", "cat src/a.ts", ""},
		{"Bash", "command", "cat > src/b.ts <<'E'\nx\nE", "src/b.ts"},
		{"Bash", "command", "cd src && sed -i 's/x/y/' a.ts", "src/a.ts"},
		{"Bash", "command", script("open('src/a.ts', 'w').write('x')"), "src/a.ts"},
		{"Bash", "command", script("print(open('src/a.ts').read())"), ""},
		{"Bash", "command", script("open('src/a.ts', 'w').write('see gone/b.ts')"), "src/a.ts"},
		{"Bash", "command", "echo 'unclosed", ""},
		{"Bash", "command", "sed -i 's/x/y/' src/*.ts", "src/a.ts"},
		{"Bash", "command", "for f in src/a.ts src/b.ts; do sed -i 's/x/y/' \"$f\"; done", "src/a.ts src/b.ts"},
		{"Bash", "command", "for f in a b; do echo x > src/$f.ts; done", "src/a.ts src/b.ts"},
		{"Bash", "command", "for f in src/a.ts; do cat $f; done; for f in src/b.ts; do sed -i 's/x/y/' $f; done", "src/a.ts src/b.ts"},
		{"Bash", "command", "for d in src lib; do for f in a b; do echo x > $d/$f.ts; done; done", "lib/a.ts lib/b.ts src/a.ts src/b.ts"},
		{"Bash", "command", "touch src/{a,b}.ts", "src/a.ts src/b.ts"},
		{"Bash", "command", "git mv src/a.ts src/b.ts", "src/b.ts src/b.ts/a.ts"},
		{"Bash", "command", "git -C src mv a.ts b.ts", "src/b.ts src/b.ts/a.ts"},
	} {
		if got := written(t, root, item.tool, item.key, item.value); !slices.Equal(got, strings.Fields(item.want)) {
			t.Errorf("%s: want %q, got %q", item.value, item.want, got)
		}
	}
	if got := written(t, root, "Bash", "command", "echo x > $WORK/a.ts"); !slices.Equal(got, []string{"$WORK/a.ts"}) {
		t.Errorf("an unknown folder stays unknown: %q", got)
	}
}
