package numen

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/numen-network/numen-pool/engine"
)

func TestNetworkSample(t *testing.T) {
	now := time.Now()
	head, old, genesis := "0x"+strings.Repeat("ab", 32), "0x"+strings.Repeat("cd", 32), "0x"+strings.Repeat("ef", 32)
	stale := false
	timestamp := func(ms uint64) string {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], ms)
		return "0x" + hex.EncodeToString(b[:])
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params []any
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var result any
		switch req.Method {
		case "chain_getFinalizedHead":
			result = head
		case "chain_getHeader":
			result = map[string]string{"number": "0x3e8"}
		case "chain_getBlockHash":
			switch req.Params[0] {
			case float64(0):
				result = genesis
			case float64(900):
				result = old
			default:
				t.Errorf("unexpected height %v", req.Params)
			}
		case "state_getStorage":
			switch req.Params[0] {
			case difficultyKey:
				var b [32]byte
				binary.LittleEndian.PutUint64(b[:], 600000000)
				result = "0x" + hex.EncodeToString(b[:])
			case timestampKey:
				ts := now.UnixMilli()
				if stale {
					ts -= 600000
				}
				if req.Params[1] == old {
					ts -= 1000000
				}
				result = timestamp(uint64(ts))
			default:
				t.Errorf("unexpected key %v", req.Params)
			}
		default:
			t.Errorf("unexpected method %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	defer srv.Close()
	e := New()
	e.rpc = newRPC(srv.URL)
	e.genesis = strings.TrimPrefix(genesis, "0x")
	sample, err := e.sampleNetwork(context.Background(), now)
	if err != nil || sample.Difficulty != "600000000" || sample.Hashrate != 60000000 || sample.AverageBlockTime != 10 || sample.SampleBlocks != 100 || sample.FinalizedHeight != 1000 || sample.Status != "available" {
		t.Fatalf("sample %+v, %v", sample, err)
	}
	stale = true
	if _, err = e.sampleNetwork(context.Background(), now); err == nil {
		t.Fatal("accepted stale timestamps")
	}
	e.genesis = strings.TrimPrefix(head, "0x")
	if _, err = e.sampleNetwork(context.Background(), now); err == nil {
		t.Fatal("accepted wrong genesis")
	}
}
func TestNetworkCacheStatus(t *testing.T) {
	e := New()
	if e.NetworkStats().Status != "unavailable" {
		t.Fatal("empty snapshot must be unavailable")
	}
	e.networkSnapshot.Store(&engine.NetworkStats{Status: "available", UpdatedAt: time.Now().Unix() - 46, Hashrate: 100})
	if s := e.NetworkStats(); s.Status != "stale" || s.Hashrate != 100 {
		t.Fatalf("stale snapshot: %+v", s)
	}
	if _, err := scaleDifficulty("0x" + strings.Repeat("00", 32)); err == nil {
		t.Fatal("zero difficulty")
	}
	if _, err := scaleDifficulty("0x01"); err == nil {
		t.Fatal("short difficulty")
	}
	d, err := scaleDifficulty("0x" + strings.Repeat("00", 31) + "80")
	if err != nil || d.BitLen() != 256 {
		t.Fatal(fmt.Sprint(d, err))
	}
}
