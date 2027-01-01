package numen

import (
	"bytes"
	"github.com/numen-network/numen-pool/config"
	"math/big"
	"testing"
	"time"
)

func TestDebtAndThreshold(t *testing.T) {
	p := &payoutLedger{maxBatch: big.NewInt(100), options: config.NumenPayoutOptions{MaxBatchRecipients: 10}}
	s := &rewardLedger{payouts: p, minimum: big.NewInt(1), minimums: map[string]*big.Int{"b": big.NewInt(20)}, policy: distributionPolicy{RewardAddress: "pool", Mode: "pool"}, records: map[string]rewardRecord{"1": {FoundAt: time.Now().Unix() - 601, RewardAtomic: "40", FeeAtomic: "0", Allocations: []rewardAllocation{{Address: "a", AmountAtomic: "10"}, {Address: "b", AmountAtomic: "10"}, {Address: "pool", AmountAtomic: "20"}}}}}
	debt, e := s.externalDebt()
	if e != nil || debt.String() != "20" {
		t.Fatal(debt, e)
	}
	p.startPoolClock(time.Now().Add(-poolRoundInterval - time.Second))
	plan, err := p.selectPlan(s, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r := plan.recipients
	if len(r) != 1 || r[0].Address != "a" {
		t.Fatal(r)
	}
}
func TestRuntimeGate(t *testing.T) {
	if !supportedRuntime(runtimeIdentity{"numen-runtime", 10400, 2}) {
		t.Fatal("supported runtime")
	}
	for _, x := range []runtimeIdentity{{"other", 10400, 2}, {"numen-runtime", 10401, 2}, {"numen-runtime", 10400, 1}, {"numen-runtime", 10300, 1}} {
		if supportedRuntime(x) {
			t.Fatal(x)
		}
	}
}
func TestFrozenFunds(t *testing.T) {
	raw := cat(make([]byte, 16), le128("1000"), le128("0"), le128("400"), le128("0"))
	_, v, err := decodeAccountInfo(payoutMetadata(), raw, true)
	if err != nil || v.String() != "600" {
		t.Fatal(v, err)
	}
}

// Storage defaults such as the revive block builder's base fee change between
// blocks of one runtime. They must not strand a signed payout; a changed type
// registry must.
func TestMetadataLayoutHash(t *testing.T) {
	meta := payoutMetadata()
	a, err := metadataLayoutHash(append(append([]byte(nil), meta...), 1, 2, 3))
	if err != nil {
		t.Fatal(err)
	}
	b, err := metadataLayoutHash(append(append([]byte(nil), meta...), 9, 9, 9))
	if err != nil || a != b {
		t.Fatal("block-dependent metadata tail changed the layout hash", err)
	}
	c, err := metadataLayoutHash(bytes.Replace(meta, []byte("transfer_keep_alive"), []byte("transfer_keep_alivf"), 1))
	if err != nil || c == a {
		t.Fatal("changed call registry accepted", err)
	}
	if _, err = metadataLayoutHash(meta[:40]); err == nil {
		t.Fatal("truncated metadata accepted")
	}
}
