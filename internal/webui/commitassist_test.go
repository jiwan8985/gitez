package webui

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRankAuthors(t *testing.T) {
	log := "Kim\x1fkim@x.com\nLee\x1flee@x.com\nKim\x1fKIM@x.com\nMe\x1fme@x.com\n"
	got := rankAuthors(log, "me@x.com")
	want := []author{{"Kim", "kim@x.com", 2}, {"Lee", "lee@x.com", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rankAuthors = %+v, want %+v", got, want)
	}
}

// testRepoServer makes a repository with two commits (the second by another
// author) and returns a server on it with GET/POST helpers.
func testRepoServer(t *testing.T) (dir string, get func(string, any), post func(string, string) int) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir = t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "me@example.com")
	runGit(t, dir, "config", "user.name", "me")
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "feat: first")
	runGit(t, dir, "-c", "user.name=Kim", "-c", "user.email=kim@example.com", "commit", "-q", "--allow-empty", "-m", "fix: second\n\nbody")

	s := NewServer(dir, "", 7777)
	s.Token = testToken
	get = func(target string, v any) {
		t.Helper()
		w := do(t, s, "GET", target, "", withToken)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", target, w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &struct{ Data any }{v}); err != nil {
			t.Fatal(err)
		}
	}
	post = func(target, body string) int {
		t.Helper()
		return do(t, s, "POST", target, body, withToken, withJSON).Code
	}
	return dir, get, post
}

func TestCommitMessagesAndAuthors(t *testing.T) {
	_, get, _ := testRepoServer(t)
	var msgs []string
	get("/api/commit/messages", &msgs)
	if !reflect.DeepEqual(msgs, []string{"fix: second\n\nbody", "feat: first"}) {
		t.Errorf("messages = %q", msgs)
	}
	var authors []author
	get("/api/authors", &authors)
	if !reflect.DeepEqual(authors, []author{{"Kim", "kim@example.com", 1}}) {
		t.Errorf("authors = %+v", authors)
	}
}
