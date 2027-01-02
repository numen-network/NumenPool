package numen

import (
	"github.com/numen-network/numen-pool/engine"
	"math/big"
	"testing"
)

func TestIncomeExpiryAndSeparation(t *testing.T) {
	const now = 1800000000
	var idx earningsIndex
	for i := 0; i < 35; i++ {
		idx.index(rewardRecord{FoundAt: now - int64(i)*86400, Height: uint64(100 - i), Allocations: []rewardAllocation{{Address: address, AmountAtomic: "12345678901234567890"}}}, "pool", address+".rig", now)
	}
	idx.index(rewardRecord{FoundAt: now, Allocations: []rewardAllocation{{Address: address, AmountAtomic: "23"}}}, "solo", "", now)
	var a, b engine.MinerAccounting
	idx.view(address, now, &a)
	idx.view(otherWallet(), now, &b)
	if len(idx.days) != 30 || len(a.FoundHeights) != 20 || a.FoundHeights[0] != 100 || a.Daily[29].Pool != "12345678901234567890" || a.Daily[29].Solo != "23" || b.Daily[29].Pool != "0" || len(b.FoundHeights) != 0 {
		t.Fatal(a, b)
	}
	if !(rewardProbe{}).stale(now) || !(rewardProbe{UpdatedAt: now - 181}).stale(now) || (rewardProbe{UpdatedAt: now}).stale(now) {
		t.Fatal("freshness")
	}
	if idx.compare(depositEvidence{nativeFees: big.NewInt(1)}, depositEvidence{nativeFees: big.NewInt(0)}) == nil {
		t.Fatal("regression")
	}
}
