package api

import (
	"encoding/json"
	"errors"
	"github.com/numen-network/numen-pool/engine"
	"testing"
)

func TestAccountingReadOnly(t *testing.T) {
	s := testServer(t)
	s.RegisterAccounting(func() engine.AccountingStats {
		return engine.AccountingStats{Status: "preview", RewardAtomic: "20000000000000000000", PaidAtomic: "0"}
	}, func(a string) (engine.MinerAccounting, error) {
		if a != "testwallet" {
			return engine.MinerAccounting{}, errors.New("invalid")
		}
		return engine.MinerAccounting{Address: a, AccountedAtomic: "19999999999999999999"}, nil
	})
	w := call(s, "GET", "/api/accounting", "", nil, "")
	var a engine.AccountingStats
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil || a.RewardAtomic != "20000000000000000000" || a.AutoPaymentEnabled {
		t.Fatal(w.Body.String())
	}
	w = call(s, "GET", "/api/accounting/miner/testwallet", "", nil, "")
	var m engine.MinerAccounting
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &m) != nil || m.AccountedAtomic != "19999999999999999999" {
		t.Fatal(w.Body.String())
	}
	if w = call(s, "POST", "/api/accounting", "", nil, ""); w.Code != 405 {
		t.Fatal("write allowed", w.Code)
	}
	if w = call(s, "GET", "/api/accounting/miner/invalid", "", nil, ""); w.Code != 400 {
		t.Fatal("invalid wallet", w.Code)
	}
}
