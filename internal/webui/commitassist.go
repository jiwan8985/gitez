package webui

// Commit helpers for the Changes tab: message history, co-authors, commit
// signing settings, the pre-commit check (large files, secrets), .gitignore,
// opening files in an editor, raw file contents for image diffs.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// runInput is run with stdin.
func (g gitCtx) runInput(stdin string, args ...string) (string, error) {
	c := exec.Command("git", append([]string{"-C", g.dir}, args...)...)
	c.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return stdout.String(), nil
}

// topLevel is the root of the working tree (status paths are relative to it).
func (g gitCtx) topLevel() (string, error) {
	out, err := g.run("rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(out), nil
}

// repoFile resolves a repository-relative path to a file inside the working
// tree. It refuses absolute paths, ".." and symbolic links that lead outside.
func repoFile(top, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return "", errors.New("invalid path")
	}
	p := filepath.Join(top, filepath.FromSlash(rel))
	if !within(top, p) {
		return "", errors.New("path outside repository")
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		realTop, err := filepath.EvalSymlinks(top)
		if err != nil {
			realTop = top
		}
		if !within(realTop, real) {
			return "", errors.New("path outside repository")
		}
	}
	return p, nil
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ── Commit message history ────────────────────────────────────────────────────

// handleCommitMessages returns recent commit messages of HEAD (newest first,
// duplicates removed) for reuse in the commit form.
func (s *Server) handleCommitMessages(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	out, err := g.runRaw("log", "-n", "50", "--no-merges", "--format=%B%x1e")
	msgs := []string{}
	if err == nil {
		seen := map[string]bool{}
		for _, m := range strings.Split(out, "\x1e") {
			m = strings.TrimSpace(m)
			if m == "" || seen[m] {
				continue
			}
			seen[m] = true
			msgs = append(msgs, m)
			if len(msgs) == 30 {
				break
			}
		}
	}
	jsonOK(w, msgs)
}

// ── Co-authors ────────────────────────────────────────────────────────────────

type author struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Commits int    `json:"commits"`
}

// handleAuthors lists people who committed to the repository, most active
// first, without the current user: candidates for a Co-authored-by trailer.
func (s *Server) handleAuthors(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	me, _ := g.run("config", "user.email")
	out, _ := g.run("log", "--all", "-n", "3000", "--no-merges", "--format=%an%x1f%ae")
	jsonOK(w, rankAuthors(out, me))
}

func rankAuthors(log, myEmail string) []author {
	byEmail := map[string]*author{}
	for _, line := range strings.Split(log, "\n") {
		name, email, ok := strings.Cut(strings.TrimSpace(line), "\x1f")
		if !ok || email == "" || strings.EqualFold(email, myEmail) {
			continue
		}
		key := strings.ToLower(email)
		a := byEmail[key]
		if a == nil {
			a = &author{Name: name, Email: email}
			byEmail[key] = a
		}
		a.Commits++
	}
	list := make([]author, 0, len(byEmail))
	for _, a := range byEmail {
		list = append(list, *a)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Commits != list[j].Commits {
			return list[i].Commits > list[j].Commits
		}
		return list[i].Name < list[j].Name
	})
	if len(list) > 100 {
		list = list[:100]
	}
	return list
}

// ── Pre-commit check: large files and secrets ─────────────────────────────────

// DefaultLargeFileThreshold is the staged file size that triggers a warning
// unless git config gez.largeFileThreshold says otherwise (k/m/g allowed).
const DefaultLargeFileThreshold = 5 << 20

type largeFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type secretHit struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"` // 0: the file name itself is the finding
	Kind    string `json:"kind"`
	Preview string `json:"preview,omitempty"`
}

type commitCheck struct {
	Large     []largeFile `json:"large"`
	Threshold int64       `json:"threshold"`
	Secrets   []secretHit `json:"secrets"`
}

