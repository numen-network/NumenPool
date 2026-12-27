package numen

import (
	"errors"
	"math/big"
	"testing"
	"time"
)

// Model three verified POOL blocks (two in the first period and one exactly at
// the boundary) with different contribution ratios and a separate SOLO block.
func TestPoolRoundClockAndMultipleBlockAllocations(t *testing.T) {
	s, p := modeFixture()
	s.minimum = big.NewInt(1)
	p.maxBatch = big.NewInt(10000)
	start := time.Unix(10000, 0)
	p.startPoolClock(start)
	addPool := func(id string, height uint64, found int64, gross int64, weights map[string]*big.Int) {
		t.Helper()
		total := new(big.Int)
		for _, w := range weights {
			total.Add(total, w)
		}
		fee, parts, err := allocate(big.NewInt(gross), 100, weights, total)
		if err != nil {
			t.Fatal(err)
		}
		s.records[id] = rewardRecord{PolicyID: "p", Height: height, FoundAt: found, RewardAtomic: big.NewInt(gross).String(), FeeAtomic: fee.String(), Allocations: parts}
	}
	addPool("first", 10, 10030, 1000, map[string]*big.Int{"alice": big.NewInt(3), "bob": big.NewInt(1)})
	addPool("second", 11, 10590, 2000, map[string]*big.Int{"alice": big.NewInt(1), "bob": big.NewInt(3)})
	addPool("next", 12, 10600, 1000, map[string]*big.Int{"alice": big.NewInt(1)})
	s.records["solo"] = modeRecord("s", "alice", "198", 13, 10500)
	// First startup interval cannot release POOL credits, even though blocks
	// are already finalized and the old config interval is one hour.
	for _, seconds := range []int{0, 1, 599} {
		plan, err := p.selectPlan(s, start.Add(time.Duration(seconds)*time.Second))
		if err != nil || len(plan.recipients) > 0 {
			t.Fatalf("early %d: %+v %v", seconds, plan, err)
		}
	}
	// 1% on each block: net 990 + 1980 = 2970. Alice and Bob are
	// allocated the exact largest-remainder amounts from each block.
	plan, err := p.selectPlan(s, start.Add(poolRoundInterval))
	if err != nil || plan.mode != "pool" || plan.poolCutoff != 10600 || len(plan.recipients) != 2 {
		t.Fatalf("first round: %+v %v", plan, err)
	}
	got := map[string]string{}
	for _, r := range plan.recipients {
		got[r.Address] = r.AmountAtomic
	}
	// 990 * 3/4 = 742.5 -> alice 743 (tie breaks by wallet); 1980/4=495.
	if got["alice"] != "1238" || got["bob"] != "1732" {
		t.Fatalf("combined contribution allocations: %v", got)
	}
	intent := payoutIntent{Mode: "pool", CreatedAt: plan.createdAt, PoolCutoff: plan.poolCutoff}
	intent.Request.Recipients = plan.recipients
	intent.Request.BirthHeight = 13
	p.items["p1"] = payoutItem{ID: "p1", Intent: intent, Progress: payoutProgress{State: "paid"}}
	for _, seconds := range []int{601, 900, 1099} {
		plan, err = p.selectPlan(s, start.Add(time.Duration(seconds)*time.Second))
		if err != nil || len(plan.recipients) > 0 {
			t.Fatalf("open period leaked at %d: %+v %v", seconds, plan, err)
		}
	}
	// SOLO has its own discovered-at+600 deadline in the middle of the
	// POOL cycle; the POOL block from exactly 10600 is still unpaid.
	plan, err = p.selectPlan(s, start.Add(1100*time.Second))
	if err != nil || plan.mode != "solo" || plan.recipients[0].AmountAtomic != "198" {
		t.Fatalf("independent SOLO: %+v %v", plan, err)
	}
	solo := testIntent("solo", "solo", "alice", "198", 1, 13, 11100)
	p.items["solo-paid"] = payoutItem{ID: "solo-paid", Intent: solo, Progress: payoutProgress{State: "paid"}}
	if got := p.nextPoolBoundary(start.Add(1100 * time.Second)); !got.Equal(start.Add(2 * poolRoundInterval)) {
		t.Fatalf("SOLO shifted POOL boundary: %v", got)
	}
	plan, err = p.selectPlan(s, start.Add(2*poolRoundInterval))
	if err != nil || plan.mode != "pool" || plan.poolCutoff != 11200 || len(plan.recipients) != 1 || plan.recipients[0].AmountAtomic != "990" {
		t.Fatalf("second POOL round: %+v %v", plan, err)
	}
	intent = payoutIntent{Mode: "pool", PoolCutoff: plan.poolCutoff, CreatedAt: plan.createdAt}
	intent.Request.Recipients = plan.recipients
	intent.Request.BirthHeight = 13
	intent.Request.Nonce = 2
	p.items["p2"] = payoutItem{ID: "p2", Intent: intent, Progress: payoutProgress{State: "paid"}}
	plan, err = p.selectPlan(s, start.Add(3*poolRoundInterval))
	if err != nil || len(plan.recipients) > 0 {
		t.Fatalf("empty period created payment: %+v %v", plan, err)
	}
}

