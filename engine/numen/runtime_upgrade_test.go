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
	"testing"
	"time"

	"github.com/numen-network/numen-pool/internal/numenpayout"
)

var (
	previousRuntime = runtimeIdentity{"numen-runtime", 10300, 1}
	currentRuntime  = runtimeIdentity{"numen-runtime", 10400, 2}
	upgradeKey      = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{42}, 32))
)

// signAs produces what the build for that runtime signed. Signing for an
// earlier runtime is refused, so the signature is replaced in the encoding.
func signAs(t *testing.T, req numenpayout.Request) []byte {
	t.Helper()
	current := req
	current.SpecVersion, current.TransactionVersion = currentRuntime.SpecVersion, currentRuntime.TransactionVersion
	raw, err := current.Sign(upgradeKey)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := req.Payload()
	if err != nil {
		t.Fatal(err)
	}
	r := scale(raw)
	r.compact()
	copy(raw[r.p+35:], ed25519.Sign(upgradeKey, payload))
	return raw
}

// upgradeChain is a finalized chain whose runtime changes at one height.
type upgradeChain struct {
	t         *testing.T
	sender    string
	account   []byte
	first     uint64
	upgraded  uint64 // first height whose state holds the current runtime
	headers   []rpcHeader
	hashes    []string
	extrinsic map[uint64]string
	events    map[uint64][]byte
	nonce     byte
	submitted int
}

func newUpgradeChain(t *testing.T, first, last, upgraded uint64) *upgradeChain {
	sender, _ := numenpayout.Address(upgradeKey.Public().(ed25519.PublicKey))
	account, _ := numenpayout.Account(sender)
	c := &upgradeChain{t: t, sender: sender, account: account, first: first, upgraded: upgraded, extrinsic: map[uint64]string{}, events: map[uint64][]byte{}}
	parent := "0x" + strings.Repeat("a", 64)
	for n := first; n <= last; n++ {
		h := syntheticHeader(parent, n, "11", account)
		h.Digest.Logs = append(h.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, make([]byte, 64))))
		parent = mustHash(t, h)
		c.headers, c.hashes = append(c.headers, h), append(c.hashes, parent)
	}
	return c
}
func (c *upgradeChain) hash(height uint64) string { return c.hashes[height-c.first] }
func (c *upgradeChain) height(hash any) uint64 {
	for i, h := range c.hashes {
		if h == hash {
			return c.first + uint64(i)
		}
	}
	c.t.Errorf("unknown block %v", hash)
	return c.first
}
func (c *upgradeChain) runtimeAt(height uint64) runtimeIdentity {
	if height < c.upgraded {
		return previousRuntime
	}
	return currentRuntime
}
func (c *upgradeChain) request(rt runtimeIdentity, birth uint64, nonce uint32, value string) numenpayout.Request {
	return numenpayout.Request{Genesis: "0x" + genesis, Sender: c.sender, SpecVersion: rt.SpecVersion, TransactionVersion: rt.TransactionVersion, BirthHash: c.hash(birth), BirthHeight: birth, Nonce: nonce, Recipients: []numenpayout.Recipient{{Address: otherWallet(), AmountAtomic: value}}}
}
func (c *upgradeChain) include(height uint64, req numenpayout.Request, raw []byte) {
	to, _ := numenpayout.Account(req.Recipients[0].Address)
	c.extrinsic[height] = numenpayout.Hex(raw)
	c.events[height] = cat(comp(4),
		eventTransfer(c.account, to, req.Recipients[0].AmountAtomic, 0),
		phase(0), []byte{4, 0}, c.account, le128("5"), le128("0"), []byte{0},
		phase(0), []byte{2, 1, 0}, phase(0), []byte{0, 0, 0})
}
func (c *upgradeChain) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Method string
		Params []any
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	last := c.first + uint64(len(c.hashes)) - 1
	var result any
	switch req.Method {
	case "chain_getBlockHash":
		if len(req.Params) == 0 {
			result = c.hash(last)
		} else if n := uint64(req.Params[0].(float64)); n == 0 {
			result = "0x" + genesis
		} else {
			result = c.hash(n)
		}
	case "chain_getFinalizedHead":
		result = c.hash(last)
	case "chain_getHeader":
		result = c.headers[c.height(req.Params[0])-c.first]
	case "state_getRuntimeVersion":
		result = c.runtimeAt(c.height(req.Params[0]))
	case "state_getMetadata":
		result = numenpayout.Hex(payoutMetadata())
	case "state_getStorage":
		if req.Params[0] == systemEventsKey {
			result = numenpayout.Hex(c.events[c.height(req.Params[1])])
		} else {
			result = numenpayout.Hex(cat([]byte{c.nonce, 0, 0, 0}, make([]byte, 12), le128("1000000000000000000000"), make([]byte, 48)))
		}
	case "chain_getBlock":
		n := c.height(req.Params[0])
		xs := []string{}
		if x := c.extrinsic[n]; x != "" {
			xs = append(xs, x)
		}
		result = map[string]any{"block": map[string]any{"header": c.headers[n-c.first], "extrinsics": xs}}
	case "author_submitExtrinsic":
		c.submitted++
	default:
		c.t.Errorf("unexpected %s", req.Method)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
}
func (c *upgradeChain) engine(s *rewardLedger) *Engine {
	e := New()
	e.rpc = rpcClient{"http://test.invalid", &http.Client{Transport: payoutRoundTripper(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w.Result(), nil
	})}}
	e.genesis, e.poolAddress, e.ledger = genesis, c.sender, s
	return e
}

