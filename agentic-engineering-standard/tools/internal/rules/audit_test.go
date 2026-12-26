package rules

import (
	"os"
	"path/filepath"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

func TestChangedFileIsNotReplaced(t *testing.T) {
	root := t.TempDir()
	hooktest.Put(t, root, "TASK.md", "saved by the owner\n")
	place := filepath.Join(root, "TASK.md")
	if err := replaceFile(place, []byte("read before\n"), []byte("written\n"), 0o644); err == nil {
		t.Error("a file that changed after the read was replaced")
	}
	data, err := os.ReadFile(place)
	hooktest.Must(t, err)
	left, err := os.ReadDir(root)
	hooktest.Must(t, err)
	if string(data) != "saved by the owner\n" || len(left) != 1 {
		t.Errorf("the file is %q and the folder holds %d entries", data, len(left))
	}
}
