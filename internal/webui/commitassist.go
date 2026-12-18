package webui

// Commit helpers for the Changes tab: message history, co-authors.

import (
	"net/http"
	"sort"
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
