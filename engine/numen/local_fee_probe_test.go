package numen

import (
	"math/big"
	"os"
	"testing"
	"time"
)

// Optional loopback-only observation. No signer, redis, journal or submission.
func TestLocalFeeObservation(t *testing.T) {
	if os.Getenv("NUMEN_OBSERVE_LOCAL_FEES") != "1" {
		t.Skip("requires explicit local node opt-in")
	}
	t.Setenv("NUMEN_READ_RPC_FALLBACKS", "")
	e := New()
	e.genesis = genesis
	e.rpc = newRPC("http://127.0.0.1:9944")
	var last uint64
	for poll := 0; poll < 24; poll++ {
		if poll > 0 {
			time.Sleep(5 * time.Second)
		}
		p, err := e.probeRewardRuntime()
		if err != nil || p.Status != "ready" || p.Height < last {
			t.Fatal("unexpected local probe result", p.Stage, err)
		}
		if last == p.Height {
			continue
		}
		last = p.Height
		t.Logf("finalized=%d spec=%d tx=%d subsidyAtomic=%s feeAtomic=%s review=%d", p.Height, p.Spec, p.TransactionVersion, p.RewardAtomic, p.SampleNativeFeeAtomic, p.SampleFeeReview)
		amount, ok := new(big.Int).SetString(p.SampleNativeFeeAtomic, 10)
		if !ok || amount.Sign() < 0 || p.SampleFeeReview != 0 {
			t.Fatal("fee evidence requires review")
		}
		if amount.Sign() > 0 {
			return
		}
	}
	t.Skip("INCONCLUSIVE: no positive author fee observed in sampled network blocks")
}