func (s *Server) handleCommitCheck(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	res := commitCheck{Large: []largeFile{}, Secrets: []secretHit{}, Threshold: DefaultLargeFileThreshold}
	if v, err := g.run("config", "--type=int", "gez.largeFileThreshold"); err == nil {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			res.Threshold = n
		}
	}

	// Staged blobs that are added or changed: ":old new oldsha newsha S\0path\0"
	raw, err := g.runRaw("diff", "--cached", "--raw", "-z", "--no-abbrev", "--no-renames", "--diff-filter=AMT")
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	var paths, shas []string
	fields := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		meta := strings.Fields(fields[i])
		if len(meta) < 5 {
			continue
		}
		paths = append(paths, fields[i+1])
		shas = append(shas, meta[3])
	}
	if len(shas) > 0 {
		out, err := g.runInput(strings.Join(shas, "\n")+"\n", "cat-file", "--batch-check=%(objectsize)")
		if err == nil {
			sizes := strings.Fields(out)
			for i, p := range paths {
				if i >= len(sizes) {
					break
				}
				if n, err := strconv.ParseInt(sizes[i], 10, 64); err == nil && n >= res.Threshold {
					res.Large = append(res.Large, largeFile{Path: p, Size: n})
				}
			}
		}
	}

	for _, p := range paths {
		if kind := sensitiveFileKind(p); kind != "" {
			res.Secrets = append(res.Secrets, secretHit{Path: p, Kind: kind})
		}
	}
	diff, err := g.runRaw("-c", "core.quotePath=false", "diff", "--cached", "-U0", "--no-color",
		"--no-ext-diff", "--no-renames", "--diff-filter=AMT")
	if err == nil {
		res.Secrets = append(res.Secrets, scanDiffForSecrets(diff, 50)...)
	}
	jsonOK(w, res)
}

var sensitiveNames = map[string]string{
	"id_rsa": "SSH 개인 키", "id_dsa": "SSH 개인 키", "id_ecdsa": "SSH 개인 키", "id_ed25519": "SSH 개인 키",
	"credentials.json": "자격 증명 파일", ".netrc": "자격 증명 파일", ".pypirc": "자격 증명 파일",
	".pgpass": "자격 증명 파일", ".htpasswd": "자격 증명 파일",
}

var sensitiveExts = map[string]string{
	".pem": "인증서/개인 키", ".key": "개인 키", ".p12": "인증서 저장소", ".pfx": "인증서 저장소",
	".jks": "Java 키 저장소", ".keystore": "키 저장소", ".ppk": "PuTTY 개인 키",
}

// sensitiveFileKind says why a file name looks like it holds secrets, or "".
func sensitiveFileKind(p string) string {
	base := strings.ToLower(path.Base(p))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		switch strings.TrimPrefix(base, ".env.") {
		case "example", "sample", "template", "dist", "defaults":
			return ""
		}
		return "환경 변수 파일 (.env)"
	}
	if k, ok := sensitiveNames[base]; ok {
		return k
	}
	return sensitiveExts[path.Ext(base)]
}

type secretRule struct {
	kind string
	re   *regexp.Regexp
}

// Checked in order; the first match on a line is reported.
var secretRules = []secretRule{
	{"개인 키", regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY(?: BLOCK)?-----`)},
	{"AWS 액세스 키", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"GitHub 토큰", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b|\bgithub_pat_[A-Za-z0-9_]{22,}`)},
	{"GitLab 토큰", regexp.MustCompile(`\bglpat-[A-Za-z0-9_\-]{20,}`)},
	{"Slack 토큰", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{"Google API 키", regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}`)},
	{"Stripe 키", regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{20,}`)},
	{"Anthropic API 키", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_\-]{20,}`)},
	{"OpenAI API 키", regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_\-]{32,}`)},
	{"JWT", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
	{"비밀번호/키 하드코딩", regexp.MustCompile(`(?i)(?:password|passwd|pwd|secret|api[_-]?key|access[_-]?key|access[_-]?token|auth[_-]?token|client[_-]?secret|private[_-]?key)["']?\s*[:=]\s*["']([^"'\s]{8,})["']`)},
}

// Lines carrying one of these markers are not reported.
var secretAllowMarkers = []string{"gez:allow-secret", "pragma: allowlist secret", "gitleaks:allow"}

