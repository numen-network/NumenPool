package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/storage"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDashboardAssetsAndPrivacy(t *testing.T) {
	s := testServer(t)
	for path, contentType := range map[string]string{"/dashboard/": "text/html", "/dashboard/style.css": "text/css", "/dashboard/app.js": "text/javascript", "/dashboard/numen-logo.svg": "image/svg+xml"} {
		w := call(s, "GET", path, "", nil, "")
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), contentType) || !strings.Contains(w.Header().Get("Content-Security-Policy"), "connect-src 'self'") || w.Body.Len() == 0 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Header())
		}
		if h := call(s, "HEAD", path, "", nil, ""); h.Code != 200 || h.Body.Len() != 0 {
			t.Fatalf("HEAD %s", path)
		}
	}
	logo := call(s, "GET", "/dashboard/numen-logo.svg", "", nil, "")
	if logo.Code != 200 || fmt.Sprintf("%x", sha256.Sum256(logo.Body.Bytes())) != "06409d64c2458f370c7ccfe3334f5f76542915a885136b13adf3c92ed295aa7d" {
		t.Fatal("Numen logo bytes changed")
	}
	html := call(s, "GET", "/dashboard/", "", nil, "").Body.Bytes()
	if !bytes.Contains(html, []byte(`rel="icon" type="image/svg+xml" href="/dashboard/numen-logo.svg"`)) || !bytes.Contains(html, []byte(`src="/dashboard/numen-logo.svg"`)) {
		t.Fatal("missing Numen branding")
	}
	if w := call(s, "GET", "/dashboard", "", nil, ""); w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != "/dashboard/" {
		t.Fatal("missing redirect")
	}
	if w := call(s, "POST", "/dashboard/", "", nil, ""); w.Code != 405 {
		t.Fatal("dashboard is not read-only")
	}
	if w := call(s, "GET", "/dashboard/secret.json", "", nil, ""); w.Code != 404 {
		t.Fatal("unexpected asset")
	}
	if w := call(s, "GET", "/api/pool", "", nil, ""); w.Code != 503 {
		t.Fatal("missing storage must not report zero rates")
	}
}
func TestHistoryAPIAndActiveRigLookup(t *testing.T) {
	s := testServer(t)
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	host, p, _ := net.SplitHostPort(mr.Addr())
	port, _ := strconv.Atoi(p)
	db := storage.NewStorage("T", &config.RedisOptions{Network: "tcp", Host: host, Port: port})
	s.storage = db
	end := time.Now().Unix() / 60 * 60
	if err := db.ZAdd(context.Background(), "T:pool:shares", &redis.Z{Score: float64(end - 1), Member: "6000:1"}).Err(); err != nil {
		t.Fatal(err)
	}
	s.SetHashrate(2, "H/s")
	w := call(s, "GET", "/api/pool/history?window=1h", "", nil, "")
	var history historyResponse
	if err := json.Unmarshal(w.Body.Bytes(), &history); err != nil || w.Code != 200 || len(history.Points) != 60 || history.Points[59].Hashrate != 200 || history.BucketSeconds != 60 {
		t.Fatalf("history: %s", w.Body.String())
	}
	for _, window := range []string{"6h", "24h", "7d", "30d", "90d"} {
		w = call(s, "GET", "/api/pool/history?window="+window, "", nil, "")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	if w := call(s, "GET", "/api/pool/history?window=1y", "", nil, ""); w.Code != 400 {
		t.Fatal("bad range")
	}
	s.SetActiveRigs(func(wallet string) []string {
		if wallet == "alice" {
			return []string{"active-rig"}
		}
		return []string{}
	})
	w = call(s, "GET", "/api/miner/alice", "", nil, "")
	if !strings.Contains(w.Body.String(), `"activeRigs":["active-rig"]`) {
		t.Fatal(w.Body.String())
	}
	w = call(s, "GET", "/api/miner/bob", "", nil, "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "active-rig") || !strings.Contains(w.Body.String(), `"activeRigs":[]`) {
		t.Fatal(w.Body.String())
	}
	w = call(s, "GET", "/api/pool", "", nil, "")
	if strings.Contains(w.Body.String(), "active-rig") {
		t.Fatal("public pool leaked worker")
	}
}
