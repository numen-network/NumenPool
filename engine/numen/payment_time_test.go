package numen

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/numen-network/numen-pool/engine"
)

func TestReceiptTimePruned(t *testing.T) {
	layout := timeCall{1, 0, true}
	var le [8]byte
	binary.LittleEndian.PutUint64(le[:], 1700000000123)
	encoded := "0x280401000b" + hex.EncodeToString(le[:6])
	if inherentTime(encoded, layout) != 1700000000 {
		t.Fatal("wrong UTC seconds")
	}
	for _, bad := range []string{"0x", encoded + "00", strings.Replace(encoded, "280401", "280402", 1), strings.Replace(encoded, "2804", "2884", 1)} {
		if inherentTime(bad, layout) != 0 {
			t.Fatal("invalid timestamp accepted")
		}
	}
	acct, _ := accountBytes(otherWallet())
	h := syntheticHeader("0x"+strings.Repeat("a", 64), 953616, "11", acct)
	hash := mustHash(t, h)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		if req.Method == "chain_getBlock" {
			var b rpcSignedBlock
			b.Block.Header = h
			b.Block.Extrinsics = []string{strings.Replace(encoded, "2804", "2805", 1), "0x010203"}
			result = b
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "jsonrpc": "2.0", "result": result})
	}))
	defer srv.Close()
	e := New()
	e.rpc = newRPC(srv.URL)
	row := engine.PaymentView{Height: 953616, BlockHash: hash, TxHash: hashHex([]byte{2})}
	if e.receiptTime(context.Background(), row, layout) != 0 {
		t.Fatal("unrelated transfer accepted")
	}
	row.TxHash = hashHex([]byte{1, 2, 3})
	if e.receiptTime(context.Background(), row, layout) != 1700000000 {
		t.Fatal("pruned timestamp not recovered")
	}
}

func TestMainnetBareTimestampV5(t *testing.T) {
	layout := timeCall{1, 0, true}
	for _, v := range []struct {
		height int
		raw    string
		sec    int64
	}{
		{953616, "0x280501000b1647dbd4a201", 1798867470},
		{953548, "0x280501000be266d2d4a201", 1798866888},
		{953376, "0x280501000b93cdb6d4a201", 1798865079},
	} {
		if got := inherentTime(v.raw, layout); got != v.sec {
			t.Fatalf("#%d: %d", v.height, got)
		}
		for _, version := range []string{"85", "45", "06", "03"} {
			if inherentTime(strings.Replace(v.raw, "2805", "28"+version, 1), layout) != 0 {
				t.Fatal("invalid version", version)
			}
		}
	}
}
