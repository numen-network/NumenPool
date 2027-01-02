package api

import (
	"encoding/json"
	"github.com/numen-network/numen-pool/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	s, err := NewServer(&config.Options{API: &config.APIOptions{
		Host: "127.0.0.1", Port: 20000,
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.RegisterFunc("/probe", func(w http.ResponseWriter, r *http.Request) { jsonResponse(w, 200, map[string]bool{"ok": true}) })
	return s
}

func call(s *Server, method, target, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://pool.test"+target, strings.NewReader(body))
	r.Header.Set("Origin", "https://pool.test")
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if csrf != "" {
		r.Header.Set("X-CSRF-Token", csrf)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestConfigurationRedaction(t *testing.T) {
	s := testServer(t)
	for _, target := range []string{"/config/api", "/api/config/api"} {
		w := call(s, "GET", target, "", nil, "")
		var data map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		if len(data) != 2 || data["host"] != "127.0.0.1" || data["port"] != float64(20000) {
			t.Fatalf("private configuration leaked: %s", w.Body.String())
		}
	}
	// Every instance owns its handler; multiple pools/tests do not mutate DefaultServeMux.
	if _, err := NewServer(&config.Options{API: &config.APIOptions{}}, nil); err != nil {
		t.Fatal(err)
	}
	for _, options := range []*config.APIOptions{
		{TLS: &config.TLSServerOptions{}},
		{AllowedOrigins: []string{"*"}},
	} {
		if _, err := NewServer(&config.Options{API: options}, nil); err == nil {
			t.Fatalf("invalid config accepted: %+v", options)
		}
	}
}
