package hooktest

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type Runner func(cli string, in io.Reader, out io.Writer) error

func Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func Put(t *testing.T, root, name, body string) {
	t.Helper()
	Must(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
	Must(t, os.WriteFile(filepath.Join(root, name), []byte(body), 0o644))
}

func Git(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root, "-c", "user.email=t@example.com", "-c", "user.name=Test", "-c", "core.hooksPath=/dev/null"}, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, output)
	}
}

func Repo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	Git(t, root, "init", "-q", "-b", "main")
	for name, body := range files {
		Put(t, root, name, body)
	}
	return root
}

func Commit(t *testing.T, root string) {
	t.Helper()
	Git(t, root, "add", "-A")
	Git(t, root, "commit", "-q", "-m", "x")
}

func Ask(t *testing.T, run Runner, cli string, payload map[string]string) string {
	t.Helper()
	data, err := json.Marshal(payload)
	Must(t, err)
	var out bytes.Buffer
	Must(t, run(cli, bytes.NewReader(data), &out))
	return strings.TrimSpace(out.String())
}
