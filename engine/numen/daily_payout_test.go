package numen

import (
	"math/big"
	"testing"
	"time"
)

func TestDailyPoolCheckpointAndBatches(t *testing.T) {
	s, p := modeFixture()
	const midnight int64 = 1704067200
	now := time.Unix(midnight, 0).In(time.FixedZone("local", 10800))
	p.dir = t.TempDir()
	p.enabled = true
	p.options.DailyPayoutEnabled = true
	p.options.DailyMinimumPayoutAtomic = "10"
	p.options.MaxBatchRecipients = 1
	s.minimums = map[string]*big.Int{"custom": big.NewInt(150)}
	if err := p.configureDaily(s.minimum, now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	for i, r := range []struct{ a, v string }{{"alice", "10"}, {"bob", "35"}, {"under", "9"}, {"custom", "80"}, {"operator", "25"}} {
		s.records[r.a] = modeRecord("p", r.a, r.v, uint64(i+1), midnight-60)
	}
	s.records["later"] = modeRecord("p", "alice", "20", 6, midnight)
	if plan, err := p.selectPlan(s, now.Add(-time.Second)); err != nil || len(plan.recipients) != 0 {
		t.Fatal("before UTC midnight", plan, err)
	}
	eligible, err := s.eligibility(midnight, nil)
	if err != nil || len(eligible) != 2 || eligible["alice"].Int64() != 10 {
		t.Fatal(eligible, err)
	}
	for i, a := range []string{"alice", "bob"} {
		plan, err := p.selectPlan(s, now)
		if err != nil || !plan.daily || len(plan.recipients) != 1 || plan.recipients[0].Address != a || plan.poolCutoff != midnight {
			t.Fatal(plan, err)
		}
		intent := testIntent("pool", "", a, plan.recipients[0].AmountAtomic, uint32(i), 10, midnight)
		intent.Daily = true
		intent.PoolCutoff = midnight
		if err = p.validateDaily(s, intent, now); err != nil {
			t.Fatal(err)
		}
		p.items[a] = payoutItem{ID: a, Intent: intent, Progress: payoutProgress{State: "pending"}}
		if p.validateDaily(s, intent, now) == nil {
			t.Fatal("repeated pending recipient")
		}
		p.items[a] = payoutItem{ID: a, Intent: intent, Progress: payoutProgress{State: "paid"}}
		if p.validateDaily(s, intent, now) == nil {
			t.Fatal("repeated paid recipient")
		}
		if err = p.configureDaily(s.minimum, now); err != nil {
			t.Fatal(err)
		}
	}
	if plan, err := p.selectPlan(s, now); err != nil || len(plan.recipients) != 0 || p.lastDaily != midnight {
		t.Fatal(plan, err)
	}
	s.records["late"] = modeRecord("p", "late", "19", 7, midnight-1)
	p.lastDaily = 0
	if err = p.configureDaily(s.minimum, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if plan, err := p.selectPlan(s, now.Add(time.Hour)); err != nil || len(plan.recipients) != 0 {
		t.Fatal("restart opened closed day", plan, err)
	}
	plan, err := p.selectPlan(s, now.Add(24*time.Hour))
	if err != nil || !plan.daily || len(plan.recipients) != 1 || plan.recipients[0].Address != "alice" || plan.recipients[0].AmountAtomic != "20" {
		t.Fatal(plan, err)
	}
}
func TestDailyPoolDisabledAndLimits(t *testing.T) {
	s, p := modeFixture()
	p.dir = t.TempDir()
	p.enabled = true
	now := time.Unix(1704067200, 0)
	p.options.DailyPayoutEnabled = true
	for _, v := range []string{"0", "-1", "101", "bad", ""} {
		p.options.DailyMinimumPayoutAtomic = v
		if p.configureDaily(s.minimum, now) == nil {
			t.Fatal("accepted invalid threshold", v)
		}
	}
	p.options.DailyMinimumPayoutAtomic = "5"
	p.options.DailyPayoutEnabled = false
	if err := p.configureDaily(s.minimum, now); err != nil {
		t.Fatal(err)
	}
	p.startPoolClock(now.Add(-time.Hour))
	s.records["small"] = modeRecord("p", "a", "6", 1, now.Unix()-3600)
	s.records["normal"] = modeRecord("p", "b", "100", 2, now.Unix()-3600)
	plan, err := p.selectPlan(s, now)
	if err != nil || plan.daily || len(plan.recipients) != 1 || plan.recipients[0].Address != "b" {
		t.Fatal(plan, err)
	}
}
