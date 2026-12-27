package api

import (
	"bytes"
	"embed"
	"encoding/json"
	"html"
	"image/png"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// Static assets are compiled into the Go executable, eliminating Node/npm,
// independent web servers, cross-origin calls and filesystem deployment paths.
//
//go:embed dashboard/index.html dashboard/style.css dashboard/app.js dashboard/numen-logo.svg
var dashboardFiles embed.FS

func (s *Server) brandName() string {
	if c := s.apiConfig(); c != nil && strings.TrimSpace(c.PoolName) != "" {
		return strings.TrimSpace(c.PoolName)
	}
	return "Numen Pool"
}
func (s *Server) brandLogo() []byte {
	c := s.apiConfig()
	if c == nil || c.PoolLogo == "" {
		return nil
	}
	f, err := os.Open(c.PoolLogo)
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 2*1024*1024+1))
	if err != nil || len(raw) > 2*1024*1024 {
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return nil
	}
	return out.Bytes()
}
func (s *Server) serveDashboard(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/branding" && r.URL.Path != "/dashboard/logo.png" && r.URL.Path != "/dashboard" && r.URL.Path != "/dashboard/" && r.URL.Path != "/dashboard/style.css" && r.URL.Path != "/dashboard/app.js" && r.URL.Path != "/dashboard/numen-logo.svg" {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		apiError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or HEAD.")
		return true
	}
	if r.URL.Path == "/dashboard" {
		http.Redirect(w, r, "/dashboard/", http.StatusPermanentRedirect)
		return true
	}
	if r.URL.Path == "/api/branding" {
		logo := "/dashboard/numen-logo.svg"
		if s.brandLogo() != nil {
			logo = "/dashboard/logo.png"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Method != http.MethodHead {
			branding := map[string]string{"name": s.brandName(), "logo": logo}
			if c := s.apiConfig(); c != nil {
				branding["operatorContact"] = c.OperatorContact
				branding["noticeText"] = c.NoticeText
				branding["privacyText"] = c.PrivacyText
				branding["miningText"] = c.MiningText
				branding["disclaimerText"] = c.DisclaimerText
			}
			if c := s.apiConfig(); c != nil && c.PublicHost != "" {
				branding["publicHost"] = c.PublicHost
			}
			if rates, ok := s.publicConfig()["feeRates"].(map[string]uint32); ok {
				branding["poolFeePercent"] = strconv.FormatFloat(float64(rates["poolBps"])/100, 'f', -1, 64)
				branding["soloFeePercent"] = strconv.FormatFloat(float64(rates["soloBps"])/100, 'f', -1, 64)
			}
			if v, ok := s.publicConfig()["payoutIntervalSeconds"].(int); ok {
				branding["payoutIntervalSeconds"] = strconv.Itoa(v)
			}
			_ = json.NewEncoder(w).Encode(branding)
		}
		return true
	}
	if r.URL.Path == "/dashboard/logo.png" {
		body := s.brandLogo()
		if body == nil {
			http.NotFound(w, r)
			return true
		}
		w.Header().Set("Content-Type", "image/png")
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
		return true
	}
	file, contentType := "index.html", "text/html; charset=utf-8"
	switch r.URL.Path {
	case "/dashboard/style.css":
		file, contentType = "style.css", "text/css; charset=utf-8"
	case "/dashboard/app.js":
		file, contentType = "app.js", "text/javascript; charset=utf-8"
	case "/dashboard/numen-logo.svg":
		file, contentType = "numen-logo.svg", "image/svg+xml"
	}
	body, err := dashboardFiles.ReadFile("dashboard/" + file)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "dashboard_unavailable", "Dashboard is unavailable.")
		return true
	}
	if file == "index.html" {
		body = bytes.ReplaceAll(body, []byte("Numen Pool"), []byte(html.EscapeString(s.brandName())))
		if s.brandLogo() != nil {
			body = bytes.ReplaceAll(body, []byte("/dashboard/numen-logo.svg"), []byte("/dashboard/logo.png"))
			body = bytes.ReplaceAll(body, []byte("image/svg+xml"), []byte("image/png"))
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return true
	}
	_, _ = w.Write(body)
	return true
}