// placeholderValue reports values of key = "..." that are clearly not real.
func placeholderValue(v string) bool {
	l := strings.ToLower(v)
	if strings.ContainsAny(v, "<>{}$%") {
		return true
	}
	for _, w := range []string{"example", "placeholder", "changeme", "change_me", "your", "dummy", "xxxx", "****", "redacted", "sample", "test"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return strings.Trim(l, l[:1]) == "" // one repeated character
}

// scanDiffForSecrets looks for secrets on the added lines of a -U0 diff.
func scanDiffForSecrets(diff string, limit int) []secretHit {
	hits := []secretHit{}
	hunkRe := regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)`)
	file, line := "", 0
	sc := bufio.NewScanner(strings.NewReader(diff))
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for sc.Scan() {
		ln := sc.Text()
		switch {
		case strings.HasPrefix(ln, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(ln, "+++ "), "b/")
			continue
		case strings.HasPrefix(ln, "@@"):
			if m := hunkRe.FindStringSubmatch(ln); m != nil {
				line, _ = strconv.Atoi(m[1])
			}
			continue
		case strings.HasPrefix(ln, "+"):
		default:
			continue
		}
		text := ln[1:]
		n := line
		line++
		if allowed(text) {
			continue
		}
		for _, rule := range secretRules {
			loc := rule.re.FindStringSubmatchIndex(text)
			if loc == nil {
				continue
			}
			start, end := loc[0], loc[1]
			if len(loc) >= 4 && loc[2] >= 0 { // the value group of key = "value"
				if placeholderValue(text[loc[2]:loc[3]]) {
					continue
				}
				start, end = loc[2], loc[3]
			}
			hits = append(hits, secretHit{Path: file, Line: n, Kind: rule.kind, Preview: maskedPreview(text, start, end)})
			break
		}
		if len(hits) >= limit {
			break
		}
	}
	return hits
}

func allowed(text string) bool {
	for _, m := range secretAllowMarkers {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

// maskedPreview shows the line with the secret hidden except its first 4
// characters, trimmed to about 120 characters around it.
func maskedPreview(text string, start, end int) string {
	secret := text[start:end]
	keep := min(4, len(secret))
	masked := secret[:keep] + strings.Repeat("*", min(len(secret)-keep, 12))
	before, after := text[:start], text[end:]
	if len(before) > 50 {
		before = "…" + before[len(before)-50:]
	}
	if len(after) > 50 {
		after = after[:50] + "…"
	}
	return strings.ToValidUTF8(strings.TrimSpace(before+masked+after), "")
}

// ── .gitignore ────────────────────────────────────────────────────────────────

// handleGitignore appends a pattern to the .gitignore at the repository root.
func (s *Server) handleGitignore(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	var body struct {
		Pattern string `json:"pattern"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	pat := strings.TrimSpace(body.Pattern)
	if pat == "" || strings.ContainsAny(pat, "\r\n") {
		jsonErr(w, 400, "pattern required (one line)")
		return
	}
	top, err := g.topLevel()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	added, err := appendGitignore(filepath.Join(top, ".gitignore"), pat)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, map[string]any{"pattern": pat, "added": added})
}

// appendGitignore adds pat on its own line unless the file already has it.
func appendGitignore(file, pat string) (bool, error) {
	data, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	for _, l := range strings.Split(string(data), "\n") {
		if strings.TrimRight(l, "\r") == pat {
			return false, nil
		}
	}
	var buf strings.Builder
	if len(data) > 0 && data[len(data)-1] != '\n' {
		buf.WriteString("\n")
	}
	buf.WriteString(pat + "\n")
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return false, err
	}
	defer f.Close()
	_, err = f.WriteString(buf.String())
	return err == nil, err
}

// ── Open in editor ────────────────────────────────────────────────────────────

// editorCommand picks the editor: git config gez.editor, $GEZ_EDITOR, then the
// first GUI editor found on PATH. nil means "use the system default app".
// $EDITOR is not used: it is usually a terminal editor (vi, nano), which has
// no window to open in when started from the GUI server.
func (g gitCtx) editorCommand() []string {
	if v, _ := g.run("config", "gez.editor"); v != "" {
		return strings.Fields(v)
	}
	if v := os.Getenv("GEZ_EDITOR"); v != "" {
		return strings.Fields(v)
	}
	for _, name := range []string{"code", "cursor", "codium", "subl", "zed", "idea", "goland"} {
		if p, err := exec.LookPath(name); err == nil {
			return []string{p}
		}
	}
	return nil
}

// systemOpen is the command that opens p with its default application.
func systemOpen(p string) *exec.Cmd {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", p)
	case "darwin":
		return exec.Command("open", p)
	}
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		if _, err := exec.LookPath("wslview"); err == nil {
			return exec.Command("wslview", p)
		}
		if win, err := exec.Command("wslpath", "-w", p).Output(); err == nil {
			return exec.Command("explorer.exe", strings.TrimSpace(string(win)))
		}
	}
	return exec.Command("xdg-open", p)
}

