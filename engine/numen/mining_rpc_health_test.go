package numen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiningEndpointPreflight(t *testing.T) {
	genesis := "0x" + strings.Repeat("ab", 32)
	h := rpcHeader{Number: "0x10", ParentHash: genesis, StateRoot: genesis, ExtrinsicsRoot: genesis}
	head, err := h.hash()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		syncing      bool
		wrongGenesis bool
		minimum      uint64
		want         bool
	}{{"healthy", false, false, 16, true}, {"syncing", true, false, 16, false}, {"wrong chain", false, true, 16, false}, {"behind", false, false, 17, false}} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var q struct {
					Method string
					Params []json.RawMessage
				}
				if json.NewDecoder(r.Body).Decode(&q) != nil {
					w.WriteHeader(400)
					return
				}
				var result any
				switch q.Method {
				case "chain_getBlockHash":
					if len(q.Params) > 0 {
						result = genesis
						if tc.wrongGenesis {
							result = head
						}
					} else {
						result = head
					}
				case "system_health":
					result = map[string]bool{"isSyncing": tc.syncing}
				case "chain_getHeader":
					result = h
				default:
					w.WriteHeader(400)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"id": 1, "result": result})
			}))
			defer s.Close()
			_, err := newRPC(s.URL).validateMiningEndpoint(context.Background(), genesis, tc.minimum)
			if (err == nil) != tc.want {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

func TestRPCErrorRedaction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"id": 1, "error": "secret-rpc-text"})
	}))
	defer srv.Close()
	var v string
	if err := newRPC(srv.URL).callOnce(context.Background(), "system_health", []any{}, &v, 65536); err == nil || strings.Contains(err.Error(), "secret-rpc-text") {
		t.Fatal("raw upstream error exposed")
	}
}
