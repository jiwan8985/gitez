package webui

// Commit helpers for the Changes tab: message history, co-authors, commit
// signing settings.

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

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
