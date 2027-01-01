package numen

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/internal/numenpayout"
)

func modeFixture() (*rewardLedger, *payoutLedger) {
	p := &payoutLedger{maxBatch: big.NewInt(1000), items: map[string]payoutItem{}, options: config.NumenPayoutOptions{MaxBatchRecipients: 10, IntervalSeconds: 3600}}
	s := &rewardLedger{minimum: big.NewInt(100), policyID: "p", policy: distributionPolicy{Mode: "pool", RewardAddress: "operator"}, policies: map[string]distributionPolicy{"s": {Mode: "solo", FeeBPS: 100}}, records: map[string]rewardRecord{}, payouts: p}
	return s, p
}
func modeRecord(mode, wallet, value string, height uint64, found int64) rewardRecord {
	return rewardRecord{PolicyID: mode, FoundAt: found, Height: height, RewardAtomic: value, FeeAtomic: "0", Allocations: []rewardAllocation{{Address: wallet, AmountAtomic: value}}}
}
func testIntent(mode, block, wallet, value string, nonce uint32, height uint64, created int64) payoutIntent {
	return payoutIntent{Mode: mode, SoloBlock: block, CreatedAt: created, Request: numenpayout.Request{BirthHeight: height, Nonce: nonce, Recipients: []numenpayout.Recipient{{Address: wallet, AmountAtomic: value}}}}
}

