package webui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParsePorcelainZ(t *testing.T) {
	out := " M first.go\x00" + // leading space: unstaged only (was misread as staged)
		"M  staged.go\x00" +
		"MM both.go\x00" +
		"R  new name.go\x00old name.go\x00" +
		"?? 한글 파일.txt\x00"

	staged, unstaged := parsePorcelainZ(out)

	wantStaged := []fileStatus{
		{XY: "M ", Path: "staged.go"},
		{XY: "MM", Path: "both.go"},
		{XY: "R ", Path: "new name.go", OldPath: "old name.go"},
	}
	wantUnstaged := []fileStatus{
		{XY: " M", Path: "first.go"},
		{XY: "MM", Path: "both.go"},
		{XY: "??", Path: "한글 파일.txt"},
	}
	if !reflect.DeepEqual(staged, wantStaged) {
		t.Errorf("staged =\n %+v\nwant\n %+v", staged, wantStaged)
	}
	if !reflect.DeepEqual(unstaged, wantUnstaged) {
		t.Errorf("unstaged =\n %+v\nwant\n %+v", unstaged, wantUnstaged)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestStatusEndpoint runs /api/status against a real repository whose first
// status line is an unstaged change, the case that used to be misparsed.
func TestStatusEndpoint(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "test")
	write(t, filepath.Join(dir, "a.go"), "a")
	write(t, filepath.Join(dir, "b.go"), "b")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "init")

	write(t, filepath.Join(dir, "a.go"), "changed") // unstaged, sorts first
	write(t, filepath.Join(dir, "b.go"), "changed")
	runGit(t, dir, "add", "b.go") // staged
	write(t, filepath.Join(dir, "한글.txt"), "new")

	s := NewServer(dir, "", 7777)
	s.Token = testToken
	w := do(t, s, "GET", "/api/status", "", withToken)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Staged   []fileStatus `json:"staged"`
			Unstaged []fileStatus `json:"unstaged"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	wantStaged := []fileStatus{{XY: "M ", Path: "b.go"}}
	wantUnstaged := []fileStatus{{XY: " M", Path: "a.go"}, {XY: "??", Path: "한글.txt"}}
	if !reflect.DeepEqual(resp.Data.Staged, wantStaged) {
		t.Errorf("staged = %+v, want %+v", resp.Data.Staged, wantStaged)
	}
	if !reflect.DeepEqual(resp.Data.Unstaged, wantUnstaged) {
		t.Errorf("unstaged = %+v, want %+v", resp.Data.Unstaged, wantUnstaged)
	}
}
