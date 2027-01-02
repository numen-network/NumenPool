package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestPoolDirectory(t *testing.T) {
	s := testServer(t)
	options := *s.apiConfig()
	options.PoolName = "3DPool"
	s.apiConf.Store(&options)

	for path, contentType := range map[string]string{
		"/": "text/html", "/directory/style.css": "text/css", "/directory/app.js": "text/javascript",
		"/directory/logos/nitopool.webp":    "image/webp",
		"/directory/logos/ninjaraider.webp": "image/webp",
		"/directory/logos/axehub.webp":      "image/webp",
		"/directory/logos/rplant.webp":      "image/webp",
		"/directory/logos/diffpool.svg":     "image/svg+xml",
		"/directory/logos/pouncepool.svg":   "image/svg+xml",
	} {
		w := call(s, "GET", path, "", nil, "")
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), contentType) || w.Body.Len() == 0 {
			t.Fatalf("asset %s: %d %s", path, w.Code, w.Header())
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "connect-src 'none'") ||
			w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("missing directory security policy for %s", path)
		}
		h := call(s, "HEAD", path, "", nil, "")
		if h.Code != http.StatusOK || h.Body.Len() != 0 {
			t.Fatalf("HEAD %s: %d %q", path, h.Code, h.Body.String())
		}
		p := call(s, "POST", path, "", nil, "")
		if p.Code != http.StatusMethodNotAllowed || p.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("POST %s: %d", path, p.Code)
		}
	}

	body := call(s, "GET", "/", "", nil, "").Body.String()
	if strings.Count(body, `<article class="pool-card`) != 7 || strings.Contains(body, "<!--LOCAL_") {
		t.Fatal("missing cards or unrendered placeholders")
	}
	for _, term := range []string{`class="fee"`, `class="minimum"`, `class="payment"`, `<nav aria-label="Main navigation">`, `class="local-pool"`, "Minimums in NUMN"} {
		if strings.Contains(body, term) {
			t.Fatalf("removed directory element still present: %s", term)
		}
	}
	if !strings.Contains(body, "Numen Network does not officially endorse or recommend any mining pool.") ||
		!strings.Contains(body, "Listed pools are independently operated by community members") {
		t.Fatal("missing neutral community pool notice")
	}
	if strings.Count(body, `<th scope="col">Mining mode</th>`) != 7 ||
		strings.Count(body, `<th scope="col">Reward method</th>`) != 7 {
		t.Fatal("missing pool mode or reward method columns")
	}
	previous := -1
	for _, name := range []string{"3DPool", "NitoPool", "ninjaraider.com", "PouncePool by HashPounce", "AxeHub Pool", "DiffPool", "Rplant"} {
		index := strings.Index(body, ">"+name+"</strong>")
		if index <= previous {
			t.Fatalf("missing or incorrectly ordered pool: %s", name)
		}
		previous = index
	}
	for _, href := range []string{
		"/dashboard/",
		"https://miner.numen-network.org/",
		"https://github.com/numen-network/numen-desktop-miner/releases",
		"https://github.com/numen-network/numen-miner/releases",
		"https://pool.nitopool.online/pools/numenpplnsbf",
		"https://ninjaraider.com/numen-pplns",
		"https://pool.hashpounce.com/",
		"https://pool.axehub.app/coin/numen",
		"https://diffpool.xyz/numen/",
		"https://pool.rplant.xyz/",
		"https://explorer.numen-network.org/account/nu4bdzFjpoSdj4izaU38jvDow1VSDyJpfMA6TVtF8rZ9R843z",
		"https://explorer.numen-network.org/account/nu43yMMYs9qHTTy3DWhk5PMSL7Lhjpz8LQHX9amn23YsMfakW",
		"https://explorer.numen-network.org/account/nu327rmGPkjwfAHWQPB8R87bbnDYbzeX5YK1h7QMfGnq9WWpS",
		"https://explorer.numen-network.org/account/nu2kWWfLVQVCtv4UY2BGaom2Y1ayq6PM66yXZ9bSrfoob4DuJ",
		"https://explorer.numen-network.org/account/nu5b3y2qZpqVAh24LtdhGFoaudDWKuJpMnLRZ1hprP1aHwuW5",
		"https://explorer.numen-network.org/account/nu5EbwsyifZXZyLwWu7RMz8LuQz6x2iXvfL1BgUZiGXBpLJsy",
		"https://explorer.numen-network.org/account/nu5YieGaEUMHVmjWezN88ovee5cdA7S8RC71gjsxaoDDv4W6s",
	} {
		if !strings.Contains(body, `href="`+href+`"`) {
			t.Fatalf("missing pool link: %s", href)
		}
	}
	if strings.Count(body, `target="_blank"`) != strings.Count(body, `rel="noopener noreferrer"`) {
		t.Fatal("external tab links must be isolated")
	}

	for _, path := range []string{"/api", "/api/", "/probe", "/api/probe"} {
		w := call(s, "GET", path, "", nil, "")
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("JSON route changed %s: %d", path, w.Code)
		}
	}
	if w := call(s, "GET", "/directory/private.json", "", nil, ""); w.Code != http.StatusNotFound {
		t.Fatal("unexpected directory asset")
	}
	if w := call(s, "GET", "/admin-api/probe", "", nil, ""); w.Code != http.StatusNotFound {
		t.Fatal("retired management API reachable")
	}
	if w := call(s, "GET", "/dashboard/", "", nil, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `href="/">All pools</a>`) {
		t.Fatal("dashboard or return link missing")
	}
}

func TestPoolDirectoryEscapesConfiguredName(t *testing.T) {
	s := testServer(t)
	options := *s.apiConfig()
	options.PoolName = `<script>alert("x")</script>`
	s.apiConf.Store(&options)
	body := call(s, "GET", "/", "", nil, "").Body.String()
	if strings.Contains(body, options.PoolName) || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("operator-controlled name was not escaped")
	}
	if strings.Contains(body, `>3D</span>`) || strings.Contains(body, "nu43yMMYs9qHTTy3DWhk5PMSL7Lhjpz8LQHX9amn23YsMfakW") {
		t.Fatal("other operators must not inherit 3DPool's monogram or account")
	}
}