// handleOpenFile opens a working-tree file in the editor (mode "editor"),
// with the system default app ("system") or shows its folder ("folder").
func (s *Server) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	var body struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
		Line int    `json:"line"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	top, err := g.topLevel()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	p, err := repoFile(top, body.Path)
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	if _, err := os.Stat(p); err != nil {
		jsonErr(w, 404, "파일이 작업 트리에 없습니다: "+body.Path)
		return
	}

	var cmd *exec.Cmd
	used := ""
	switch body.Mode {
	case "folder":
		cmd = systemOpen(filepath.Dir(p))
		used = "folder"
	case "system":
		cmd = systemOpen(p)
		used = "system"
	default:
		ed := g.editorCommand()
		if ed == nil {
			cmd = systemOpen(p)
			used = "system"
			break
		}
		args := append([]string{}, ed[1:]...)
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(ed[0])), filepath.Ext(ed[0]))
		if body.Line > 0 && (base == "code" || base == "cursor" || base == "codium") {
			args = append(args, "-g", fmt.Sprintf("%s:%d", p, body.Line))
		} else {
			args = append(args, p)
		}
		cmd = exec.Command(ed[0], args...)
		used = strings.Join(ed, " ")
	}
	cmd.Dir = top
	if err := cmd.Start(); err != nil {
		jsonErr(w, 500, "실행 실패: "+err.Error())
		return
	}
	go cmd.Wait() // reap; GUI editors detach or keep running on their own
	jsonOK(w, map[string]string{"editor": used})
}

// ── Commit signing ────────────────────────────────────────────────────────────

type signingKey struct {
	ID    string `json:"id"`    // value for user.signingkey
	Label string `json:"label"` // what to show
}

// handleSigningGet reports the signing setup and the keys that could be used.
func (s *Server) handleSigningGet(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	get := func(args ...string) string { v, _ := g.run(append([]string{"config"}, args...)...); return v }
	format := get("gpg.format")
	if format == "" {
		format = "openpgp"
	}
	res := map[string]any{
		"format":          format,
		"key":             get("user.signingkey"),
		"enabled":         get("--type=bool", "commit.gpgsign") == "true",
		"local_enabled":   get("--local", "--type=bool", "commit.gpgsign"),
		"allowed_signers": get("gpg.ssh.allowedSignersFile"),
		"ssh_keys":        sshPublicKeys(),
		"gpg_keys":        gpgSecretKeys(),
	}
	_, err := exec.LookPath("gpg")
	res["gpg_available"] = err == nil
	jsonOK(w, res)
}

func sshPublicKeys() []signingKey {
	keys := []signingKey{}
	home, err := os.UserHomeDir()
	if err != nil {
		return keys
	}
	files, _ := filepath.Glob(filepath.Join(home, ".ssh", "*.pub"))
	for _, f := range files {
		label := filepath.Base(f)
		if data, err := os.ReadFile(f); err == nil {
			if parts := strings.Fields(string(data)); len(parts) >= 3 {
				label += " (" + parts[2] + ")"
			}
		}
		keys = append(keys, signingKey{ID: filepath.ToSlash(f), Label: label})
	}
	return keys
}

func gpgSecretKeys() []signingKey {
	keys := []signingKey{}
	out, err := exec.Command("gpg", "--list-secret-keys", "--with-colons").Output()
	if err != nil {
		return keys
	}
	return parseGpgColons(string(out))
}

// parseGpgColons reads `gpg --list-secret-keys --with-colons`: each "sec"
// record gives a key id, the following "uid" record its user id.
func parseGpgColons(out string) []signingKey {
	keys := []signingKey{}
	pending := ""
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, ":")
		switch {
		case len(f) > 4 && f[0] == "sec":
			pending = f[4]
			if f[1] == "e" || f[1] == "r" { // expired, revoked
				pending = ""
			}
		case len(f) > 9 && f[0] == "uid" && pending != "":
			keys = append(keys, signingKey{ID: pending, Label: pending + " — " + f[9]})
			pending = ""
		}
	}
	return keys
}

// handleSigningSet writes the signing setup to the repository (scope "local")
// or the user's global config (scope "global").
func (s *Server) handleSigningSet(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	var body struct {
		Scope   string `json:"scope"`
		Format  string `json:"format"`
		Key     string `json:"key"`
		Enabled bool   `json:"enabled"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	scope := "--local"
	if body.Scope == "global" {
		scope = "--global"
	}
	if body.Format != "openpgp" && body.Format != "ssh" && body.Format != "x509" {
		jsonErr(w, 400, "format must be openpgp, ssh or x509")
		return
	}
	if strings.ContainsAny(body.Key, "\r\n") {
		jsonErr(w, 400, "invalid key")
		return
	}
	if rejectOptionArgs(w, body.Key) {
		return
	}
	if body.Enabled && body.Key == "" {
		jsonErr(w, 400, "서명 키를 선택하세요")
		return
	}
	steps := [][]string{{"config", scope, "gpg.format", body.Format}}
	if body.Key != "" {
		steps = append(steps, []string{"config", scope, "user.signingkey", body.Key})
	}
	steps = append(steps, []string{"config", scope, "--type=bool", "commit.gpgsign", strconv.FormatBool(body.Enabled)})
	for _, args := range steps {
		if _, err := g.run(args...); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	}
	jsonOK(w, nil)
}

