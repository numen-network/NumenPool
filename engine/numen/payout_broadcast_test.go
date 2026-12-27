package numen

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/numen-network/numen-pool/internal/numenpayout"
)

func TestStoredPayoutRelay(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	sender, err := numenpayout.Address(key.Public().(ed25519.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	req := numenpayout.Request{Genesis: "0x" + genesis, Sender: sender, SpecVersion: numenpayout.SpecVersion, TransactionVersion: numenpayout.TransactionVersion, BirthHash: "0x" + strings.Repeat("a", 64), BirthHeight: 100, Nonce: 7, Recipients: []numenpayout.Recipient{{Address: otherWallet(), AmountAtomic: "123"}}}
	raw, err := req.Sign(key)
	if err != nil {
		t.Fatal(err)
	}
	intent := payoutIntent{Request: req, Extrinsic: numenpayout.Hex(raw), Hash: hashHex(raw)}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var q struct {
			Method string
			Params []string
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		if q.Method != "author_submitExtrinsic" || len(q.Params) != 1 || q.Params[0] != intent.Extrinsic {
			t.Error("relay changed signed bytes")
		}
		if calls == 1 {
			http.Error(w, "lost response", 500)
			return
		}
		hash := intent.Hash
		if calls == 3 {
			hash = "0x" + strings.Repeat("b", 64)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "result": hash})
	}))
	defer server.Close()
	rpc := newRPC(server.URL)
	if broadcastStoredPayout(context.Background(), rpc, intent) == nil {
		t.Fatal("lost response accepted")
	}
	if err := broadcastStoredPayout(context.Background(), rpc, intent); err != nil {
		t.Fatal(err)
	}
	if broadcastStoredPayout(context.Background(), rpc, intent) == nil {
		t.Fatal("wrong hash accepted")
	}
	bad := intent
	bad.Request.Nonce++
	if broadcastStoredPayout(context.Background(), rpc, bad) == nil {
		t.Fatal("changed nonce accepted")
	}
	bad = intent
	bad.Hash = "0x" + strings.Repeat("c", 64)
	if broadcastStoredPayout(context.Background(), rpc, bad) == nil || calls != 3 {
		t.Fatal("invalid intent reached RPC")
	}
}
