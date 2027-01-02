//go:build livepool

package numen

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/numen-network/numen-pool/engine"
	"os"
	"testing"
	"time"
)

// Read-only live checks. Never initialize the engine, ledger, signer or listeners.
func TestLiveServerProbe(t *testing.T) {
	e := New()
	e.genesis = genesis
	e.poolAddress = os.Getenv("NUMEN_TEST_PUBLIC_ADDRESS")
	if _, err := accountBytes(e.poolAddress); err != nil {
		t.Fatal("missing or invalid public reward address")
	}
	e.rpc = newRPC("http://127.0.0.1:9944")
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	if _, err := e.rpc.validateMiningEndpoint(ctx, "0x"+genesis, 0); err != nil {
		t.Fatal(err)
	}
	p, err := e.probeRewardRuntime()
	t.Logf("height=%d runtime=%d tx=%d metadata=%d rewardAtomic=%s stage=%s schema=%s", p.Height, p.Spec, p.TransactionVersion, p.MetadataVersion, p.RewardAtomic, p.Stage, p.PayoutSchemaStatus)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "ready" || !p.PayoutCallReady {
		t.Errorf("reward or payout schema not ready: %s", p.payoutSchemaError)
	}
	for i := 0; i < 16; i++ {
		head, job, err := e.rpc.fetchMiningTask(ctx)
		if err == nil {
			if !e.validMiningTask(job) {
				t.Fatal("wallet, protocol, prehash or difficulty mismatch")
			}
			h, err := miningHeadHeight(ctx, e.rpc, head)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("Mining task OK: height=%d protocol=%s difficulty=%s reward wallet matches", h, job.Protocol, job.Difficulty)
			return
		}
		if i == 15 || ctx.Err() != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
	}
}

// Read up to one page from the trusted loopback API in the temporary SSH session.
func TestLiveReceiptTimes(t *testing.T) {
	if os.Getenv("NUMEN_READ_RECEIPTS") != "1" {
		t.Skip("server test only")
	}
	var rows []engine.PaymentView
	if json.NewDecoder(os.Stdin).Decode(&rows) != nil || len(rows) > 10 {
		t.Fatal("invalid receipt page")
	}
	e := New()
	e.genesis = genesis
	e.rpc = newRPC("http://127.0.0.1:9944")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := e.verifyChainIdentity(ctx); err != nil {
		t.Fatal(err)
	}
	var raw string
	var layout timeCall
	if e.rpc.callLimited(ctx, "state_getMetadata", []any{}, &raw, evidenceRPCBytes) == nil {
		if m, err := strictHex(raw); err == nil {
			layout = timestampCall(m)
		}
	}
	times := make([]int64, len(rows))
	for i, r := range rows {
		if ctx.Err() != nil {
			break
		}
		var canonical string
		if r.Height == 0 || e.rpc.call(ctx, "chain_getBlockHash", []any{r.Height}, &canonical) != nil || !validRPCHash(canonical) {
			continue
		}
		if r.BlockHash != "" && r.BlockHash != canonical {
			continue
		}
		r.BlockHash = canonical
		times[i] = e.receiptTime(ctx, r, layout)
	}
	b, _ := json.Marshal(times)
	fmt.Println("RECEIPTS", string(b))
}
