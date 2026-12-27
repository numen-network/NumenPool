package api

import (
	"embed"
	"net/http"
)

//go:embed dashboard/admin.html dashboard/admin.js
var adminFiles embed.FS

func (s *Server) serveAdminPage(w http.ResponseWriter, r *http.Request) bool {
	var file, kind string
	switch r.URL.Path {
	case "/admin", "/admin/":
		file, kind = "admin.html", "text/html; charset=utf-8"
	case "/admin/app.js":
		file, kind = "admin.js", "text/javascript; charset=utf-8"
	default:
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(405)
		return true
	}
	a := s.admin()
	if a == nil || !a.secureTransport(r) {
		apiError(w, 403, "admin_unavailable", "Configure administrator and use HTTPS or local SSH tunnel.")
		return true
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.Header().Set("Content-Type", kind)
	body, err := adminFiles.ReadFile("dashboard/" + file)
	if err != nil {
		w.WriteHeader(500)
		return true
	}
	if r.Method == http.MethodGet {
		_, _ = w.Write(body)
	}
	return true
}
