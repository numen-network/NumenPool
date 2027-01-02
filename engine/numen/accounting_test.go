package numen

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mr-tron/base58"
	"github.com/numen-network/numen-pool/config"
	"golang.org/x/crypto/blake2b"
)

func comp(n int) []byte { return compactU32(uint32(n)) }
func cat(xs ...[]byte) []byte {
	var r []byte
	for _, x := range xs {
		r = append(r, x...)
	}
	return r
}
func txt(x string) []byte { return cat(comp(len(x)), []byte(x)) }
func strs(xs ...string) []byte {
	r := comp(len(xs))
	for _, s := range xs {
		r = append(r, txt(s)...)
	}
	return r
}
func fs(name string, id int) []byte {
	var n []byte
	if name != "" {
		n = cat([]byte{1}, txt(name))
	} else {
		n = []byte{0}
	}
	return cat(n, comp(id), []byte{0, 0}) // absent type_name, empty docs
}
func fields(xs ...[]byte) []byte { return cat(comp(len(xs)), cat(xs...)) }
func vr(name string, index byte, ff ...[]byte) []byte {
	return cat(txt(name), fields(ff...), []byte{index, 0})
}
func pt(id int, path []string, def []byte) []byte {
	return cat(comp(id), strs(path...), []byte{0}, def, []byte{0})
}
func eventFixture() []byte {
	// Deliberately non-default enum indexes, just like a portable registry which
	// can change when pallets are reordered. Includes a nested skipped event.
	types := [][]byte{
		pt(0, nil, []byte{5, 3}), // u8
		pt(1, []string{"sp_core", "crypto", "AccountId32"}, cat([]byte{0}, fields(fs("", 2)))),
		pt(2, nil, []byte{3, 32, 0, 0, 0, 0}), // [u8;32]
		pt(3, nil, []byte{5, 7}),              // u128
		pt(4, []string{"frame_system", "Phase"}, cat([]byte{1, 12}, vr("ApplyExtrinsic", 0, fs("", 5)), vr("Finalization", 1), vr("Initialization", 2))),
		pt(5, nil, []byte{5, 5}), // u32
		pt(6, []string{"pallet_balances", "pallet", "Event"}, cat([]byte{1, 8}, vr("Deposit", 8, fs("who", 1), fs("amount", 3)), vr("Transfer", 11, fs("from", 1), fs("to", 1), fs("amount", 3)))),
		pt(7, []string{"numen_runtime", "RuntimeEvent"}, cat([]byte{1, 8}, vr("Balances", 42, fs("", 6)), vr("Other", 99, fs("", 9)))),
		pt(8, nil, []byte{2, 8}),  // vec [u8;32] topics
		pt(9, nil, []byte{2, 12}), // vec u128
		pt(10, []string{"frame_system", "EventRecord"}, cat([]byte{0}, fields(fs("phase", 4), fs("event", 7), fs("topics", 8)))),
	}
	return cat([]byte("meta"), []byte{14}, comp(len(types)), cat(types...))
}
func le128(s string) []byte {
	n, _ := new(big.Int).SetString(s, 10)
	b := n.FillBytes(make([]byte, 16))
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return b
}
func eventsFixture(account []byte, subsidy string) []byte {
	// An ApplyExtrinsic deposit of the same address (fees etc.) must never count.
	// An unrelated transfer and another enum are skipped safely.
	return cat(comp(4),
		[]byte{0, 0, 0, 0, 0, 42, 8}, account, le128("1000"), []byte{0},
		[]byte{0, 1, 0, 0, 0, 42, 11}, make([]byte, 32), account, le128("999"), []byte{0},
		[]byte{1, 99, 4}, le128("42"), []byte{0},
		[]byte{1, 42, 8}, account, le128(subsidy), []byte{0})
}
func otherWallet() string {
	b, _ := base58.Decode(address)
	b[7] ^= 1
	h := blake2b.Sum512(append([]byte("SS58PRE"), b[:34]...))
	copy(b[34:], h[:2])
	return base58.Encode(b)
}
func TestDecodeSubsidyMetadataAndEvents(t *testing.T) {
	acct, _ := accountBytes(address)
	meta := eventFixture()
	reward := "20000000000000000000"
	rt := runtimeIdentity{"numen-runtime", 10300, 1}
	ev := eventsFixture(acct, reward)
	got, err := decodeSubsidy(meta, ev, acct, rt, 894400)
	if err != nil || got.amount.String() != reward || got.index != 3 {
		t.Fatalf("decode failed: %+v %v", got, err)
	}
	meta15 := append([]byte(nil), meta...)
	meta15[4] = 15
	if _, err = decodeSubsidy(meta15, ev, acct, rt, 894400); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{
		"zero amount": eventsFixture(acct, "0"), "truncated": ev[:len(ev)-1], "trailing": append(append([]byte(nil), ev...), 0),
		"two deposits": cat(comp(5), ev[1:], []byte{1, 42, 8}, acct, le128(reward), []byte{0}),
	} {
		if _, err = decodeSubsidy(meta, bad, acct, rt, 894400); err == nil {
			t.Fatal("accepted", name)
		}
	}
	if _, err = decodeSubsidy(meta, ev, acct, runtimeIdentity{"numen-runtime", 10301, 1}, 894400); err == nil {
		t.Fatal("unknown runtime credited")
	}
	if _, err = decodeSubsidy(meta, ev, make([]byte, 32), rt, 894400); err == nil {
		t.Fatal("wrong miner credited")
	}
}
func TestRewardWindowLedgerRestartAndPreview(t *testing.T) {
	d := t.TempDir()
	journal := filepath.Join(d, "shares.jsonl")
	blocks, err := openBlockStore(journal+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	defer blocks.file.Close()
	s, err := openRewardLedger(journal+".accounting", genesis, address, &config.NumenAccountingOptions{FeeBPS: 100, Mode: "pool", POOLMultiplier: 2, MinimumPayoutAtomic: "1"}, blocks)
	if err != nil {
		t.Fatal(err)
	}
	head := "0x" + strings.Repeat("b", 64)
	pre := strings.Repeat("c", 64)
	j := &job{head: head, pre: pre, diff: big.NewInt(10)}
	nonce := strings.Repeat("0", 63) + "4"
	work := strings.Repeat("0", 64)
	id, err := blocks.Add(j, address+".rig", nonce, work, 4, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	hash := "0x" + strings.Repeat("d", 64)
	if err = blocks.observe(id, "finalized", hash, 894400, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if err = blocks.evidenceCaptured(id); err != nil {
		t.Fatal(err)
	}
	c := blocks.records[id]
	w2 := otherWallet()
	if !addressValid(w2) {
		t.Fatal("other wallet")
	}
	rows := []taggedShare{
		{Status: "share", Worker: address, PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "1", Work: work, Diff: 9, Policy: "legacy", Head: head, Network: "10"},
		{Status: "share", Worker: address, PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "1", Work: work, Diff: 9, Policy: s.policyID, Head: head, Network: "10"},
		{Status: "share", Worker: w2 + ".x", PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "2", Work: work, Diff: 9, Policy: s.policyID, Head: head, Network: "10"},
		{Status: "share", Worker: w2 + ".x", PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "3", Work: work, Diff: 7, Policy: s.policyID, Head: head, Network: "10"},
		{Status: "share", Worker: c.Worker, PreHash: c.PreHash, Nonce: nonce, Work: work, Diff: 4, Policy: s.policyID, Head: head, Network: "10"},
		{Status: "share", Worker: address, PreHash: c.PreHash, Nonce: strings.Repeat("0", 63) + "5", Work: work, Diff: 10, Policy: s.policyID, Head: head, Network: "10"},
	}
	f, err := os.Create(journal)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for _, r := range rows {
		if err = enc.Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	f.Close()
	ws, sum, target, err := s.window(journal, c)
	if err != nil || sum.String() != "20" || target.String() != "20" || ws[address].String() != "4" || ws[w2].String() != "16" {
		t.Fatalf("window %v %v %v %v", ws, sum, target, err)
	}
	// Exact deterministic remainder with atomic amounts.
	fee, p, err := allocate(big.NewInt(7), 0, map[string]*big.Int{address: big.NewInt(1), w2: big.NewInt(2)}, big.NewInt(3))
	if err != nil || fee.Sign() != 0 || len(p) != 2 {
		t.Fatal(p, err)
	}
	amounts := map[string]string{}
	for _, a := range p {
		amounts[a.Address] = a.AmountAtomic
	}
	if amounts[address] != "2" || amounts[w2] != "5" {
		t.Fatal(amounts)
	}
	acct, _ := accountBytes(address)
	evidenceDir := journal + ".evidence"
	meta := eventFixture()
	mh := hashHex(meta)
	if err = writeEvidence(evidenceDir, "metadata-"+mh[2:]+".scale", meta); err != nil {
		t.Fatal(err)
	}
	ev := rewardEvidence{Genesis: genesis, BlockHash: hash, Height: c.Height, ParentHash: c.Parent, CandidateID: c.ID, RewardAddress: address, Runtime: runtimeIdentity{"numen-runtime", 10300, 1}, MetadataHash: mh, EventsScale: "0x" + hex.EncodeToString(eventsFixture(acct, "20000000000000000000"))}
	evidence, _ := jsonBytes(ev)
	if err = writeEvidence(evidenceDir, "block-"+hash[2:]+".json", evidence); err != nil {
		t.Fatal(err)
	}
	e := New()
	e.ledger = s
	e.blocks = blocks
	e.journalPath = journal
	e.evidenceDirectory = evidenceDir
	e.reconcileAccounting()
	e.reconcileAccounting()
	got := e.AccountingStatus()
	if got.AccountedBlocks != 1 || got.RewardAtomic != "20000000000000000000" || got.FeeAtomic != "200000000000000000" || got.AllocatedAtomic != "19800000000000000000" || got.PaidAtomic != "0" || got.AutoPaymentEnabled {
		t.Fatalf("%+v", got)
	}
	m, err := e.MinerAccounting(address)
	if err != nil || m.AccountedAtomic != "3960000000000000000" || m.Blocks != 1 {
		t.Fatalf("%+v %v", m, err)
	}
	preview, err := os.ReadFile(filepath.Join(s.dir, "payout-preview.json"))
	if err != nil || !bytes.Contains(preview, []byte("preview_only_not_a_transaction")) {
		t.Fatal(err)
	}
	reopened, err := openRewardLedger(s.dir, genesis, address, &config.NumenAccountingOptions{FeeBPS: 100, Mode: "pool", POOLMultiplier: 2, MinimumPayoutAtomic: "1"}, blocks)
	if err != nil {
		t.Fatal(err)
	}
	e.ledger = reopened
	e.reconcileAccounting()
	if e.AccountingStatus().AccountedBlocks != 1 {
		t.Fatal("double credited")
	}
	after, _ := os.ReadFile(filepath.Join(s.dir, "payout-preview.json"))
	if !bytes.Equal(preview, after) {
		t.Fatal("preview changed after restart")
	}
	if _, err = openRewardLedger(s.dir, genesis, address, nil, blocks); err == nil {
		t.Fatal("changed policy accepted")
	}
	// Explicit versioned fee change preserves the previously verified credit
	// and legacy candidate policy while carrying same-mode share work forward.
	changed, err := openRewardLedger(s.dir, genesis, address, &config.NumenAccountingOptions{VersionedFees: true, FeeBPS: 250, Mode: "pool", POOLMultiplier: 2, MinimumPayoutAtomic: "1"}, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if changed.policyID == s.policyID || changed.candidatePolicy(c) != s.policyID || len(changed.records) != 1 {
		t.Fatal("legacy credit or policy lost")
	}
	if got := changed.records[hash].FeeAtomic; got != "200000000000000000" {
		t.Fatalf("old commission changed: %s", got)
	}
	oldPolicy, ok := changed.policyFor(s.policyID)
	if !ok || oldPolicy.FeeBPS != 100 {
		t.Fatal("old policy missing")
	}
	if _, err = openRewardLedger(s.dir, genesis, address, &config.NumenAccountingOptions{VersionedFees: true, FeeBPS: 300, Mode: "pool", POOLMultiplier: 2, MinimumPayoutAtomic: "1"}, blocks); err != nil {
		t.Fatal("second change", err)
	}
	// A separate SOLO policy uses only the finder, never the full share window.
	solo := &rewardLedger{policy: distributionPolicy{Mode: "solo", POOLMultiplier: 1}, policyID: s.policyID}
	ws, sum, target, err = solo.window(journal, c)
	if err != nil || len(ws) != 1 || ws[address].String() != "4" || sum.Cmp(target) != 0 {
		t.Fatal(ws, sum, target, err)
	}
	legacy := &rewardLedger{policy: solo.policy, policyID: "other"}
	if _, _, _, err = legacy.window(journal, c); err == nil {
		t.Fatal("legacy candidate wrongly credited")
	}
	if err = blocks.migrate(journal); err != nil {
		t.Fatal(err)
	}
	if err = blocks.file.Close(); err != nil {
		t.Fatal(err)
	}
	original := &config.Options{PoolAddress: &config.Recipient{Address: address}, Numen: &config.NumenOptions{Journal: journal, GenesisHash: "0x" + genesis, Accounting: &config.NumenAccountingOptions{VersionedFees: true, FeeBPS: 300, Mode: "pool", POOLMultiplier: 2, MinimumPayoutAtomic: "1"}}}
	if err = CheckWalletRotation(original); err == nil || !strings.Contains(err.Error(), "unpaid miner balance") {
		t.Fatalf("rotation should reject unpaid external credit: %v", err)
	}
}

func TestDynamicSubsidyAmounts(t *testing.T) {
	acct, _ := accountBytes(address)
	rt := runtimeIdentity{"numen-runtime", 10300, 1}
	for _, tc := range []struct {
		height uint64
		reward string
	}{
		{894689, "16000000000000000000"},
		{900000, "20000000000000000000"},
		{12500000, "10000000000000000000"},
		{25000000, "5000000000000000000"},
		{50000000, "1250000000000000000"},
	} {
		got, err := decodeSubsidy(eventFixture(), eventsFixture(acct, tc.reward), acct, rt, tc.height)
		if err != nil || got.amount.String() != tc.reward {
			t.Fatalf("height %d: %+v %v", tc.height, got, err)
		}
	}
}
