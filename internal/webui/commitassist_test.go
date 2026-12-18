package webui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestScanDiffForSecrets(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/conf.go b/conf.go",
		"--- a/conf.go",
		"+++ b/conf.go",
		"@@ -0,0 +10,6 @@",
		`+const key = "AKIAABCDEFGHIJKLMNOP"`,
		`+password = "hunter2hunter2"`,
		`+password = "changeme-please"`,
		`+token := "ghp_` + strings.Repeat("a", 36) + `" // gez:allow-secret`,
		"+-----BEGIN OPENSSH PRIVATE KEY-----",
		"+plain line",
		"@@ -20 +40 @@",
		"-api_key = 'sk-ant-old'",
		"+api_key = 'sk-ant-" + strings.Repeat("x", 30) + "'",
	}, "\n")
	hits := scanDiffForSecrets(diff, 50)
	type got struct {
		Line int
		Kind string
	}
	var g []got
	for _, h := range hits {
		if h.Path != "conf.go" {
			t.Errorf("path = %q", h.Path)
		}
		if strings.Contains(h.Preview, "IJKLMNOP") || strings.Contains(h.Preview, "hunter2hunter2") {
			t.Errorf("secret not masked: %q", h.Preview)
		}
		g = append(g, got{h.Line, h.Kind})
	}
	want := []got{
		{10, "AWS 액세스 키"},
		{11, "비밀번호/키 하드코딩"},
		{14, "개인 키"},
		{40, "Anthropic API 키"},
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("hits = %+v\nwant %+v", g, want)
	}
}

