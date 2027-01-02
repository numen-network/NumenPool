package numen

import (
	"github.com/numen-network/numen-pool/engine"
	"math/big"
	"testing"
)

func TestProfitLossPeriods(t *testing.T) {
	const now int64 = 1800000000
	var revenue [3]big.Int
	for i, v := range []int64{10, 30, 50} {
		revenue[i].SetInt64(v)
	}
	p := &payoutLedger{items: map[string]payoutItem{}, feeCache: map[string]payoutFeeCacheEntry{}}
	for _, entry := range []struct {
		id        string
		age, cost int64
	}{{"recent", 100, 12}, {"week", 2 * 86400, 3}, {"month", 8 * 86400, 4}, {"old", 31 * 86400, 5}} {
		p.items[entry.id] = payoutItem{ID: entry.id, Progress: payoutProgress{State: "paid", PaidAt: now - entry.age, ReceiptHash: entry.id}}
		p.feeCache[entry.id] = payoutFeeCacheEntry{receiptHash: entry.id, fee: big.NewInt(entry.cost)}
	}
	total := big.NewInt(70)
	got := profitLossPeriods(now, &revenue, total, p, true, false)
	want := map[string]engine.ProfitPeriod{
		"24h": {Revenue: "10", Expenses: "12", Net: "-2", Complete: true},
		"7d":  {Revenue: "30", Expenses: "15", Net: "15", Complete: true},
		"30d": {Revenue: "50", Expenses: "19", Net: "31", Complete: true},
		"all": {Revenue: "70", Expenses: "24", Net: "46", Complete: true},
	}
	for key, v := range want {
		if got[key] != v {
			t.Errorf("%s: %+v", key, got[key])
		}
	}
	// A missing date affects rolling windows, but doesn't erase known all-time revenue.
	got = profitLossPeriods(now, &revenue, total, p, true, true)
	if got["24h"].Complete || got["24h"].Net != "" || !got["all"].Complete {
		t.Fatal(got)
	}
	delete(p.feeCache, "recent")
	got = profitLossPeriods(now, &revenue, total, p, false, false)
	for key, v := range got {
		if v.Complete || v.Net != "" {
			t.Errorf("%s: %+v", key, v)
		}
	}
}
