package stratum

import (
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/types"
)

type pausableBound struct {
	boundFake
	offline bool
}

func (f *pausableBound) StrictStratum() bool { return true }
func (f *pausableBound) WorkAvailable() bool { return !f.offline }
func (f *pausableBound) OnSubmit(s engine.Session, _ []any) *types.Share {
	if f.offline {
		return &types.Share{ErrorCode: types.ErrNodeUnavailable}
	}
	return &types.Share{Diff: s.Difficulty()}
}
func TestBoundPauseRetainsSessionAndDifficulty(t *testing.T) {
	f := &pausableBound{boundFake: boundFake{id: "1"}}
	c, out := newEngineTestClient(f)
	c.IsAuthorized = true
	c.WorkerName = "wallet.rig"
	c.CurrentDifficulty = big.NewFloat(32)
	c.setPortOptions(&config.PortOptions{Diff: 8, RewardMode: "pool", VarDiff: &config.VarDiffOptions{MinDiff: 4, MaxDiff: 64, TargetTime: 5, RetargetTime: 15}})
	server := &Server{Engine: f, StratumClients: map[uint64]*Client{1: c}}
	c.sendEngineWork()
	drainResponses(t, out)
	f.offline = true
	server.BroadcastEngineWork()
	if len(drainResponses(t, out)) != 0 || !c.workPaused.Load() {
		t.Fatal("paused broadcast emitted work")
	}
	select {
	case <-c.SocketClosedEvent:
		t.Fatal("closed existing socket")
	default:
	}
	c.HandleMessage(req("mining.submit", "wallet.rig", "1"))
	msg := drainResponses(t, out)
	if len(msg) != 1 || msg[0]["result"] != false || c.Shares.Invalid != 0 || c.Shares.Valid != 0 {
		t.Fatal("pause credited or penalized", msg)
	}
	c.boundRateStart = time.Now().Add(-time.Hour)
	c.boundShares = 0
	f.offline = false
	f.id = "2"
	server.BroadcastEngineWork()
	msg = drainResponses(t, out)
	if len(msg) != 2 || c.engineDiff() != 32 || c.boundPending != 0 || c.boundJobs["2"] != 32 || c.workPaused.Load() || time.Since(c.boundRateStart) > time.Second {
		t.Fatal("resume changed difficulty or lost notification", msg, c.engineDiff())
	}
}
func TestReconnectDifficultyIsolationAndExpiry(t *testing.T) {
	cache := new(reconnectDifficultyCache)
	f := &pausableBound{boundFake: boundFake{id: "1"}}
	c, _ := newEngineTestClient(f)
	c.difficultyCache = cache
	c.WorkerName = "wallet.rig"
	c.setPortOptions(&config.PortOptions{Diff: 8, RewardMode: "pool", VarDiff: &config.VarDiffOptions{MinDiff: 4, MaxDiff: 64, TargetTime: 5, RetargetTime: 15}})
	c.CurrentDifficulty = big.NewFloat(32)
	now := time.Now()
	c.rememberDifficulty(8, now)
	if c.reconnectDifficulty(now) != 8 {
		t.Fatal("old assigned target cached")
	}
	c.rememberDifficulty(32, now)
	if c.reconnectDifficulty(now) != 32 {
		t.Fatal("proven target lost")
	}
	// Re-handshake on a fresh connection; different ephemeral source port is OK.
	next, out := newEngineTestClient(f)
	next.difficultyCache = cache
	next.setPortOptions(c.PortOptions)
	next.RemoteAddress = &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 49999}
	next.SubscriptionBeforeAuth = true
	next.ExtraNonce1 = make([]byte, 8)
	next.HandleMessage(req("mining.authorize", "wallet.rig", "x"))
	if msgs := drainResponses(t, out); len(msgs) != 3 || next.engineDiff() != 32 {
		t.Fatal("reconnect failed", msgs)
	}
	next.RemoteAddress = &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2), Port: 49999}
	if next.reconnectDifficulty(now) != 8 {
		t.Fatal("cross IP hint")
	}
	next.RemoteAddress = c.RemoteAddress
	opts := *c.PortOptions
	opts.RewardMode = "solo"
	next.setPortOptions(&opts)
	if next.reconnectDifficulty(now) != 8 {
		t.Fatal("cross mode hint")
	}
	next.setPortOptions(c.PortOptions)
	next.Port = 3033
	if next.reconnectDifficulty(now) != 8 {
		t.Fatal("cross port hint")
	}
	next.Port = 3032
	next.WorkerName = "other.rig"
	if next.reconnectDifficulty(now) != 8 {
		t.Fatal("cross worker hint")
	}
	next.WorkerName = c.WorkerName
	if next.reconnectDifficulty(now.Add(reconnectDiffTTL)) != 8 {
		t.Fatal("expired hint")
	}
}
func TestReconnectCacheBounded(t *testing.T) {
	c := new(reconnectDifficultyCache)
	now := time.Now()
	for i := 0; i < reconnectDiffMax+1; i++ {
		c.put(reconnectDiffKey{port: i}, 32, now)
	}
	if len(c.entries) != reconnectDiffMax || c.order.Len() != reconnectDiffMax {
		t.Fatal("cache not bounded")
	}
	if _, ok := c.get(reconnectDiffKey{port: 0}, now); ok {
		t.Fatal("oldest entry not evicted")
	}
}
func TestAuthorizeDuringPauseWaitsForRealJob(t *testing.T) {
	f := &pausableBound{boundFake: boundFake{id: "1"}, offline: true}
	c, out := newEngineTestClient(f)
	c.SubscriptionBeforeAuth = true
	c.ExtraNonce1 = make([]byte, 8)
	c.HandleMessage(req("mining.authorize", "wallet.rig", "x"))
	if msg := drainResponses(t, out); len(msg) != 1 || msg[0]["result"] != true || !c.workPaused.Load() {
		t.Fatal("paused auth", msg)
	}
	select {
	case <-c.SocketClosedEvent:
		t.Fatal("auth disconnected")
	default:
	}
	f.offline = false
	c.broadcastEngineWork()
	if msg := drainResponses(t, out); len(msg) != 2 || msg[1]["method"] != "mining.notify" {
		t.Fatal("recovered job", msg)
	}
}
