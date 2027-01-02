package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIOnlyRouting(t *testing.T) {
	s := testServer(t)
	for _, target := range []string{"/api", "/api/", "/probe", "/api/probe"} {
		r := httptest.NewRequest("GET", target, nil)
		r.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("%s must remain a JSON API: %d %s", target, w.Code, w.Body.String())
		}
	}
	for _, target := range []string{"/index.html", "/assets/app.js", "/api/not-found", "/api/auth/session"} {
		if w := call(s, "GET", target, "", nil, ""); w.Code != 404 {
			t.Fatalf("%s: %d", target, w.Code)
		}
	}
}
func TestRetiredManagementRoutes(t *testing.T) {
	s := testServer(t)
	cookie := &http.Cookie{Name: "numen_admin_session", Value: "retired"}
	for _, target := range []string{"/admin", "/admin/", "/admin/app.js", "/admin-api", "/admin-api/probe", "/admin-api/auth/login", "/admin-api/auth/session", "/admin-api/finance", "/admin-api/settings", "/admin-api/reload", "/admin-api/payments", "/admin-api/operations", "/admin-api/wallet-balance", "/admin-api/maintenance"} {
		for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS"} {
			w := call(s, method, target, "{}", cookie, "obsolete")
			if w.Code != 404 || w.Header().Get("Set-Cookie") != "" {
				t.Fatalf("%s %s: %d", method, target, w.Code)
			}
		}
	}
}
func TestPublicCORS(t *testing.T) {
	s := testServer(t)
	const frontend = "https://portal.test"
	s.origins.set(map[string]bool{frontend: true})
	request := func(method, origin, requested string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://api.test/api/probe", nil)
		r.Header.Set("Origin", origin)
		if requested != "" {
			r.Header.Set("Access-Control-Request-Method", requested)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	for _, method := range []string{"GET", "OPTIONS"} {
		w := request(method, frontend, "GET")
		if (method == "GET" && w.Code != 200) || (method == "OPTIONS" && w.Code != 204) || w.Header().Get("Access-Control-Allow-Origin") != frontend || w.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Fatalf("%s: %d %v", method, w.Code, w.Header())
		}
		if method == "OPTIONS" && (strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") || strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "PUT")) {
			t.Fatal("mutation advertised")
		}
	}
	if w := request("OPTIONS", "https://evil.test", "GET"); w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("untrusted origin")
	}
	if w := request("POST", frontend, ""); w.Code == 200 {
		t.Fatal("write allowed")
	}
}
func TestOriginConfiguration(t *testing.T) {
	for _, origin := range []string{"*", "https://*.test", "null", "https://user:pass@api.test", "https://api.test/path", "https://api.test?x=1", "https://api.test#fragment"} {
		if _, err := parseOrigins([]string{origin}); err == nil {
			t.Fatalf("accepted %q", origin)
		}
	}
	origins, err := parseOrigins([]string{"https://Portal.test/", "http://localhost:5173"})
	if err != nil || !origins["https://portal.test"] || !origins["http://localhost:5173"] {
		t.Fatal("valid origins rejected")
	}
}
