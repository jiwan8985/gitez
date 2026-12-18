package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// The first line of `git status --short` may start with a space (" M file").
// Trimming the whole output used to drop it, turning an unstaged change into
// "M  ile" for every CLI command that reads StatusShort.
func TestStatusShortInDirKeepsLeadingSpace(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "test")
	write("a.go", "a")
	run("add", ".")
	run("commit", "-q", "-m", "init")
	write("a.go", "changed")
	write("한글.txt", "new")

	got := StatusShortInDir(dir)
	want := []string{" M a.go", "?? 한글.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("StatusShortInDir = %q, want %q", got, want)
	}
}
