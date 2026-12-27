package stratum

import (
	"math/big"
	"testing"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/vardiff"
)

type boundFake struct {
	fakeEngine
	id string
}

func (f *boundFake) BoundJob(d float64) ([]any, float64)    { return []any{f.id, "pre-" + f.id, false}, d }
func (f *boundFake) TargetParams(d float64) (string, []any) { return "mining.set_difficulty", []any{d} }
func (f *boundFake) NotifyMethod() string                   { return "mining.notify" }

func TestBoundVarDiffNextTemplate(t *testing.T) {
	f := &boundFake{id: "1"}
	sc, out := newEngineTestClient(f)
	sc.CurrentDifficulty = big.NewFloat(8)
	sc.VarDiff = vardiff.NewVarDiff(&config.VarDiffOptions{MinDiff: 4, MaxDiff: 64, TargetTime: 5, RetargetTime: 15, VariancePercent: .3})
	sc.sendEngineWork()
	msgs := drainResponses(t, out)
	if len(msgs) != 2 || msgs[0]["method"] != "mining.set_difficulty" || msgs[0]["params"].([]any)[0] != float64(8) || msgs[1]["method"] != "mining.notify" {
		t.Fatal(msgs)
	}
	sc.boundRateStart = time.Now().Add(-16 * time.Second)
	sc.boundShares = 15
	sc.observeBoundShare(8, time.Now())
	if sc.boundPending != 16 {
		t.Fatalf("retarget not staged: %v", sc.boundPending)
	}
	sc.sendEngineWork()
	msgs = drainResponses(t, out)
	if msgs[0]["params"].([]any)[0] != float64(8) || sc.boundPending != 16 {
		t.Fatal("same template retarget", msgs)
	}
	f.id = "2"
	sc.sendEngineWork()
	msgs = drainResponses(t, out)
	if msgs[0]["params"].([]any)[0] != float64(16) || sc.boundPending != 0 || sc.boundJobs["1"] != 8 || sc.boundJobs["2"] != 16 {
		t.Fatal("bad job bindings", msgs, sc.boundJobs)
	}
	// Slow down an idle miner, only on a fresh template.
	sc.boundRateStart = time.Now().Add(-time.Minute)
	f.id = "3"
	sc.sendEngineWork()
	msgs = drainResponses(t, out)
	if msgs[0]["params"].([]any)[0] != float64(8) || sc.boundJobs["2"] != 16 {
		t.Fatal("idle decrease failed", msgs)
	}
}
