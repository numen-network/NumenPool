package numen

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/storage"
	"github.com/numen-network/numen-pool/stratum"
	"github.com/numen-network/numen-pool/types"
)

func TestLoopbackStratumWithCanonicalVerifier(t *testing.T) {
	verifier := os.Getenv("NUMEN_VERIFIER_TEST")
	if verifier == "" {
		t.Skip("compiled verifier required")
	}
	pre := strings.Repeat("1", 64)
	head := "0x" + strings.Repeat("a", 64)
	var offline, advanced atomic.Bool
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			http.Error(w, "offline", 503)
			return
		}
		var req struct {
			Method string
			Params []any
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var out any
		currentHead, currentPre := head, pre
		if advanced.Load() {
			currentHead = "0x" + strings.Repeat("b", 64)
			currentPre = strings.Repeat("2", 64)
		}
		switch req.Method {
		case "chain_getBlockHash":
			if len(req.Params) > 0 {
				out = "0x" + genesis
			} else {
				out = currentHead
			}
		case "mining_getTask":
			out = task{PreHash: "0x" + currentPre, Difficulty: "0xffffffffffffffff", Miner: address, Protocol: "poscan-v1"}
		default:
			t.Errorf("unexpected RPC %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": out})
	}))
	defer rpc.Close()
	mr := miniredis.RunT(t)
	hp := mr.Port()
	redisPort, _ := strconv.Atoi(hp)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	o := &config.Options{DisablePayment: true, Coin: &config.CoinOptions{Name: "Numen", Symbol: "NUMN"}, PoolAddress: &config.Recipient{Address: address}, Numen: &config.NumenOptions{NodeRPC: rpc.URL, GenesisHash: genesis, Verifier: verifier, Journal: filepath.Join(t.TempDir(), "journal.jsonl"), VerifierWorkers: 1}, Ports: map[int]*config.PortOptions{port: {Diff: 1}}, Banning: &config.BanningOptions{Time: 600, InvalidPercent: 50, CheckThreshold: 1000, PurgeInterval: 30}, ConnectionTimeout: 20, Storage: &config.RedisOptions{Network: "tcp", Host: "127.0.0.1", Port: redisPort}}
	e := New()
	if err := e.Init(o); err != nil {
		t.Fatal(err)
	}
	db := storage.NewStorage("Numen", o.Storage)
	srv := stratum.NewStratumServer(o, bans.NewBanningManager(o.Banning))
	srv.Engine = e
	srv.DB = db
	if got := srv.Init(); len(got) != 1 {
		t.Fatal(got)
	}
	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	reader := bufio.NewReader(conn)
	send := func(id int, method string, p []any) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": p})
		if _, err := conn.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err = json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	send(0, "mining.subscribe", []any{"numen-miner/1.0.0"})
	sub := read()["result"].([]any)
	extra := sub[1].(string)
	if len(extra) != 16 || sub[2].(float64) != 24 {
		t.Fatal(sub)
	}
	send(1, "mining.authorize", []any{address + ".rig", "x"})
	if read()["result"] != true {
		t.Fatal("authorization failed")
	}
	diff := read()
	if diff["method"] != "mining.set_difficulty" || diff["params"].([]any)[0].(float64) != 1 {
		t.Fatal(diff)
	}
	notify := read()
	p := notify["params"].([]any)
	if notify["method"] != "mining.notify" || p[1] != "0x"+pre || p[2] != true {
		t.Fatal(notify)
	}
	nonce := extra + strings.Repeat("0", 48)
	work, err := e.verify(context.Background(), pre, nonce)
	if err != nil {
		t.Fatal(err)
	}
	send(2, "mining.submit", []any{address + ".rig", p[0], nonce, work})
	if read()["result"] != true {
		t.Fatal("valid share rejected")
	}
	send(3, "mining.submit", []any{address + ".rig", p[0], nonce, work})
	if read()["result"] != false {
		t.Fatal("duplicate accepted")
	}
	timeout := time.Now().Add(2 * time.Second)
	for time.Now().Before(timeout) {
		if mr.HGet("Numen:pool", "validShares") == "1" && mr.HGet("Numen:pool", "invalidShares") == "1" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if mr.HGet("Numen:pool", "validShares") != "1" || mr.HGet("Numen:pool", "invalidShares") != "1" {
		t.Fatalf("Redis accounting mismatch: valid=%s invalid=%s", mr.HGet("Numen:pool", "validShares"), mr.HGet("Numen:pool", "invalidShares"))
	}
	// No new work during suspension, no ban or credits for old work.
	offline.Store(true)
	wait := func(available bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for e.WorkAvailable() != available && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if e.WorkAvailable() != available {
			t.Fatal("work availability did not change")
		}
	}
	wait(false)
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	send(4, "mining.submit", []any{address + ".rig", p[0], nonce, work})
	if got := read(); got["result"] != false || got["error"].(map[string]any)["code"] != float64(types.ErrNodeUnavailable) {
		t.Fatal("offline share verdict", got)
	}
	if _, _, count := srv.ActiveEngineCounts(); count != 1 {
		t.Fatal("session disconnected")
	}
	advanced.Store(true)
	offline.Store(false)
	wait(true)
	if msg := read(); msg["method"] != "mining.set_difficulty" {
		t.Fatal(msg)
	}
	newNotify := read()
	newP := newNotify["params"].([]any)
	if newNotify["method"] != "mining.notify" || newP[0] == p[0] || newP[2] != true {
		t.Fatal("fresh clean job missing", newNotify)
	}
	send(5, "mining.submit", []any{address + ".rig", p[0], nonce, work})
	if got := read(); got["result"] != false || got["error"].(map[string]any)["code"] != float64(types.ErrStaleJob) {
		t.Fatal("old head share credited", got)
	}
	freshWork, err := e.verify(context.Background(), strings.Repeat("2", 64), nonce)
	if err != nil {
		t.Fatal(err)
	}
	send(6, "mining.submit", []any{address + ".rig", newP[0], nonce, freshWork})
	if got := read(); got["result"] != true {
		t.Fatal("fresh share failed on original socket", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && mr.HGet("Numen:pool", "validShares") != "2" {
		time.Sleep(20 * time.Millisecond)
	}
	for field, want := range map[string]string{"validShares": "2", "invalidShares": "1", "unavailableShares": "1", "staleShares": "1"} {
		if got := mr.HGet("Numen:pool", field); got != want {
			t.Fatalf("%s = %s, want %s", field, got, want)
		}
	}
}
