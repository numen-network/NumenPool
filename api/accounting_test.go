package api

import (
	"encoding/json"
	"errors"
	"github.com/numen-network/numen-pool/engine"
	"strings"
	"testing"
)

func TestAccountingReadOnly(t *testing.T) {
	s := testServer(t)
	s.RegisterAccounting(func() engine.AccountingStats {
		return engine.AccountingStats{Status: "preview", RuntimeSpecVersion: 10400, RuntimeTransactionVersion: 2, RewardAtomic: "20000000000000000000", PaidAtomic: "0"}
	}, func(a string) (engine.MinerAccounting, error) {
		if a != "testwallet" {
			return engine.MinerAccounting{}, errors.New("invalid")
		}
		return engine.MinerAccounting{Address: a, AccountedAtomic: "19999999999999999999"}, nil
	})
	w := call(s, "GET", "/api/accounting", "", nil, "")
	var a engine.AccountingStats
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil || a.RewardAtomic != "20000000000000000000" || a.RuntimeSpecVersion != 10400 || a.RuntimeTransactionVersion != 2 || a.AutoPaymentEnabled {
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

func TestPublicProfitLoss(t *testing.T) {
	s := testServer(t)
	s.RegisterAccounting(func() engine.AccountingStats {
		return engine.AccountingStats{ProfitLoss: map[string]engine.ProfitPeriod{
			"24h": {Revenue: "100", Expenses: "200", Net: "-100", Complete: true},
			"7d":  {Revenue: "200", Expenses: "100", Net: "100", Complete: true},
			"30d": {Revenue: "300", Expenses: "100", Complete: false},
			"all": {Revenue: "400", Expenses: "100", Net: "300", Complete: true},
		}}
	}, nil)
	w := call(s, "GET", "/api/accounting", "", nil, "")
	var a engine.AccountingStats
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil || len(a.ProfitLoss) != 4 || a.ProfitLoss["24h"].Net != "-100" || a.ProfitLoss["30d"].Complete || a.ProfitLoss["30d"].Net != "" || strings.Contains(w.Body.String(), "receiptHash") {
		t.Fatal(w.Body.String())
	}
}
