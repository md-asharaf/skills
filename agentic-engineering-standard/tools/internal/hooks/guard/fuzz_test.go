package guard

import (
	"testing"
	"time"
)

func FuzzDecide(f *testing.F) {
	for _, seed := range []string{"D=/tmp/x; rm -rf $D", "git -C", "git config", "find -exec", "sudo -u", "sed -i", "docker compose run", "xargs", "$(", "cd; >x", "dart add", "npm -C", "git commit -m", "eval"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, command string) {
		done := make(chan bool, 1)
		go func() {
			Decide(command, "/x", ownPaths)
			done <- true
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("slow: %q", command)
		}
	})
}