func TestSensitiveFileKind(t *testing.T) {
	for p, want := range map[string]bool{
		".env": true, "app/.env.local": true, ".env.example": false, "deploy/server.pem": true,
		"home/.ssh/id_ed25519": true, "id_ed25519.pub": false, "main.go": false, "credentials.json": true,
	} {
		if got := sensitiveFileKind(p) != ""; got != want {
			t.Errorf("sensitiveFileKind(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestAppendGitignore(t *testing.T) {
	f := filepath.Join(t.TempDir(), ".gitignore")
	write(t, f, "node_modules/") // no trailing newline
	if added, err := appendGitignore(f, "*.log"); err != nil || !added {
		t.Fatalf("added=%v err=%v", added, err)
	}
	if added, _ := appendGitignore(f, "*.log"); added {
		t.Error("duplicate pattern added")
	}
	data, _ := os.ReadFile(f)
	if string(data) != "node_modules/\n*.log\n" {
		t.Errorf("content = %q", data)
	}
}

func TestRepoFile(t *testing.T) {
	top := t.TempDir()
	for _, bad := range []string{"", "../x", "a/../../x", "/etc/passwd", `\x`} {
		if _, err := repoFile(top, bad); err == nil {
			t.Errorf("repoFile(%q) accepted", bad)
		}
	}
	if p, err := repoFile(top, "dir/a b.png"); err != nil || p != filepath.Join(top, "dir", "a b.png") {
		t.Errorf("repoFile = %q, %v", p, err)
	}
}

func TestRankAuthors(t *testing.T) {
	log := "Kim\x1fkim@x.com\nLee\x1flee@x.com\nKim\x1fKIM@x.com\nMe\x1fme@x.com\n"
	got := rankAuthors(log, "me@x.com")
	want := []author{{"Kim", "kim@x.com", 2}, {"Lee", "lee@x.com", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rankAuthors = %+v, want %+v", got, want)
	}
}

func TestParseGpgColons(t *testing.T) {
	out := "sec:u:4096:1:AAAA1111BBBB2222:1600000000:::u:::scESC:::+:::23::0:\n" +
		"fpr:::::::::0123:\n" +
		"uid:u::::1600000000::HASH::Kim <kim@x.com>::::::::::0:\n" +
		"sec:e:4096:1:DEAD0000BEEF0000:1500000000:::u:::scESC:::+:::23::0:\n" +
		"uid:e::::1500000000::HASH::Old <old@x.com>::::::::::0:\n"
	got := parseGpgColons(out)
	want := []signingKey{{ID: "AAAA1111BBBB2222", Label: "AAAA1111BBBB2222 — Kim <kim@x.com>"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseGpgColons = %+v, want %+v", got, want)
	}
}

// TestCommitCheckEndpoint stages a large file and a .env with a key and
// expects both to be reported.
func TestCommitCheckEndpoint(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "gez.largeFileThreshold", "1k")
	write(t, filepath.Join(dir, "big.bin"), strings.Repeat("x", 2048))
	write(t, filepath.Join(dir, "small.txt"), "ok\n")
	write(t, filepath.Join(dir, ".env"), "AWS_KEY=AKIAABCDEFGHIJKLMNOP\n")
	runGit(t, dir, "add", ".")

	s := NewServer(dir, "", 7777)
	s.Token = testToken
	w := do(t, s, "GET", "/api/commit/check", "", withToken)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp struct{ Data commitCheck }
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data.Threshold != 1024 {
		t.Errorf("threshold = %d", resp.Data.Threshold)
	}
	if !reflect.DeepEqual(resp.Data.Large, []largeFile{{Path: "big.bin", Size: 2048}}) {
		t.Errorf("large = %+v", resp.Data.Large)
	}
	var kinds []string
	for _, h := range resp.Data.Secrets {
		kinds = append(kinds, h.Path+":"+h.Kind)
	}
	want := []string{".env:환경 변수 파일 (.env)", ".env:AWS 액세스 키"}
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("secrets = %v, want %v", kinds, want)
	}
}

// TestBlobEndpoint serves an image from the worktree and the index, refuses
// non-images and paths outside the repository.
func TestBlobEndpoint(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	write(t, filepath.Join(dir, "a.png"), "staged")
	write(t, filepath.Join(dir, "a.txt"), "text")
	runGit(t, dir, "add", ".")
	write(t, filepath.Join(dir, "a.png"), "worktree")

	s := NewServer(dir, "", 7777)
	s.Token = testToken
	for _, c := range []struct {
		target string
		code   int
		body   string
	}{
		{"/api/blob?path=a.png", 200, "worktree"},
		{"/api/blob?path=a.png&rev=:", 200, "staged"},
		{"/api/blob?path=a.txt", 400, ""},
		{"/api/blob?path=../a.png", 400, ""},
		{"/api/blob?path=a.png&rev=--output=x", 400, ""},
		{"/api/blob?path=missing.png&rev=HEAD", 404, ""},
	} {
		w := do(t, s, "GET", c.target, "", withToken)
		if w.Code != c.code || (c.body != "" && w.Body.String() != c.body) {
			t.Errorf("%s: %d %q, want %d %q", c.target, w.Code, w.Body.String(), c.code, c.body)
		}
		if c.code == 200 && !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("%s: missing sandbox CSP", c.target)
		}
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

func TestSigningEndpoints(t *testing.T) {
	dir, get, post := testRepoServer(t)
	if c := post("/api/signing", `{"scope":"local","format":"ssh","key":"--evil","enabled":false}`); c != 400 {
		t.Errorf("option-like key: %d", c)
	}
	if c := post("/api/signing", `{"scope":"local","format":"ssh","key":"~/.ssh/k.pub","enabled":false}`); c != 200 {
		t.Errorf("signing set: %d", c)
	}
	var sg struct {
		Format, Key string
		Enabled     bool
	}
	get("/api/signing", &sg)
	if sg.Format != "ssh" || sg.Key != "~/.ssh/k.pub" || sg.Enabled {
		t.Errorf("signing = %+v", sg)
	}

	var detail struct{ Signature map[string]string }
	get("/api/commit/HEAD", &detail)
	if detail.Signature["status"] != "N" {
		t.Errorf("signature = %v", detail.Signature)
	}

	write(t, filepath.Join(dir, "a.txt"), "b\n")
	runGit(t, dir, "add", ".")
	if c := post("/api/commit", `{"message":"chore: unsigned","sign":false}`); c != 200 {
		t.Errorf("commit sign=false: %d", c)
	}
}

func TestGitignoreEndpoint(t *testing.T) {
	dir, _, post := testRepoServer(t)
	if c := post("/api/gitignore", `{"pattern":"*.log"}`); c != 200 {
		t.Errorf("gitignore: %d", c)
	}
	if c := post("/api/gitignore", `{"pattern":"a\nb"}`); c != 400 {
		t.Errorf("multi-line pattern: %d", c)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); string(data) != "*.log\n" {
		t.Errorf(".gitignore = %q", data)
	}
}