func upgradeLedger(t *testing.T, sender string) *rewardLedger {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	found := time.Now().Unix() - 3600
	credit := func(policy, value string, height uint64) rewardRecord {
		return rewardRecord{PolicyID: policy, Height: height, FoundAt: found, RewardAtomic: value, FeeAtomic: "0", Allocations: []rewardAllocation{{Address: otherWallet(), AmountAtomic: value}}}
	}
	return &rewardLedger{dir: dir, policyID: "p", policy: distributionPolicy{Genesis: genesis, RewardAddress: sender, Mode: "pool"}, policies: map[string]distributionPolicy{"s": {Mode: "solo"}}, minimum: big.NewInt(1), status: "preview", probe: rewardProbe{Status: "ready"}, records: map[string]rewardRecord{
		"pool-credit":                  credit("p", "1000", 90),
		"0x" + strings.Repeat("b", 64): credit("s", "700", 91),
	}}
}

// storeIntent writes an intent with the full metadata hash, as the build for
// the previous runtime did.
func storeIntent(t *testing.T, s *rewardLedger, mode string, req numenpayout.Request) payoutItem {
	t.Helper()
	raw := signAs(t, req)
	i := payoutIntent{Mode: mode, CreatedAt: time.Now().Unix() - 60, Request: req, Extrinsic: numenpayout.Hex(raw), Hash: hashHex(raw), FeeAtomic: "5", MetadataHash: hashHex(payoutMetadata())}
	if mode == "solo" {
		i.SoloBlock = "0x" + strings.Repeat("b", 64)
	} else {
		i.PoolCutoff = i.CreatedAt
	}
	b, err := jsonBytes(i)
	if err != nil {
		t.Fatal(err)
	}
	item := payoutItem{ID: hashHex(b)[2:], Intent: i, Progress: payoutProgress{State: "pending", NextHeight: req.BirthHeight}}
	if err = writeEvidence(filepath.Join(s.dir, "payouts", item.ID), "intent.json", b); err != nil {
		t.Fatal(err)
	}
	return item
}
func storeProgress(t *testing.T, s *rewardLedger, i payoutItem) {
	t.Helper()
	b, _ := jsonBytes(i.Progress)
	if err := atomicReplace(filepath.Join(s.dir, "payouts", i.ID), "progress.json", b); err != nil {
		t.Fatal(err)
	}
}
func storePaid(t *testing.T, s *rewardLedger, c *upgradeChain, i payoutItem, height uint64, rt runtimeIdentity) {
	t.Helper()
	b, _ := jsonBytes(payoutReceipt{Genesis: i.Intent.Request.Genesis, ID: i.ID, BlockHash: c.hash(height), Height: height, ExtrinsicHash: i.Intent.Hash, Runtime: rt, Metadata: numenpayout.Hex(payoutMetadata()), Events: numenpayout.Hex(c.events[height])})
	if err := writeEvidence(filepath.Join(s.dir, "payouts", i.ID), "receipt.json", b); err != nil {
		t.Fatal(err)
	}
	i.Progress = payoutProgress{State: "paid", NextHeight: height + 1, FinalizedHeight: height, FinalizedHash: c.hash(height), ReceiptHash: hashHex(b)}
	storeProgress(t, s, i)
}
func modeValue(mode string) string {
	if mode == "solo" {
		return "700" // a SOLO payout settles the whole block
	}
	return "300"
}
func openUpgraded(t *testing.T, s *rewardLedger) *payoutLedger {
	t.Helper()
	p, err := openPayoutLedger(s)
	if err != nil {
		t.Fatal(err)
	}
	s.payouts = p
	if _, err = p.modeState(s); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPreviousRuntimePayoutsSurviveRestart(t *testing.T) {
	for _, mode := range []string{"pool", "solo"} {
		t.Run("paid/"+mode, func(t *testing.T) {
			c := newUpgradeChain(t, 100, 104, 103)
			s := upgradeLedger(t, c.sender)
			req := c.request(previousRuntime, 100, 0, modeValue(mode))
			i := storeIntent(t, s, mode, req)
			c.include(101, req, signAs(t, req))
			storePaid(t, s, c, i, 101, previousRuntime)
			openUpgraded(t, s)
			if _, paid, _ := s.availableLocked(); paid[otherWallet()].String() != modeValue(mode) {
				t.Fatal("historical payment lost")
			}
		})
		t.Run("expired/"+mode, func(t *testing.T) {
			c := newUpgradeChain(t, 100, 104, 103)
			s := upgradeLedger(t, c.sender)
			i := storeIntent(t, s, mode, c.request(previousRuntime, 100, 0, modeValue(mode)))
			i.Progress = payoutProgress{State: "expired", NextHeight: 100 + numenpayout.EraPeriod}
			storeProgress(t, s, i)
			p := openUpgraded(t, s)
			if p.pending() != nil || p.items[i.ID].Progress.State != "expired" {
				t.Fatal("expired payout changed")
			}
		})
		t.Run("pending included before upgrade/"+mode, func(t *testing.T) {
			c := newUpgradeChain(t, 100, 104, 103)
			s := upgradeLedger(t, c.sender)
			req := c.request(previousRuntime, 100, 0, modeValue(mode))
			i := storeIntent(t, s, mode, req)
			// Parent 102 is the last state with the previous runtime.
			c.include(103, req, signAs(t, req))
			openUpgraded(t, s)
			if err := c.engine(s).payoutTick(); err != nil {
				t.Fatal(err)
			}
			if p := openUpgraded(t, s); p.items[i.ID].Progress.State != "paid" || p.items[i.ID].Progress.FinalizedHeight != 103 {
				t.Fatalf("not reconciled: %+v", p.items[i.ID].Progress)
			}
		})
		t.Run("pending expires after upgrade/"+mode, func(t *testing.T) {
			c := newUpgradeChain(t, 100, 170, 103)
			s := upgradeLedger(t, c.sender)
			i := storeIntent(t, s, mode, c.request(previousRuntime, 100, 0, modeValue(mode)))
			p := openUpgraded(t, s)
			p.enabled = true // must not be broadcast, even with payouts on
			e := c.engine(s)
			for n := 0; n < 20 && p.pending() != nil; n++ {
				if err := e.payoutTick(); err != nil {
					t.Fatal(err)
				}
			}
			if p.items[i.ID].Progress.State != "expired" || c.submitted != 0 {
				t.Fatalf("state %s, submitted %d", p.items[i.ID].Progress.State, c.submitted)
			}
			_, _, held := s.availableLocked()
			if held[otherWallet()] != nil {
				t.Fatal("expired payout still reserved")
			}
		})
	}
}

func TestPreviousRuntimeCannotBeBroadcast(t *testing.T) {
	c := newUpgradeChain(t, 100, 104, 103)
	s := upgradeLedger(t, c.sender)
	i := storeIntent(t, s, "pool", c.request(previousRuntime, 100, 0, "300"))
	p := openUpgraded(t, s)
	p.enabled = true
	e := c.engine(s)
	if err := e.submitPending(context.Background(), i); err != nil {
		t.Fatal(err)
	}
	if err := broadcastStoredPayout(context.Background(), e.rpc, i.Intent); err == nil {
		t.Fatal("previous runtime accepted for broadcast")
	}
	if c.submitted != 0 {
		t.Fatal("previous runtime transaction submitted")
	}
	if _, _, err := e.metadataAt(context.Background(), c.hash(102)); err == nil {
		t.Fatal("previous runtime accepted for new payouts")
	}
	if rt, _, err := e.historicalMetadataAt(context.Background(), c.hash(102)); err != nil || rt != previousRuntime {
		t.Fatal(rt, err)
	}
}

func TestReceiptRuntimeMustMatchIntent(t *testing.T) {
	c := newUpgradeChain(t, 100, 104, 103)
	for _, v := range [][2]runtimeIdentity{{previousRuntime, currentRuntime}, {currentRuntime, previousRuntime}, {previousRuntime, {"other", 10300, 1}}} {
		s := upgradeLedger(t, c.sender)
		req := c.request(v[0], 100, 0, "300")
		i := storeIntent(t, s, "pool", req)
		c.include(101, req, signAs(t, req))
		storePaid(t, s, c, i, 101, v[1])
		if _, err := openPayoutLedger(s); err == nil {
			t.Fatalf("intent %v accepted with receipt %v", v[0], v[1])
		}
	}
}

func TestRecoverPayoutsAcrossRuntimes(t *testing.T) {
	t.Setenv("NUMEN_RESTORE_DEDICATED_WALLET", "1")
	c := newUpgradeChain(t, 100, 106, 103)
	// Height 103 executes on parent state 102 and is the last block of the
	// previous runtime; 104 is the first block of the current one.
	older, boundary, newer := c.request(previousRuntime, 100, 0, "100"), c.request(previousRuntime, 101, 1, "200"), c.request(currentRuntime, 103, 2, "300")
	c.include(101, older, signAs(t, older))
	c.include(103, boundary, signAs(t, boundary))
	c.include(104, newer, signAs(t, newer))
	c.nonce = 3
	ledger := func() *rewardLedger {
		// Recovered payouts carry no mode, so only one may have credits.
		s := upgradeLedger(t, c.sender)
		delete(s.records, "0x"+strings.Repeat("b", 64))
		return s
	}
	s := ledger()
	p := openUpgraded(t, s)
	e := c.engine(s)
	final, err := e.chainPoint(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.recoverMissingPayouts(context.Background(), final, 3); err != nil {
		t.Fatal(err)
	}
	for _, items := range []map[string]payoutItem{p.items, openUpgraded(t, s).items} {
		got := map[uint32]uint32{}
		for _, i := range items {
			if i.Progress.State != "paid" {
				t.Fatal(i.Progress.State)
			}
			got[i.Intent.Request.Nonce] = i.Intent.Request.SpecVersion
		}
		if len(got) != 3 || got[0] != 10300 || got[1] != 10300 || got[2] != 10400 {
			t.Fatalf("recovered %v", got)
		}
	}
	// A transaction signed for the wrong side of the upgrade is not accepted.
	bad := c.request(currentRuntime, 101, 1, "200")
	c.include(103, bad, signAs(t, bad))
	s = ledger()
	openUpgraded(t, s)
	if err = c.engine(s).recoverMissingPayouts(context.Background(), final, 3); err == nil {
		t.Fatal("recovered a payout signed for another runtime")
	}
}