// signatureInfo describes a commit's signature: status is git's %G? letter,
// with "N" turned into "S" when the commit does carry a signature git could
// not check (for SSH this happens without gpg.ssh.allowedSignersFile).
func (g gitCtx) signatureInfo(hash string) map[string]string {
	out, err := g.run("log", "-1", "--format=%G?%x1f%GS%x1f%GK", hash)
	if err != nil {
		return nil
	}
	f := strings.SplitN(out, "\x1f", 3)
	for len(f) < 3 {
		f = append(f, "")
	}
	st := f[0]
	if st == "N" || st == "" {
		raw, err := g.run("cat-file", "commit", hash)
		if err != nil || !(strings.Contains(raw, "\ngpgsig ") || strings.Contains(raw, "\ngpgsig-sha256 ")) {
			return map[string]string{"status": "N"}
		}
		st = "S"
	}
	return map[string]string{"status": st, "signer": f[1], "key": f[2]}
}

// ── Raw file contents (image diff) ────────────────────────────────────────────

const maxBlobSize = 30 << 20

// handleBlob serves an image file's bytes from the working tree (rev empty),
// the index (rev ":") or a commit (rev = revision, e.g. HEAD or <hash>^).
// Only image types are served, under a CSP that forbids scripts, so an SVG
// opened directly cannot run code in the GUI's origin.
func (s *Server) handleBlob(w http.ResponseWriter, r *http.Request) {
	g := s.ctx(r)
	q := r.URL.Query()
	p, rev := q.Get("path"), q.Get("rev")
	ctype := imageType(p)
	if ctype == "" {
		jsonErr(w, 400, "image files only")
		return
	}
	var data []byte
	if rev == "" {
		top, err := g.topLevel()
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		f, err := repoFile(top, p)
		if err != nil {
			jsonErr(w, 400, err.Error())
			return
		}
		st, err := os.Stat(f)
		if err != nil || st.IsDir() {
			jsonErr(w, 404, "not found")
			return
		}
		if st.Size() > maxBlobSize {
			jsonErr(w, 413, "file too large")
			return
		}
		if data, err = os.ReadFile(f); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	} else {
		if rev != ":" && rejectOptionArgs(w, rev) {
			return
		}
		obj := rev + ":" + p
		if rev == ":" {
			obj = ":" + p
		}
		if n, err := g.run("cat-file", "-s", obj); err != nil {
			jsonErr(w, 404, "not found")
			return
		} else if sz, _ := strconv.ParseInt(n, 10, 64); sz > maxBlobSize {
			jsonErr(w, 413, "file too large")
			return
		}
		out, err := g.runRaw("cat-file", "blob", obj)
		if err != nil {
			jsonErr(w, 404, "not found")
			return
		}
		data = []byte(out)
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

var imageExts = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico", ".svg", ".avif"}

func imageType(p string) string {
	ext := strings.ToLower(path.Ext(p))
	for _, e := range imageExts {
		if ext == e {
			if ext == ".svg" {
				return "image/svg+xml"
			}
			if t := mime.TypeByExtension(ext); strings.HasPrefix(t, "image/") {
				return t
			}
			return "image/" + strings.TrimPrefix(ext, ".")
		}
	}
	return ""
}