func TestPoolClosedPeriodDrainsBatchesAndLateFinality(t *testing.T) {
	s, p := modeFixture()
	s.minimum = big.NewInt(1)
	p.options.MaxBatchRecipients = 1
	start := time.Unix(20000, 0)
	p.startPoolClock(start)
	s.records["alice"] = modeRecord("p", "alice", "100", 1, 20100)
	s.records["bob"] = modeRecord("p", "bob", "200", 2, 20599)
	s.records["future"] = modeRecord("p", "alice", "300", 3, 20600)
	at := start.Add(poolRoundInterval)
	first, err := p.selectPlan(s, at)
	if err != nil || len(first.recipients) != 1 || first.recipients[0].Address != "alice" || first.recipients[0].AmountAtomic != "100" {
		t.Fatalf("first batch: %+v %v", first, err)
	}
	a := testIntent("pool", "", "alice", "100", 0, 3, at.Unix())
	a.PoolCutoff = first.poolCutoff
	p.items["first"] = payoutItem{ID: "first", Intent: a, Progress: payoutProgress{State: "paid"}}
	second, err := p.selectPlan(s, at.Add(15*time.Second))
	if err != nil || len(second.recipients) != 1 || second.poolCutoff != first.poolCutoff || second.recipients[0].Address != "bob" || second.recipients[0].AmountAtomic != "200" {
		t.Fatalf("same round next batch: %+v %v", second, err)
	}
	b := testIntent("pool", "", "bob", "200", 1, 3, at.Unix()+15)
	b.PoolCutoff = second.poolCutoff
	p.items["second"] = payoutItem{ID: "second", Intent: b, Progress: payoutProgress{State: "paid"}}
	// Block found in first period but its finality/evidence arrives late.
	s.records["late"] = modeRecord("p", "carol", "150", 4, 20590)
	late, err := p.selectPlan(s, at.Add(30*time.Second))
	if err != nil || len(late.recipients) != 1 || late.recipients[0].Address != "carol" || late.poolCutoff != 20600 {
		t.Fatalf("late finalized credit lost: %+v %v", late, err)
	}
	// Persisted cutoff prevents any claim on the currently open round.
	state, err := p.modeState(s)
	if err != nil {
		t.Fatal(err)
	}
	forged := testIntent("pool", "", "alice", "300", 2, 4, 20630)
	forged.PoolCutoff = 20600
	if err = state.apply(forged); !errors.Is(err, errPayoutAttribution) {
		t.Fatalf("future credit debited: %v", err)
	}
	// Reopen with a new process clock. All earlier reservations and settled
	// payments remain debited; no new POOL transfer at startup.
	p.poolStartedAt = time.Time{}
	p.startPoolClock(at.Add(30 * time.Second))
	plan, err := p.selectPlan(s, at.Add(30*time.Second))
	if err != nil || len(plan.recipients) > 0 {
		t.Fatalf("restart paid immediately: %+v %v", plan, err)
	}
	plan, err = p.selectPlan(s, at.Add(630*time.Second))
	if err != nil || len(plan.recipients) != 1 || plan.recipients[0].Address != "alice" || plan.recipients[0].AmountAtomic != "300" {
		t.Fatalf("restart lost outstanding POOL: %+v %v", plan, err)
	}
}

func TestSoloOnlyNeverCreatesPoolPayment(t *testing.T) {
	s, p := modeFixture()
	s.minimum = big.NewInt(1)
	start := time.Unix(30000, 0)
	p.startPoolClock(start)
	s.records["solo"] = modeRecord("s", "same-wallet", "198", 1, 30030)
	plan, err := p.selectPlan(s, start.Add(poolRoundInterval))
	if err != nil || len(plan.recipients) > 0 {
		t.Fatalf("empty POOL round pulled SOLO: %+v %v", plan, err)
	}
	at := start.Add(630 * time.Second)
	plan, err = p.selectPlan(s, at)
	if err != nil || plan.mode != "solo" || plan.recipients[0].AmountAtomic != "198" {
		t.Fatalf("SOLO deadline: %+v %v", plan, err)
	}
	p.items["solo"] = payoutItem{ID: "solo", Intent: testIntent("solo", "solo", "same-wallet", "198", 0, 1, at.Unix()), Progress: payoutProgress{State: "paid"}}
	plan, err = p.selectPlan(s, start.Add(2*poolRoundInterval))
	if err != nil || len(plan.recipients) > 0 {
		t.Fatalf("SOLO-only ledger created POOL transfer: %+v %v", plan, err)
	}
}
