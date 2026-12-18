package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testToken = "test-token"

func newTestServer(t *testing.T) *Server {
	t.Helper()
	s := NewServer(t.TempDir(), "", 7777)
	s.Token = testToken
	return s
}

type reqOpt func(*http.Request)

func withToken(r *http.Request) { r.Header.Set(TokenHeader, testToken) }
func withJSON(r *http.Request)  { r.Header.Set("Content-Type", "application/json") }
func withHeader(k, v string) reqOpt {
	return func(r *http.Request) { r.Header.Set(k, v) }
}

func do(t *testing.T, s *Server, method, target, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:7777"
	for _, o := range opts {
		o(r)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestDefaultBindIsLoopback(t *testing.T) {
	s := NewServer(t.TempDir(), "", 7777)
	if s.Host != DefaultHost || !s.IsLoopback() {
		t.Fatalf("default host = %q, want loopback %q", s.Host, DefaultHost)
	}
	if NewServer(t.TempDir(), "0.0.0.0", 7777).IsLoopback() {
		t.Fatal("0.0.0.0 must not be treated as loopback")
	}
}

func TestTokenIsRandom(t *testing.T) {
	a, b := NewToken(), NewToken()
	if len(a) != 64 || a == b {
		t.Fatalf("tokens must be 64 hex chars and unique: %q %q", a, b)
	}
}

func TestAuth(t *testing.T) {
	s := newTestServer(t)
	cookie := withHeader("Cookie", s.cookieName()+"="+testToken)

	cases := []struct {
		name string
		path string
		opts []reqOpt
		want int
	}{
		{"api without token", "/api/gez-commands", nil, http.StatusUnauthorized},
		{"page without token", "/", nil, http.StatusUnauthorized},
		{"wrong header token", "/api/gez-commands", []reqOpt{withHeader(TokenHeader, "nope")}, http.StatusUnauthorized},
		{"header token", "/api/gez-commands", []reqOpt{withToken}, http.StatusOK},
		{"cookie token", "/api/gez-commands", []reqOpt{cookie}, http.StatusOK},
		{"cookie of another port", "/api/gez-commands", []reqOpt{withHeader("Cookie", "gez_token_7778="+testToken)}, http.StatusUnauthorized},
		{"wrong query token", "/?token=nope", nil, http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := do(t, s, "GET", c.path, "", c.opts...).Code; got != c.want {
				t.Fatalf("status = %d, want %d", got, c.want)
			}
		})
	}
}

func TestTokenQueryExchangesForCookie(t *testing.T) {
	s := newTestServer(t)
	w := do(t, s, "GET", "/?token="+testToken, "")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("got %d Location=%q, want 303 to /", w.Code, w.Header().Get("Location"))
	}
	c := w.Result().Cookies()
	if len(c) != 1 || c[0].Name != s.cookieName() || c[0].Value != testToken ||
		!c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie: %+v", c)
	}
}

func TestHostHeaderDNSRebinding(t *testing.T) {
	s := newTestServer(t)
	for host, want := range map[string]int{
		"127.0.0.1:7777": http.StatusOK,
		"localhost:7777": http.StatusOK,
		"[::1]:7777":     http.StatusOK,
		"evil.com:7777":  http.StatusForbidden,
		"127.0.0.1:8888": http.StatusForbidden,
		"127.0.0.1":      http.StatusForbidden,
	} {
		got := do(t, s, "GET", "/api/gez-commands", "", withToken, func(r *http.Request) { r.Host = host }).Code
		if got != want {
			t.Errorf("Host %q: status = %d, want %d", host, got, want)
		}
	}
}

func TestHostCheckSkippedWhenBoundExternally(t *testing.T) {
	s := newTestServer(t)
	s.Host = "0.0.0.0"
	got := do(t, s, "GET", "/api/gez-commands", "", withToken, func(r *http.Request) { r.Host = "192.168.0.10:7777" }).Code
	if got != http.StatusOK {
		t.Fatalf("status = %d, want 200", got)
	}
}

func TestCSRF(t *testing.T) {
	s := newTestServer(t)
	// A builtin not on the list: passing the middleware yields 403 from the handler
	// with a distinct message, so nothing is executed in any case.
	body := `{"type":"builtin","args":["nope"]}`

	cases := []struct {
		name    string
		opts    []reqOpt
		want    int
		wantMsg string
	}{
		{"cross-origin", []reqOpt{withToken, withJSON, withHeader("Origin", "http://evil.com")}, 403, "cross-origin"},
		{"same-site other port", []reqOpt{withToken, withJSON, withHeader("Sec-Fetch-Site", "same-site")}, 403, "cross-origin"},
		{"cross-site fetch", []reqOpt{withToken, withJSON, withHeader("Sec-Fetch-Site", "cross-site")}, 403, "cross-origin"},
		{"text/plain", []reqOpt{withToken, withHeader("Content-Type", "text/plain")}, 415, "application/json"},
		{"form", []reqOpt{withToken, withHeader("Content-Type", "application/x-www-form-urlencoded")}, 415, "application/json"},
		{"no token", []reqOpt{withJSON, withHeader("Origin", "http://127.0.0.1:7777")}, 401, "unauthorized"},
		{"same origin ok", []reqOpt{withToken, withJSON, withHeader("Origin", "http://127.0.0.1:7777"), withHeader("Sec-Fetch-Site", "same-origin")}, 403, "builtin command not allowed"},
		{"json with charset ok", []reqOpt{withToken, withHeader("Content-Type", "application/json; charset=utf-8")}, 403, "builtin command not allowed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := do(t, s, "POST", "/api/run", body, c.opts...)
			if w.Code != c.want || !strings.Contains(w.Body.String(), c.wantMsg) {
				t.Fatalf("got %d %s, want %d containing %q", w.Code, w.Body.String(), c.want, c.wantMsg)
			}
		})
	}
}

