package numen

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRewardProbeDoesNotCreditNetworkBlock(t *testing.T) {
	account, _ := accountBytes(otherWallet())
	parent := "0x" + strings.Repeat("a", 64)
	h := syntheticHeader(parent, 894420, "11", account)
	h.Digest.Logs = append(h.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, make([]byte, 64))))
	hash := mustHash(t, h)
	wrong := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params []any
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "chain_getBlockHash":
			if req.Params[0] == float64(0) {
				result = "0x" + genesis
			} else {
				result = hash
			}
		case "chain_getFinalizedHead":
			result = hash
		case "chain_getHeader":
			result = h
		case "state_getRuntimeVersion":
			if req.Params[0] != parent {
				t.Error("wrong execution runtime")
			}
			result = runtimeIdentity{"numen-runtime", 10300, 1}
		case "state_getMetadata":
			if req.Params[0] != parent {
				t.Error("wrong execution metadata")
			}
			result = "0x" + hex.EncodeToString(eventFixture())
		case "state_getStorage":
			if req.Params[0] != systemEventsKey || req.Params[1] != hash {
				t.Error("wrong block events")
			}
			value := "20000000000000000000"
			if wrong {
				value = "0"
			}
			result = "0x" + hex.EncodeToString(eventsFixture(account, value))
		default:
			t.Errorf("unexpected %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "jsonrpc": "2.0", "result": result})
	}))
	defer srv.Close()
	e := New()
	e.genesis = genesis
	e.poolAddress = address
	e.rpc = newRPC(srv.URL)
	probe, err := e.probeRewardRuntime()
	if err != nil || probe.Status != "ready" || probe.Stage != "complete" || probe.TransactionVersion != 1 || probe.Spec != 10300 || probe.RewardAtomic != "20000000000000000000" {
		t.Fatal(probe, err)
	}
	if e.blocks != nil || e.ledger != nil {
		t.Fatal("network probe wrote accounting")
	}
	wrong = true
	if probe, err = e.probeRewardRuntime(); err == nil || probe.Status != "review" || probe.Stage != "subsidy" || probe.PayoutSchemaStatus == "unchecked" {
		t.Fatal(probe, err)
	}
}
