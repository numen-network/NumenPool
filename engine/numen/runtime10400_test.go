package numen

import (
	"bytes"
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"os"
	"testing"
)

func TestRuntime10400(t *testing.T) {
	rt := runtimeIdentity{"numen-runtime", 10400, 2}
	for _, x := range []runtimeIdentity{{"numen-runtime", 10400, 1}, {"numen-runtime", 10300, 2}, {"numen-runtime", 10401, 2}, {"other", 10400, 2}} {
		if supportedRuntime(x) || (x.SpecName == "numen-runtime" && numenpayout.SupportedPair(x.SpecVersion, x.TransactionVersion)) {
			t.Fatal(x)
		}
	}
	acct, _ := accountBytes(address)
	for _, amount := range []string{"20000000000000000000", "10000000000000000000"} {
		d, err := decodeSubsidy(eventFixture(), eventsFixture(acct, amount), acct, rt, 932659)
		if err != nil || d.amount.String() != amount {
			t.Fatal(err)
		}
	}
	seed := bytes.Repeat([]byte{23}, 32)
	pk, err := numenpayout.SrPublic(seed)
	if err != nil {
		t.Fatal(err)
	}
	sender, _ := numenpayout.Address(pk)
	r := numenpayout.Request{Genesis: "0x" + genesis, Sender: sender, SpecVersion: 10400, TransactionVersion: 2, BirthHash: "0x" + genesis, BirthHeight: 933158, Nonce: 9, Recipients: []numenpayout.Recipient{{Address: address, AmountAtomic: "19800000000000000000"}}}
	if err := validatePayoutCall(payoutMetadata(), r); err != nil {
		t.Fatal(err)
	}
	if err := validatePayoutCall(eventFixture(), r); err == nil {
		t.Fatal("unknown schema")
	}
	raw, err := r.SignSr(seed)
	if err != nil || r.Verify(raw) != nil {
		t.Fatal("sr25519", err)
	}
	r.SpecVersion, r.TransactionVersion = 10300, 1
	if r.Verify(raw) == nil || matchesPayoutRuntime(rt, r) {
		t.Fatal("cross-version signature or receipt")
	}
	r.SpecVersion = 10400
	if _, err = r.SignSr(seed); err == nil {
		t.Fatal("mixed version signed")
	}
}

// Read-only check. Does not initialize a ledger, call the signer or submit anything.
func TestLocal10400Probe(t *testing.T) {
	if os.Getenv("NUMEN_CHECK_10400") != "1" {
		t.Skip("requires local mainnet RPC")
	}
	e := New()
	e.genesis = genesis
	e.rpc = newRPC("http://127.0.0.1:9944")
	p, err := e.probeRewardRuntime()
	t.Logf("height=%d spec=%d tx=%d metadata=%d rewardAtomic=%s stage=%s schema=%s reason=%s", p.Height, p.Spec, p.TransactionVersion, p.MetadataVersion, p.RewardAtomic, p.Stage, p.PayoutSchemaStatus, p.payoutSchemaError)
	if err != nil || p.Spec != 10400 || p.TransactionVersion != 2 || p.Status != "ready" || !p.PayoutCallReady || p.MetadataVersion != 14 || p.RewardAtomic == "" {
		t.Fatal("10400 activation check failed", err)
	}
}