func TestSecurityHeaders(t *testing.T) {
	s := newTestServer(t)
	w := do(t, s, "GET", "/api/gez-commands", "", withToken)
	for _, h := range []string{"Content-Security-Policy", "X-Frame-Options", "X-Content-Type-Options", "Referrer-Policy"} {
		if w.Header().Get(h) == "" {
			t.Errorf("missing header %s", h)
		}
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("Access-Control-Allow-Origin must not be set")
	}
}

func TestRunRejectsArbitraryCommands(t *testing.T) {
	s := newTestServer(t)
	for _, body := range []string{
		`{"type":"shell","cmd":"echo pwned"}`,
		`{"type":"git","args":["config","core.pager","sh"]}`,
		`{"type":"builtin","args":[]}`,
		`{"type":"builtin","args":["doctor","--extra"]}`,
		`{"type":"builtin","args":["flow","init","x"]}`,
	} {
		w := do(t, s, "POST", "/api/run", body, withToken, withJSON)
		if w.Code < 400 {
			t.Errorf("%s: status = %d, want rejection", body, w.Code)
		}
	}
}

func TestAllowedBuiltins(t *testing.T) {
	if !isAllowedBuiltin([]string{"flow", "init"}) || !isAllowedBuiltin([]string{"doctor"}) {
		t.Fatal("listed commands must be allowed")
	}
	if isAllowedBuiltin(nil) || isAllowedBuiltin([]string{}) || isAllowedBuiltin([]string{"rm"}) {
		t.Fatal("unlisted commands must be rejected")
	}
}

func TestBrowseRoot(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inside")
	outside := t.TempDir()
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}

	s := newTestServer(t)
	s.BrowseRoot = root

	allowed := []string{root, inside}
	denied := []string{outside, filepath.Join(root, ".."), filepath.Join(inside, "..", "..")}

	link := filepath.Join(root, "escape")
	if err := os.Symlink(outside, link); err == nil {
		denied = append(denied, link)
	}

	for _, p := range allowed {
		if !s.withinBrowseRoot(p) {
			t.Errorf("%s should be inside root", p)
		}
	}
	for _, p := range denied {
		if s.withinBrowseRoot(p) {
			t.Errorf("%s should be outside root", p)
		}
		w := do(t, s, "GET", "/api/browse?path="+p, "", withToken)
		if w.Code != http.StatusForbidden {
			t.Errorf("browse %s: status = %d, want 403", p, w.Code)
		}
	}

	if w := do(t, s, "GET", "/api/browse?path="+inside, "", withToken); w.Code != http.StatusOK {
		t.Errorf("browse inside: status = %d, want 200", w.Code)
	}

	s.BrowseRoot = ""
	if !s.withinBrowseRoot(outside) {
		t.Error("no root set: everything is allowed")
	}
}

// TestRejectsOptionInjection sends option-like values ("--output=...") where
// handlers expect a ref; git must never receive them.
func TestRejectsOptionInjection(t *testing.T) {
	s := newTestServer(t)
	const evil = "--output=/tmp/pwned"
	cases := []struct{ method, path, body string }{
		{"GET", "/api/commits?branch=" + evil, ""},
		{"GET", "/api/commits?n=" + evil, ""},
		{"GET", "/api/file/log?path=a.go&n=" + evil, ""},
		{"GET", "/api/diff?hash=" + evil, ""},
		{"GET", "/api/diff/stat?hash=" + evil, ""},
		{"GET", "/api/commit/--output=pwned", ""},
		{"GET", "/api/stash/show?ref=" + evil, ""},
		{"POST", "/api/branch/switch", `{"name":"` + evil + `"}`},
		{"POST", "/api/branch/create", `{"name":"` + evil + `"}`},
		{"DELETE", "/api/branch", `{"name":"` + evil + `"}`},
		{"POST", "/api/branch/rename", `{"old":"main","new":"` + evil + `"}`},
		{"POST", "/api/branch/from-commit", `{"name":"x","hash":"` + evil + `"}`},
		{"POST", "/api/stash/pop", `{"ref":"` + evil + `"}`},
		{"POST", "/api/stash/drop", `{"ref":"` + evil + `"}`},
		{"POST", "/api/tag", `{"name":"v1","hash":"` + evil + `"}`},
		{"DELETE", "/api/tag", `{"name":"` + evil + `"}`},
		{"POST", "/api/tag/push", `{"name":"` + evil + `"}`},
		{"POST", "/api/cherry-pick", `{"hash":"` + evil + `"}`},
		{"POST", "/api/revert", `{"hash":"` + evil + `"}`},
		{"POST", "/api/reset-to", `{"hash":"` + evil + `","mode":"hard"}`},
		{"POST", "/api/merge", `{"branch":"` + evil + `"}`},
		{"POST", "/api/rebase", `{"onto":"` + evil + `"}`},
	}
	for _, c := range cases {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			w := do(t, s, c.method, c.path, c.body, withToken, withJSON)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d (%s), want 400", w.Code, w.Body.String())
			}
		})
	}
}
