package webui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// TokenHeader lets non-browser clients (scripts, curl) authenticate.
const TokenHeader = "X-Gez-Token"

// tokenQuery is the URL parameter the launcher passes the token in. The first
// request carrying it is exchanged for a cookie and redirected to a clean URL.
const tokenQuery = "token"

// NewToken returns a random 256-bit session token, hex-encoded.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("gez: cannot read random bytes: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// cookieName is per port: browsers share cookies across ports of one host,
// so two gez servers on different ports must not overwrite each other's token.
func (s *Server) cookieName() string {
	return "gez_token_" + strconv.Itoa(s.Port)
}

// URL returns the address to open in a browser, token included.
func (s *Server) URL(host string) string {
	return "http://" + net.JoinHostPort(host, strconv.Itoa(s.Port)) + "/?" + tokenQuery + "=" + s.Token
}

// withSecurity wraps h with the checks every request must pass:
//
//  1. Host header names this server (blocks DNS rebinding) — loopback binds only
//  2. Origin / Sec-Fetch-Site is same-origin for state-changing requests (blocks CSRF)
//  3. state-changing /api requests are application/json (no CORS-simple requests)
//  4. a valid session token, from cookie or X-Gez-Token header
//
// It also sets security response headers on every response.
func (s *Server) withSecurity(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)

		if !s.hostAllowed(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}

		unsafe := !isSafeMethod(r.Method)
		if unsafe && !sameOrigin(r) {
			jsonErr(w, http.StatusForbidden, "cross-origin request blocked")
			return
		}
		if unsafe && strings.HasPrefix(r.URL.Path, "/api/") && !isJSON(r) {
			jsonErr(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}

		// Token in the URL: set the cookie, then redirect so the token does not
		// stay in the address bar or browser history.
		if q := r.URL.Query().Get(tokenQuery); q != "" && r.Method == http.MethodGet {
			if !s.tokenMatches(q) {
				s.unauthorized(w, r)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     s.cookieName(),
				Value:    s.Token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
			clean := *r.URL
			qs := clean.Query()
			qs.Del(tokenQuery)
			clean.RawQuery = qs.Encode()
			http.Redirect(w, r, clean.RequestURI(), http.StatusSeeOther)
			return
		}

		if !s.authorized(r) {
			s.unauthorized(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) authorized(r *http.Request) bool {
	if t := r.Header.Get(TokenHeader); t != "" {
		return s.tokenMatches(t)
	}
	if c, err := r.Cookie(s.cookieName()); err == nil {
		return s.tokenMatches(c.Value)
	}
	return false
}

func (s *Server) tokenMatches(t string) bool {
	return s.Token != "" && subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) == 1
}

func (s *Server) unauthorized(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		jsonErr(w, http.StatusUnauthorized, "unauthorized: open the URL printed in the terminal")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	w.Write([]byte(unauthorizedHTML))
}

// hostAllowed accepts only this server's own names when bound to loopback.
// With --host set to another address, the Host header is whatever name clients
// used for this machine, so the token alone authenticates.
func (s *Server) hostAllowed(hostHeader string) bool {
	if !s.IsLoopback() {
		return true
	}
	host, port, err := net.SplitHostPort(hostHeader)
	if err != nil || port != strconv.Itoa(s.Port) {
		return false
	}
	return IsLoopbackHost(host)
}

func isSafeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// sameOrigin rejects requests a browser marks as coming from another site.
// Clients that send neither header (curl, scripts) are not browsers and are
// left to the token check.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return origin == "http://"+r.Host
}

func isJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

func setSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy",
		"default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; "+
			"img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}

const unauthorizedHTML = `<!DOCTYPE html>
<html lang="ko"><head><meta charset="utf-8"><title>gez — 인증 필요</title>
<style>body{font-family:system-ui,sans-serif;background:#0d1117;color:#c9d1d9;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
.box{max-width:460px;padding:28px;border:1px solid #30363d;border-radius:10px;background:#161b22}
code{background:#0d1117;padding:2px 6px;border-radius:4px}</style></head>
<body><div class="box"><h2>🔒 인증이 필요합니다</h2>
<p>gez를 실행한 터미널에 출력된 <code>http://127.0.0.1:…/?token=…</code> 주소로 접속하세요.</p>
<p>gez를 다시 실행하면 새 토큰이 발급됩니다.</p></div></body></html>`
