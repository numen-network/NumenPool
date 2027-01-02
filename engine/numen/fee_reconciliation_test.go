package numen

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Compare immutable local evidence under the committed rule and the current
// rule. Never open a writable ledger, contact RPC or create payment batches.
func feeReport(t *testing.T, j string) *big.Int {
	t.Helper()
	dir, proofs := j+".accounting/rewards", j+".evidence"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	total := new(big.Int)
	checked, remaining, credited := 0, 0, 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "block-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		var rec rewardRecord
		data, err := readBounded(filepath.Join(dir, name), 64<<20)
		if err != nil || json.Unmarshal(data, &rec) != nil {
			t.Fatal("invalid record", name)
		}
		hash, ok := decode32(rec.BlockHash)
		if !ok || name != "block-"+hash+".json" {
			t.Fatal("filename mismatch")
		}
		var ev rewardEvidence
		raw, err := readBounded(filepath.Join(proofs, name), 16<<20)
		if err != nil || hashHex(raw) != rec.EvidenceHash || json.Unmarshal(raw, &ev) != nil || ev.Genesis != genesis {
			t.Fatal("invalid evidence", rec.Height)
		}
		a, err := accountBytes(ev.RewardAddress)
		if err != nil {
			t.Fatal("author", rec.Height)
		}
		s := rewardLedger{policy: distributionPolicy{Genesis: genesis, RewardAddress: ev.RewardAddress}}
		var c blockRecord
		c.ID, c.Height, c.Hash, c.Parent = rec.CandidateID, rec.Height, rec.BlockHash, ev.ParentHash
		replay := func(rule uint8) depositEvidence {
			p, h, err := s.readRewardProof(c, proofs, a, rule)
			if err != nil || h != rec.EvidenceHash || p.metadataHash != rec.MetadataHash || p.index != rec.EventIndex {
				t.Fatal("proof mismatch", rec.Height, err)
			}
			return p
		}
		before := replay(rec.FeeRule)
		if !matchesRewardProof(before, rec) {
			t.Fatal("committed amounts mismatch", rec.Height)
		}
		checked++
		if rec.SubsidyAtomic == "" {
			t.Logf("height=%d legacy subsidy only, excluded", rec.Height)
			continue
		}
		after := before
		if rec.FeeRule != feeRuleZeroTip {
			after = replay(feeRuleZeroTip)
		}
		delta := new(big.Int).Sub(after.nativeFees, before.nativeFees)
		if delta.Sign() < 0 || after.feeReview > before.feeReview {
			t.Fatal("fee regression", rec.Height)
		}
		if before.nativeFees.Sign() > 0 {
			credited++
		}
		remaining += after.feeReview
		if before.feeReview > 0 || before.nativeFees.Sign() > 0 {
			t.Logf("height=%d spec=%d rule=%d recordedAtomic=%s differenceAtomic=%s remaining=%d", rec.Height, ev.Runtime.SpecVersion, rec.FeeRule, before.nativeFees, delta, after.feeReview)
		}
		total.Add(total, delta)
	}
	if checked == 0 {
		t.Fatal("empty snapshot")
	}
	t.Logf("READ ONLY: blocks=%d blocksWithFees=%d differenceAtomic=%s remaining=%d", checked, credited, total, remaining)
	return total
}

func TestLocalFeeSnapshot(t *testing.T) {
	j := os.Getenv("NUMEN_OFFLINE_JOURNAL")
	if j == "" {
		t.Skip("optional copied journal prefix")
	}
	feeReport(t, j)
}

func TestFeeReconciliation(t *testing.T) {
	j := filepath.Join(t.TempDir(), "shares.jsonl")
	meta := payoutMetadata()
	mh := hashHex(meta)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(writeEvidence(j+".evidence", "metadata-"+mh[2:]+".scale", meta))
	a, _ := accountBytes(address)
	b, _ := accountBytes(otherWallet())
	for i, x := range []struct {
		height       uint64
		fee, deposit string
	}{
		{910419, "5921000750000000", "1184200150000000"},
		{920976, "7517376210000000", "1503475242000000"},
		{928699, "18704359430000000", "3740871886000000"},
		{1000000, "100", "20"},
	} {
		rt := runtimeIdentity{"numen-runtime", 10300, 1}
		subsidy := "16000000000000000000"
		if i == 3 {
			rt = runtimeIdentity{"numen-runtime", 10400, 2}
			subsidy = "20000000000000000000"
		}
		events := cat(comp(4), phase(1), []byte{3, 8}, a, le128(x.deposit), []byte{0},
			phase(1), []byte{3, 8}, a, le128("0"), []byte{0},
			phase(1), []byte{4, 0}, b, le128(x.fee), le128("0"), []byte{0},
			[]byte{1, 3, 8}, a, le128(subsidy), []byte{0})
		hash := hashHex(events)
		name := "block-" + hash[2:] + ".json"
		ev := rewardEvidence{Genesis: genesis, Height: x.height, BlockHash: hash, CandidateID: hash, RewardAddress: address, Runtime: rt, MetadataHash: mh, EventsScale: fmt.Sprintf("0x%x", events)}
		raw, err := json.Marshal(ev)
		must(err)
		must(writeEvidence(j+".evidence", name, raw))
		rec := rewardRecord{Height: x.height, BlockHash: hash, CandidateID: hash, MetadataHash: mh, EvidenceHash: hashHex(raw), EventIndex: 3, SubsidyAtomic: subsidy, RewardAtomic: subsidy, NativeFeeAtomic: "0", FeeReview: 1}
		if i == 3 {
			rec.FeeRule = feeRuleZeroTip
			rec.NativeFeeAtomic = "20"
			rec.RewardAtomic = "20000000000000000020"
			rec.FeeReview = 0
		}
		data, err := json.Marshal(rec)
		must(err)
		must(writeEvidence(j+".accounting/rewards", name, data))
	}
	for i := 0; i < 2; i++ {
		if feeReport(t, j).String() != "6428547278000000" {
			t.Fatal("unexpected gross difference")
		}
	}
}
