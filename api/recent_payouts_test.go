package api

import (
	"github.com/numen-network/numen-pool/engine"
	"strings"
	"testing"
)

func TestPublicRecentPayouts(t *testing.T) {
	s := testServer(t)
	s.RegisterRecentPayouts(func(page int) ([]engine.PublicPayout, bool, error) {
		return []engine.PublicPayout{{Recipient: "nu12345FullPublicAddress67890", PaymentView: engine.PaymentView{AmountAtomic: "15840000000000000000", Height: 42, TxHash: "0x123"}}}, page == 0, nil
	})
	w := call(s, "GET", "/api/recent-payouts?page=0", "", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "15840000000000000000") || !strings.Contains(w.Body.String(), "nu12345FullPublicAddress67890") {
		t.Fatal(w.Body.String())
	}
	if w = call(s, "GET", "/api/recent-payouts?page=-1", "", nil, ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
}
