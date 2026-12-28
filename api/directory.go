package api

import (
	"bytes"
	"embed"
	"html"
	"net/http"
	"strings"
)

// The public directory is independent of mining and payout state. Its static
// assets are embedded in the executable, just like the existing dashboard.
//
//go:embed directory/index.html directory/style.css directory/app.js directory/logos/*.webp directory/logos/*.svg
var directoryFiles embed.FS

func (s *Server) serveDirectory(w http.ResponseWriter, r *http.Request) bool {
	var file, contentType string
	switch r.URL.Path {
	case "/":
		file, contentType = "index.html", "text/html; charset=utf-8"
	case "/directory/style.css":
		file, contentType = "style.css", "text/css; charset=utf-8"
	case "/directory/app.js":
		file, contentType = "app.js", "text/javascript; charset=utf-8"
	case "/directory/logos/nitopool.webp", "/directory/logos/ninjaraider.webp", "/directory/logos/axehub.webp", "/directory/logos/rplant.webp":
		file, contentType = strings.TrimPrefix(r.URL.Path, "/directory/"), "image/webp"
	case "/directory/logos/diffpool.svg", "/directory/logos/pouncepool.svg":
		file, contentType = strings.TrimPrefix(r.URL.Path, "/directory/"), "image/svg+xml"
	default:
		return false
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		apiError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or HEAD.")
		return true
	}

	body, err := directoryFiles.ReadFile("directory/" + file)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "directory_unavailable", "Pool directory is unavailable.")
		return true
	}

	if file == "index.html" {
		name := s.brandName()
		is3DPool := strings.EqualFold(name, "3DPool")
		host, logo := "Local dashboard", `<span class="local-mark">N</span>`
		if is3DPool {
			host, logo = "pool.numen-network.org", `<span class="local-mark">3D</span>`
		} else if c := s.apiConfig(); c != nil && c.PublicHost != "" {
			host = c.PublicHost
		}
		if s.brandLogo() != nil {
			logo = `<img src="/dashboard/logo.png" alt="" width="48" height="48">`
		}
		// Only the named 3DPool installation should display its published account.
		const accountStart, accountEnd = "<!--LOCAL_ACCOUNT_START-->", "<!--LOCAL_ACCOUNT_END-->"
		if !is3DPool {
			if start, end := bytes.Index(body, []byte(accountStart)), bytes.Index(body, []byte(accountEnd)); start >= 0 && end >= start {
				body = bytes.ReplaceAll(body, body[start:end+len(accountEnd)], []byte(`<span class="account-unlisted">Not listed</span>`))
			}
		}
		body = []byte(strings.NewReplacer(
			"<!--LOCAL_POOL_NAME-->", html.EscapeString(name),
			"<!--LOCAL_POOL_LOGO-->", logo,
			"<!--LOCAL_POOL_HOST-->", html.EscapeString(host),
			accountStart, "",
			accountEnd, "",
		).Replace(string(body)))
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return true
	}
	_, _ = w.Write(body)
	return true
}
