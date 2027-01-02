package numen

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHeadTransitionBurst(t *testing.T) {
	for _, err := range []error{errHeadChanged, errOldTask} {
		for n, ms := range []int{50, 100, 200, 500, 500} {
			if refreshDelay(err, n) != time.Duration(ms)*time.Millisecond {
				t.Fatal(n)
			}
		}
	}
	for _, err := range []error{nil, errors.New("offline")} {
		if refreshDelay(err, 0) != 500*time.Millisecond {
			t.Fatal("unexpected RPC burst")
		}
	}
	t.Setenv("NUMEN_MINING_RPC_FALLBACKS", "")
	var step atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method string }
		json.NewDecoder(r.Body).Decode(&req)
		i := step.Load()
		var out any
		switch req.Method {
		case "chain_getBlockHash":
			out = "0x" + strings.Repeat(string("aabb"[i]), 64)
		case "mining_getTask":
			out = task{PreHash: "0x" + strings.Repeat(string("1213"[i]), 64), Difficulty: "0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", Miner: address, Protocol: "poscan-v1"}
		default:
			t.Error(req.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{"id": 1, "jsonrpc": "2.0", "result": out})
	}))
	defer srv.Close()
	e := New()
	e.rpc = newRPC(srv.URL)
	e.poolAddress = address
	if _, err := e.refresh(); err != nil {
		t.Fatal(err)
	}
	old := e.cur
	step.Store(1)
	if _, err := e.refresh(); err != nil {
		t.Fatal(err)
	}
	step.Store(2)
	if changed, err := e.refresh(); !changed || !errors.Is(err, errOldTask) || e.WorkAvailable() {
		t.Fatal("published stale template", err)
	}
	step.Store(3)
	if changed, err := e.refresh(); !changed || err != nil || !e.cur.clean || e.jobLive(old) {
		t.Fatal("bad recovery", err)
	}
}