func TestSoloMaturityIndependentOfPoolThresholdAndInterval(t *testing.T) {
	s, p := modeFixture()
	const found int64 = 10000
	now := time.Unix(found+599, 0)
	p.startPoolClock(now.Add(-poolRoundInterval))
	// Same wallet in both modes: 60 POOL is below its threshold, even though
	// its combined balance is 258. It must not be swept with the SOLO reward.
	s.records["p1"] = modeRecord("p", "finder", "60", 1, found)
	s.records["s1"] = modeRecord("s", "finder", "198", 2, found)
	s.records["s2"] = modeRecord("s", "finder", "7", 3, found+300)
	s.records["s3"] = modeRecord("s", "operator", "200", 4, found)
	s.records["p2"] = modeRecord("p", "pool-only", "130", 5, found)
	plan, err := p.selectPlan(s, now)
	if err != nil || plan.mode != "pool" || len(plan.recipients) != 1 || plan.recipients[0].Address != "pool-only" || plan.recipients[0].AmountAtomic != "130" {
		t.Fatalf("immature SOLO leaked into POOL plan: %+v %v", plan, err)
	}
	// Mark the due POOL batch paid; SOLO still becomes due at exactly 600s.
	poolIntent := testIntent("pool", "", "pool-only", "130", 0, 5, now.Unix())
	poolIntent.PoolCutoff = plan.poolCutoff
	p.items["pool-paid"] = payoutItem{ID: "pool-paid", Intent: poolIntent, Progress: payoutProgress{State: "paid"}}
	poolStart := p.poolStartedAt
	at := now.Add(time.Second)
	plan, err = p.selectPlan(s, at)
	if err != nil || plan.mode != "solo" || plan.block != "s1" || len(plan.recipients) != 1 || plan.recipients[0].Address != "finder" || plan.recipients[0].AmountAtomic != "198" || p.poolStartedAt != poolStart {
		t.Fatalf("SOLO maturity: %+v %v", plan, err)
	}
	p.items["s1-paid"] = payoutItem{ID: "s1-paid", Intent: testIntent("solo", "s1", "finder", "198", 1, 5, at.Unix()), Progress: payoutProgress{State: "paid"}}
	plan, err = p.selectPlan(s, at.Add(299*time.Second))
	if err != nil || len(plan.recipients) != 0 {
		t.Fatalf("immature second block paid: %+v %v", plan, err)
	}
	plan, err = p.selectPlan(s, at.Add(300*time.Second))
	if err != nil || plan.mode != "solo" || plan.block != "s2" || plan.recipients[0].AmountAtomic != "7" {
		t.Fatalf("minimum bypass: %+v %v", plan, err)
	}
	// A failed/expired intent cannot debit its block. A pending reservation
	// prevents the same block from being selected a second time after restart.
	it := payoutItem{ID: "s2-reserved", Intent: testIntent("solo", "s2", "finder", "7", 2, 5, at.Unix()+300), Progress: payoutProgress{State: "pending"}}
	p.items[it.ID] = it
	plan, err = p.selectPlan(s, at.Add(300*time.Second))
	if err != nil || len(plan.recipients) != 0 {
		t.Fatalf("reserved SOLO double selected: %+v %v", plan, err)
	}
	it.Progress.State = "expired"
	p.items[it.ID] = it
	plan, err = p.selectPlan(s, at.Add(300*time.Second))
	if err != nil || plan.block != "s2" {
		t.Fatalf("expired SOLO not released: %+v %v", plan, err)
	}
	state, err := p.modeState(s)
	if err != nil || creditTotal(state.pool["finder"], allCreditHeights).String() != "60" {
		t.Fatalf("SOLO debit affected POOL: %v", err)
	}
}
func TestSoloIntentRejectsEarlyWrongPartialAndMixed(t *testing.T) {
	s, p := modeFixture()
	s.records["block"] = modeRecord("s", "finder", "198", 4, 10000)
	s.records["pool"] = modeRecord("p", "finder", "60", 3, 10000)
	for name, intent := range map[string]payoutIntent{
		"early":                  testIntent("solo", "block", "finder", "198", 0, 4, 10599),
		"wrong wallet":           testIntent("solo", "block", "other", "198", 0, 4, 10600),
		"partial":                testIntent("solo", "block", "finder", "197", 0, 4, 10600),
		"overpay":                testIntent("solo", "block", "finder", "258", 0, 4, 10600),
		"wrong block":            testIntent("solo", "pool", "finder", "60", 0, 4, 10600),
		"not finalized at birth": testIntent("solo", "block", "finder", "198", 0, 3, 10600),
		"pool draws solo":        testIntent("pool", "", "finder", "198", 0, 4, 10600),
	} {
		state, err := p.modeState(s)
		if err != nil {
			t.Fatal(err)
		}
		if err = state.apply(intent); !errors.Is(err, errPayoutAttribution) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	state, _ := p.modeState(s)
	good := testIntent("solo", "block", "finder", "198", 0, 4, 10600)
	good.Request.Recipients = append(good.Request.Recipients, numenpayout.Recipient{Address: "other", AmountAtomic: "1"})
	if err := state.apply(good); err == nil {
		t.Fatal("multiple SOLO recipients accepted")
	}
	good.Request.Recipients = good.Request.Recipients[:1]
	if err := state.apply(good); err != nil {
		t.Fatal(err)
	}
	if err := state.apply(good); err == nil {
		t.Fatal("duplicate block debit accepted")
	}
}
func TestLegacyPayoutAttribution(t *testing.T) {
	s, p := modeFixture()
	s.records["old-pool"] = modeRecord("p", "finder", "100", 1, 10000)
	s.records["new-solo"] = modeRecord("s", "finder", "198", 5, 10001)
	// Older POOL transfer predates the SOLO block; it cannot consume future credit.
	p.items["old"] = payoutItem{ID: "old", Intent: testIntent("", "", "finder", "100", 1, 2, 0), Progress: payoutProgress{State: "paid"}}
	state, err := p.modeState(s)
	if err != nil || state.blocks["new-solo"].remaining.String() != "198" {
		t.Fatalf("legacy debit: %v", err)
	}
	// Historical wallet had both modes at the time of a partial legacy payout.
	p.items["old"] = payoutItem{ID: "old", Intent: testIntent("", "", "finder", "100", 1, 5, 0), Progress: payoutProgress{State: "paid"}}
	if _, err = p.selectPlan(s, time.Unix(11000, 0)); !errors.Is(err, errPayoutAttribution) {
		t.Fatalf("ambiguous history paid: %v", err)
	}
	// An exact complete legacy payout of both credits is unambiguous.
	p.items["old"] = payoutItem{ID: "old", Intent: testIntent("", "", "finder", "298", 1, 5, 0), Progress: payoutProgress{State: "paid"}}
	state, err = p.modeState(s)
	if err != nil || state.blocks["new-solo"].remaining.Sign() != 0 || creditTotal(state.pool["finder"], allCreditHeights).Sign() != 0 {
		t.Fatalf("complete legacy debit not reconciled: %v", err)
	}
	// A historical SOLO-only partial payment leaves only its unpaid remainder.
	delete(s.records, "old-pool")
	p.items["old"] = payoutItem{ID: "old", Intent: testIntent("", "", "finder", "100", 1, 5, 0), Progress: payoutProgress{State: "paid"}}
	plan, err := p.selectPlan(s, time.Unix(11000, 0))
	if err != nil || plan.mode != "solo" || plan.recipients[0].AmountAtomic != "98" {
		t.Fatalf("legacy remainder: %+v %v", plan, err)
	}
}

func TestSoloCommissionAndCandidateBinding(t *testing.T) {
	wallet := otherWallet()
	gross, _ := amount("20000000000000000000", 128)
	fee, allocations, err := allocate(gross, 150, map[string]*big.Int{wallet: big.NewInt(1)}, big.NewInt(1))
	if err != nil || fee.String() != "300000000000000000" || len(allocations) != 1 || allocations[0].AmountAtomic != "19700000000000000000" {
		t.Fatal(fee, allocations, err)
	}
	s, _ := modeFixture()
	record := rewardRecord{PolicyID: "s", Allocations: allocations}
	c := blockRecord{Worker: wallet + ".gpu"}
	c.FoundAt = 10000
	if err := s.bindRewardCandidate(&record, c); err != nil || record.FoundAt != 10000 {
		t.Fatal(err)
	}
	record.FoundAt = 9999
	if err := s.bindRewardCandidate(&record, c); err == nil {
		t.Fatal("changed discovery timestamp accepted")
	}
	record.FoundAt = 10000
	record.Allocations[0].Address = address
	if err := s.bindRewardCandidate(&record, c); err == nil {
		t.Fatal("non-finder credited")
	}
}
func TestSoloCapAndEligiblePreview(t *testing.T) {
	s, p := modeFixture()
	s.records["s"] = modeRecord("s", "finder", "7", 2, 10000)
	s.records["p"] = modeRecord("p", "finder", "60", 1, 10000)
	if e, err := s.eligibleByModeLocked(10599); err != nil || len(e) != 0 {
		t.Fatal(e, err)
	}
	if e, err := s.eligibleByModeLocked(10600); err != nil || e["finder"].String() != "7" {
		t.Fatal(e, err)
	}
	p.maxBatch = big.NewInt(6)
	if plan, err := p.selectPlan(s, time.Unix(10600, 0)); err == nil || len(plan.recipients) != 0 || !strings.Contains(err.Error(), "cap") {
		t.Fatal(plan, err)
	}
}

// End-to-end reward proof -> finder allocation -> durable restart -> SOLO
// eligibility. Other miners' shares and different POOL commission are present.
// Rewards recorded under the previous runtime must survive a restart.
func TestSoloFinalizedRewardFinderAndLegacyRestart(t *testing.T) {
	for _, rt := range []runtimeIdentity{previousRuntime, currentRuntime} {
		t.Run(fmt.Sprint(rt.SpecVersion), func(t *testing.T) { testSoloRewardRestart(t, rt) })
	}
}
func testSoloRewardRestart(t *testing.T, rt runtimeIdentity) {
	journal := filepath.Join(t.TempDir(), "shares.jsonl")
	blocks, err := openBlockStore(journal+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	defer blocks.file.Close()
	fee := uint32(150)
	opts := &config.NumenAccountingOptions{Mode: "pool", FeeBPS: 900, SoloFeeBPS: &fee, MinimumPayoutAtomic: "99999999999999999999"}
	s, err := openRewardLedger(journal+".accounting", genesis, address, opts, blocks)
	if err != nil {
		t.Fatal(err)
	}
	wallet := otherWallet()
	found := time.Now().Unix() - 601
	pre := strings.Repeat("c", 64)
	head := "0x" + strings.Repeat("b", 64)
	nonce := strings.Repeat("0", 63) + "4"
	work := strings.Repeat("0", 64)
	id, err := blocks.Add(&job{head: head, pre: pre, diff: big.NewInt(10)}, wallet+".gpu", nonce, work, 4, found, s.modeIDs["solo"])
	if err != nil {
		t.Fatal(err)
	}
	hash := "0x" + strings.Repeat("d", 64)
	c := blocks.records[id]
	f, err := os.Create(journal)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for _, row := range []taggedShare{
		{Status: "share", Worker: address, PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "1", Work: work, Diff: 9, Policy: s.policyID, Head: head, Network: "10"},
		{Status: "share", Worker: address, PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "2", Work: work, Diff: 9, Policy: s.modeIDs["solo"], Head: head, Network: "10"},
		{Status: "share", Worker: c.Worker, PreHash: c.PreHash, Nonce: nonce, Work: work, Diff: 4, Policy: s.modeIDs["solo"], Head: head, Network: "10"},
	} {
		if err = enc.Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	e := New()
	e.ledger = s
	e.blocks = blocks
	e.journalPath = journal
	e.evidenceDirectory = journal + ".evidence"
	// Maturity alone cannot create a credit for a non-finalized candidate.
	e.reconcileAccounting()
	if len(s.records) != 0 {
		t.Fatal("unfinalized candidate credited")
	}
	if err = blocks.observe(id, "finalized", hash, 894400, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	e.reconcileAccounting()
	if len(s.records) != 0 {
		t.Fatal("missing evidence credited")
	}
	if err = blocks.evidenceCaptured(id); err != nil {
		t.Fatal(err)
	}
	c = blocks.records[id]
	acct, _ := accountBytes(address)
	meta := eventFixture()
	mh := hashHex(meta)
	if err = writeEvidence(e.evidenceDirectory, "metadata-"+mh[2:]+".scale", meta); err != nil {
		t.Fatal(err)
	}
	ev := rewardEvidence{Genesis: genesis, BlockHash: hash, Height: c.Height, ParentHash: head, CandidateID: id, RewardAddress: address, Runtime: rt, MetadataHash: mh, EventsScale: "0x" + hex.EncodeToString(eventsFixture(acct, "20000000000000000000"))}
	raw, _ := jsonBytes(ev)
	if err = writeEvidence(e.evidenceDirectory, "block-"+hash[2:]+".json", raw); err != nil {
		t.Fatal(err)
	}
	e.reconcileAccounting()
	r, ok := s.records[hash]
	if !ok || r.FeeAtomic != "300000000000000000" || len(r.Allocations) != 1 || r.Allocations[0].Address != wallet || r.Allocations[0].AmountAtomic != "19700000000000000000" || r.FoundAt != found {
		t.Fatalf("SOLO allocation: %+v", r)
	}
	// Emulate a pre-upgrade reward file without the new discovery field.
	// Reopening obtains the original immutable found time from the block journal.
	r.FoundAt = 0
	raw, _ = jsonBytes(r)
	if err = os.WriteFile(filepath.Join(s.dir, "rewards", "block-"+hash[2:]+".json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := openRewardLedger(s.dir, genesis, address, opts, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.records[hash].FoundAt != found {
		t.Fatal("legacy discovery time not recovered")
	}
	at := time.Unix(found+600, 0)
	eligible, err := reopened.eligibleByModeLocked(at.Unix())
	if err != nil || len(eligible) != 1 || eligible[wallet].String() != "19700000000000000000" {
		t.Fatalf("SOLO eligible: %v %v", eligible, err)
	}
}
