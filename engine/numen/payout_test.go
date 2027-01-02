package numen

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/internal/numenpayout"
)

func payoutMetadata() []byte {
	variantDef := func(v ...[]byte) []byte { return cat([]byte{1}, comp(len(v)), cat(v...)) }
	composite := func(v ...[]byte) []byte { return cat([]byte{0}, fields(v...)) }
	types := [][]byte{
		pt(0, nil, []byte{5, 3}), pt(1, nil, []byte{5, 5}), pt(2, nil, []byte{5, 7}),
		pt(3, nil, cat([]byte{3, 32, 0, 0, 0}, comp(0))),
		pt(4, []string{"sp_core", "crypto", "AccountId32"}, composite(fs("", 3))),
		pt(5, []string{"frame_system", "Phase"}, variantDef(vr("ApplyExtrinsic", 0, fs("", 1)), vr("Finalization", 1), vr("Initialization", 2))),
		pt(6, []string{"pallet_balances", "pallet", "Event"}, variantDef(vr("Deposit", 8, fs("who", 4), fs("amount", 2)), vr("Transfer", 11, fs("from", 4), fs("to", 4), fs("amount", 2)))),
		pt(7, []string{"frame_system", "pallet", "Event"}, variantDef(vr("ExtrinsicSuccess", 0), vr("ExtrinsicFailed", 1))),
		pt(8, []string{"pallet_utility", "pallet", "Event"}, variantDef(vr("BatchCompleted", 1), vr("BatchInterrupted", 0))),
		pt(9, []string{"pallet_transaction_payment", "pallet", "Event"}, variantDef(vr("TransactionFeePaid", 0, fs("who", 4), fs("actual_fee", 2), fs("tip", 2)))),
		pt(10, []string{"numen_runtime", "RuntimeEvent"}, variantDef(vr("Balances", 3, fs("", 6)), vr("System", 0, fs("", 7)), vr("Utility", 2, fs("", 8)), vr("TransactionPayment", 4, fs("", 9)))),
		pt(11, nil, cat([]byte{2}, comp(3))),
		pt(12, []string{"frame_system", "EventRecord"}, composite(fs("phase", 5), fs("event", 10), fs("topics", 11))),
		pt(13, []string{"sp_runtime", "multiaddress", "MultiAddress"}, variantDef(vr("Id", 0, fs("", 4)))),
		pt(14, nil, cat([]byte{6}, comp(2))),
		pt(15, []string{"pallet_balances", "pallet", "Call"}, variantDef(vr("transfer_keep_alive", 3, fs("dest", 13), fs("value", 14)))),
		pt(16, []string{"numen_runtime", "runtime", "RuntimeCall"}, variantDef(vr("Timestamp", 1, fs("", 21)), vr("Balances", 3, fs("", 15)), vr("Utility", 2, fs("", 18)))),
		pt(17, nil, cat([]byte{2}, comp(16))),
		pt(18, []string{"pallet_utility", "pallet", "Call"}, variantDef(vr("batch_all", 2, fs("calls", 17)))),
		pt(19, []string{"pallet_balances", "types", "AccountData"}, composite(fs("free", 2), fs("reserved", 2), fs("frozen", 2), fs("flags", 2))),
		pt(20, []string{"frame_system", "AccountInfo"}, composite(fs("nonce", 1), fs("consumers", 1), fs("providers", 1), fs("sufficients", 1), fs("data", 19))),
		pt(21, []string{"pallet_timestamp", "pallet", "Call"}, variantDef(vr("set", 0, fs("now", 14)))),
	}
	return cat([]byte("meta"), []byte{14}, comp(len(types)), cat(types...))
}
func phase(idx byte) []byte { return []byte{0, idx, 0, 0, 0} }
func eventTransfer(from, to []byte, amount string, idx byte) []byte {
	return cat(phase(idx), []byte{3, 11}, from, to, le128(amount), []byte{0})
}
func goodReceiptEvents(req numenpayout.Request, idx byte) []byte {
	from, _ := numenpayout.Account(req.Sender)
	v := [][]byte{}
	for _, a := range req.Recipients {
		to, _ := numenpayout.Account(a.Address)
		v = append(v, eventTransfer(from, to, a.AmountAtomic, idx))
	}
	v = append(v, cat(phase(idx), []byte{2, 1, 0}), cat(phase(idx), []byte{0, 0, 0}))
	return cat(comp(len(v)), cat(v...))
}
func feeEvents(account, other []byte) []byte {
	return cat(comp(7),
		// 100 total incl 10 tip => 18 subsidy from fee + 10 tip.
		phase(1), []byte{3, 8}, account, le128("18"), []byte{0},
		phase(1), []byte{3, 8}, account, le128("10"), []byte{0},
		phase(1), []byte{4, 0}, other, le128("100"), le128("10"), []byte{0},
		// second ambiguous group, should not count
		phase(2), []byte{3, 8}, account, le128("20"), []byte{0},
		phase(2), []byte{3, 8}, account, le128("99"), []byte{0},
		phase(2), []byte{4, 0}, other, le128("100"), le128("0"), []byte{0},
		// no transaction fee event at all
		phase(3), []byte{3, 8}, account, le128("1000"), []byte{0})
}
func TestNativeFeesAndPayoutEvidence(t *testing.T) {
	a, _ := numenpayout.Account(address)
	b, _ := numenpayout.Account(otherWallet())
	f, review, err := verifiedNativeFees(payoutMetadata(), feeEvents(a, b), a)
	if err != nil || f.String() != "28" || review != 1 {
		t.Fatalf("fees: %v %v %v", f, review, err)
	}
	req := numenpayout.Request{Genesis: "0x" + genesis, Sender: address, SpecVersion: 10300, TransactionVersion: 1, BirthHash: "0x" + strings.Repeat("a", 64), BirthHeight: 100, Recipients: []numenpayout.Recipient{{Address: otherWallet(), AmountAtomic: "123"}}}
	if err = validatePayoutCall(payoutMetadata(), req); err != nil {
		t.Fatal(err)
	}
	events := goodReceiptEvents(req, 1)
	if err = verifyPayoutEvents(payoutMetadata(), events, 1, req); err != nil {
		t.Fatal(err)
	}
	if err = verifyPayoutEvents(payoutMetadata(), events, 0, req); err == nil {
		t.Fatal("wrong extrinsic index paid")
	}
	req.Recipients[0].AmountAtomic = "124"
	if err = verifyPayoutEvents(payoutMetadata(), events, 1, req); err == nil {
		t.Fatal("wrong amount paid")
	}
	req.Recipients[0].AmountAtomic = "123"
	if err = verifyPayoutEvents(payoutMetadata(), cat(comp(4), events[1:], eventTransfer(a, b, "1", 1)), 1, req); err == nil {
		t.Fatal("extra transfer paid")
	}
	if err = verifyPayoutEvents(payoutMetadata(), events[:len(events)-1], 1, req); err == nil {
		t.Fatal("truncated evidence paid")
	}
}
func TestPayoutLostRPCFinalityRestart(t *testing.T) {
	t.Run("POOL", func(t *testing.T) { testPayoutLostRPCFinalityRestart(t, false, 10300, 1) })
	t.Run("SOLO", func(t *testing.T) { testPayoutLostRPCFinalityRestart(t, true, 10300, 1) })
	t.Run("POOL10400", func(t *testing.T) { testPayoutLostRPCFinalityRestart(t, false, 10400, 2) })
	t.Run("SOLO10400", func(t *testing.T) { testPayoutLostRPCFinalityRestart(t, true, 10400, 2) })
}
func testPayoutLostRPCFinalityRestart(t *testing.T, solo bool, spec, tx uint32) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{42}, 32))
	sender, _ := numenpayout.Address(key.Public().(ed25519.PublicKey))
	account, _ := numenpayout.Account(sender)
	recipient := otherWallet()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "signer.sock")
	birth := syntheticHeader("0x"+strings.Repeat("a", 64), 100, "11", account)
	birth.Digest.Logs = append(birth.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, make([]byte, 64))))
	birthHash := mustHash(t, birth)
	included := syntheticHeader(birthHash, 101, "22", account)
	included.Digest.Logs = append(included.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, make([]byte, 64))))
	includedHash := mustHash(t, included)
	metadata := payoutMetadata()
	var mu sync.Mutex
	submitted := 0
	finalHash := birthHash
	signed := ""
	expectedAmount := "20000000000000000000"
	if solo {
		expectedAmount = "19800000000000000000"
	}
	expectedReq := numenpayout.Request{Genesis: "0x" + genesis, Sender: sender, SpecVersion: spec, TransactionVersion: tx, BirthHash: birthHash, BirthHeight: 100, Nonce: 7, Recipients: []numenpayout.Recipient{{Address: recipient, AmountAtomic: expectedAmount}}}
	events := goodReceiptEvents(expectedReq, 0)
	if spec == 10400 {
		events = goodReceiptEvents(expectedReq, 1)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var req struct {
			Method string
			Params []any
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "chain_getBlockHash":
			if len(req.Params) == 0 {
				result = finalHash
			} else {
				switch req.Params[0] {
				case float64(0):
					result = "0x" + genesis
				case float64(100):
					result = birthHash
				case float64(101):
					result = includedHash
				}
			}
		case "chain_getFinalizedHead":
			result = finalHash
		case "chain_getHeader":
			if req.Params[0] == birthHash {
				result = birth
			} else {
				result = included
			}
		case "state_getRuntimeVersion":
			result = runtimeIdentity{"numen-runtime", spec, tx}
		case "state_getMetadata":
			result = numenpayout.Hex(metadata)
		case "state_getStorage":
			if req.Params[0] == systemEventsKey {
				result = numenpayout.Hex(events)
			} else if req.Params[0] == accountStorageKey(account) {
				result = numenpayout.Hex(cat([]byte{7, 0, 0, 0}, make([]byte, 12), le128("1000000000000000000000"), make([]byte, 48)))
			} else {
				t.Error("wrong storage key")
			}
		case "system_accountNextIndex":
			result = 7
		case "payment_queryInfo":
			result = map[string]any{"partialFee": "1"}
		case "system_dryRun":
			result = "0x0000"
		case "author_submitExtrinsic":
			submitted++
			signed = req.Params[0].(string)
			raw, _ := strictHex(signed)
			if err := expectedReq.Verify(raw); err != nil {
				t.Error(err)
			}
			// Must already exist before the first send.
			entries, _ := os.ReadDir(filepath.Join(dir, "payouts"))
			if len(entries) != 1 {
				t.Error("intent not committed before send")
			}
			finalHash = includedHash
			http.Error(w, "simulated lost response", 500)
			return
		case "chain_getBlock":
			header := birth
			xs := []string{}
			if req.Params[0] == includedHash {
				header = included
				xs = []string{signed}
				if spec == 10400 {
					xs = []string{"0x280501000b1647dbd4a201", signed}
				}
			}
			result = map[string]any{"block": map[string]any{"header": header, "extrinsics": xs}}
		default:
			t.Errorf("unexpected %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	})
	s := &rewardLedger{dir: dir, policy: distributionPolicy{Genesis: genesis, RewardAddress: sender, Mode: "pool"}, minimum: big.NewInt(1), status: "preview", probe: rewardProbe{UpdatedAt: time.Now().Unix(), Status: "ready", PayoutCallReady: true}, records: map[string]rewardRecord{"block": {FoundAt: time.Now().Unix() - 601, RewardAtomic: "20000000000000000000", FeeAtomic: "0", Allocations: []rewardAllocation{{Address: recipient, AmountAtomic: "20000000000000000000"}}}}}
	if solo {
		s.minimum = new(big.Int).SetUint64(2100000000000000000)
		// 21 NUMN threshold intentionally exceeds the 19.8 NUMN SOLO reward.
		s.minimum.Mul(s.minimum, big.NewInt(10))
		s.policyID = "p"
		s.policies = map[string]distributionPolicy{"s": {Mode: "solo"}}
		s.records = map[string]rewardRecord{
			"0x" + strings.Repeat("b", 64): {PolicyID: "s", Height: 99, FoundAt: time.Now().Unix() - 601, RewardAtomic: "20000000000000000000", FeeAtomic: "200000000000000000", Allocations: []rewardAllocation{{Address: recipient, AmountAtomic: expectedAmount}}},
			"pool-credit":                  {PolicyID: "p", Height: 98, FoundAt: time.Now().Unix() - 601, RewardAtomic: "10", FeeAtomic: "0", Allocations: []rewardAllocation{{Address: recipient, AmountAtomic: "10"}}},
		}
	}
	p, err := openPayoutLedger(s)
	if err != nil {
		t.Fatal(err)
	}
	s.payouts = p
	opts := &config.NumenPayoutOptions{Enabled: true, ConfirmGenesis: "0x" + genesis, SignerSocket: socket, MaxBatchRecipients: 16, MaxBatchAtomic: "100000000000000000000", MaxFeeAtomic: "100", ReserveAtomic: "1", IntervalSeconds: 30}
	if err = p.configure(opts, genesis); err != nil {
		t.Fatal(err)
	}
	p.startPoolClock(time.Now().Add(-poolRoundInterval - time.Second))
	e := New()
	e.rpc = rpcClient{"http://test.invalid", &http.Client{Transport: payoutRoundTripper(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Result(), nil
	})}}
	e.payoutSign = func(_ context.Context, _ string, req numenpayout.Request) ([]byte, error) { return req.Sign(key) }
	e.genesis = genesis
	e.poolAddress = sender
	e.ledger = s
	if err = e.payoutTick(); err == nil {
		t.Fatal("lost response not surfaced")
	}
	pending := p.pending()
	if pending == nil || pending.Progress.State != "pending" || (solo && (pending.Intent.Mode != "solo" || pending.Intent.SoloBlock != "0x"+strings.Repeat("b", 64))) || (!solo && pending.Intent.Mode != "pool") {
		t.Fatal("unresolved batch not reserved")
	}
	expectedOutstanding := "0"
	if solo {
		expectedOutstanding = "10"
	}
	avail, paid, held := s.availableLocked()
	if avail[recipient].String() != expectedOutstanding || paid[recipient] != nil || held[recipient].String() != expectedAmount {
		t.Fatal("bad pending balance")
	}
	// Simulate process restart before chain receipt reconciliation.
	p2, err := openPayoutLedger(s)
	if err != nil {
		t.Fatal(err)
	}
	s.payouts = p2
	if err = e.payoutTick(); err != nil {
		t.Fatal(err)
	} // disabled still scans pending, no send
	if p2.pending() != nil {
		t.Fatal("pending not finalized")
	}
	avail, paid, held = s.availableLocked()
	if avail[recipient].String() != expectedOutstanding || paid[recipient].String() != expectedAmount || held[recipient] != nil {
		t.Fatal("bad finalized balance")
	}
	p3, err := openPayoutLedger(s)
	if err != nil {
		t.Fatal(err)
	}
	s.payouts = p3
	if spec == 10400 {
		if p3.items[pending.ID].Progress.PaidAt != 1798867470 {
			t.Fatal("timestamp lost on restart")
		}
		rows, _, err := e.RecentPayouts(0)
		if err != nil || len(rows) != 1 || rows[0].Recipient != recipient || rows[0].PaidAt != 1798867470 {
			t.Fatal("missing persisted timestamp", rows, err)
		}
	}
	if err = p3.configure(opts, genesis); err != nil {
		t.Fatal(err)
	}
	if err = e.payoutTick(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if submitted != 1 || len(p3.items) != 1 {
		t.Fatalf("duplicate payout %d", submitted)
	}
	// Corrupting the finalized receipt must prevent automatic payment startup.
	for _, item := range p3.items {
		if err := os.WriteFile(filepath.Join(p3.dir, item.ID, "receipt.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = openPayoutLedger(s); err == nil {
		t.Fatal("corrupt receipt accepted")
	}
}
func TestMixedPolicyWindow(t *testing.T) {
	dir := t.TempDir()
	j := filepath.Join(dir, "shares.jsonl")
	blocks, err := openBlockStore(j+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	defer blocks.file.Close()
	s, err := openRewardLedger(j+".accounting", genesis, address, nil, blocks)
	if err != nil {
		t.Fatal(err)
	}
	solo := s.modeIDs["solo"]
	if solo == s.policyID || solo == "" {
		t.Fatal("missing independent solo policy")
	}
	pre := "0x" + strings.Repeat("a", 64)
	head := "0x" + strings.Repeat("b", 64)
	nonce := strings.Repeat("0", 63) + "1"
	work := strings.Repeat("0", 64)
	c := blockRecord{PolicyID: solo, PreHash: pre, Parent: head, Seal: reverseHexBytes(nonce) + work, Worker: otherWallet(), NetworkDifficulty: "10", ShareDifficulty: 4}
	f, err := os.Create(j)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	_ = enc.Encode(taggedShare{Status: "share", Worker: address, PreHash: pre, Nonce: strings.Repeat("0", 63) + "2", Work: work, Diff: 9, Policy: s.policyID, Head: head, Network: "10"})
	_ = enc.Encode(taggedShare{Status: "share", Worker: c.Worker, PreHash: pre, Nonce: nonce, Work: work, Diff: 4, Policy: solo, Head: head, Network: "10"})
	f.Close()
	w, sum, _, err := s.window(j, c)
	if err != nil || len(w) != 1 || sum.String() != "4" || w[c.Worker].String() != "4" {
		t.Fatal(w, sum, err)
	}
	c.PolicyID = s.policyID
	if _, _, _, err = s.window(j, c); err == nil {
		t.Fatal("solo candidate credited using POOL scope")
	}
}

type payoutRoundTripper func(*http.Request) (*http.Response, error)

func (f payoutRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
