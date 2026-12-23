package shell

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCommandsRead(t *testing.T) {
	for _, item := range []struct{ source, want string }{
		{"D=/tmp/work; rm -rf $D/out", " | rm -rf /tmp/work/out"},
		{"D=/tmp/work && rm ${D}/out", " | rm /tmp/work/out"},
		{"D=/a rm $D", "rm $D"},
		{"sudo -u root env A=1 git push", "git push"},
		{"echo \"$(git push)\"", "git push | echo $(git push)"},
		{"bash -c 'ls; git push'", "ls | git push | bash -c ls; git push"},
		{"cat <<EOF | sh\ngit push\nEOF", "cat | git push | sh"},
		{"pnpm --filter x exec tool run", "tool run | pnpm --filter x exec tool run"},
		{"docker exec -it db psql -c x", "psql -c x | docker exec -it db psql -c x"},
		{"find . -exec rm {} \\;", "rm {} | find . -exec rm {} ;"},
		{"for f in a b; do rm $f; done", "rm $f"},
		{"python -m pip install x", "pip install x | python -m pip install x"},
	} {
		commands, err := Parse(item.source, "/w")
		if err != nil {
			t.Fatalf("%q: %v", item.source, err)
		}
		var lines []string
		for _, command := range commands {
			lines = append(lines, strings.Join(command.Args, " "))
		}
		if got := strings.Join(lines, " | "); got != item.want {
			t.Errorf("%q:\n want %q\n got  %q", item.source, item.want, got)
		}
	}
}

func TestWriteTargets(t *testing.T) {
	for source, want := range map[string][]string{
		"awk '$1 > 3' src/a.ts":                    nil,
		"cp src/a.ts /tmp/a.ts":                    {"/tmp/a.ts"},
		"cp a.ts b.ts src":                         {"src", "src/a.ts", "src/b.ts"},
		"grep 'a > b' src/a.ts 2>/dev/null":        nil,
		"sed -i -e s/a/b/ src/a.ts":                {"src/a.ts"},
		"sed -n 1p src/a.ts > /tmp/x":              {"/tmp/x"},
		"echo x | tee -a src/a.ts":                 {"src/a.ts"},
		"mv a.ts b.ts":                             {"a.ts", "b.ts"},
		"node -e \"process.stdout.write('a.ts')\"": nil,
	} {
		commands, err := Parse(source, "/w")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, command := range commands {
			got = append(got, command.WriteTargets()...)
			got = append(got, command.ScriptPaths()...)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: want %q got %q", source, want, got)
		}
	}
}

func TestFoldersFollowed(t *testing.T) {
	commands, err := Parse("cd a && cd b; (cd c); rm x", "/w")
	if err != nil {
		t.Fatal(err)
	}
	last := commands[len(commands)-1]
	if !slices.Contains(last.Located("x"), "/w/a/b/x") || slices.Contains(last.Located("x"), "/w/a/b/c/x") {
		t.Errorf("got %q", last.Located("x"))
	}
}

func TestGrowingInputStaysFast(t *testing.T) {
	for _, source := range []string{
		strings.Repeat("cd missing; cd other; ", 40) + "rm x",
		"A=xx; " + strings.Repeat("A=$A$A; ", 60) + "rm $A",
		strings.Repeat("eval \"$(", 30) + "rm x" + strings.Repeat(")\"", 30),
	} {
		done := make(chan bool, 1)
		go func() {
			_, err := Parse(source, "/w")
			done <- err == nil
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("too slow: %.40q", source)
		}
	}
}
