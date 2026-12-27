package numen

import (
	"github.com/numen-network/numen-pool/types"
	"math/big"
	"sync"
	"time"
)

const liveCapacity = 2048

type LiveShare struct {
	At      int64   `json:"at"`
	Mode    string  `json:"mode"`
	Quality float64 `json:"quality"`
}
type LiveShares struct {
	Now       int64        `json:"now"`
	Shares    []LiveShare  `json:"shares"`
	Seconds   []LiveSecond `json:"seconds"`
	Truncated bool         `json:"truncated"`
}
type liveRing struct {
	points        [liveCapacity]LiveShare
	next, count   int
	overwrittenAt int64
}
type liveTelemetry struct {
	mu         sync.Mutex
	pool, solo liveRing
	seconds    [2][300]LiveSecond
}

// Quality uses the same integer network target as meets. 100 means target met.
func liveQuality(work string, diff *big.Int) float64 {
	n, ok := new(big.Int).SetString(work, 16)
	if !ok || n.Sign() < 0 || diff == nil || diff.Sign() <= 0 {
		return 0
	}
	target := new(big.Int).Div(new(big.Int).Set(maxTarget), diff)
	if n.Cmp(target) <= 0 {
		return 100
	}
	f, _ := new(big.Rat).SetFrac(target, n).Float64()
	return f * 100
}

type LiveSecond struct {
	At          int64  `json:"at"`
	Mode        string `json:"mode"`
	Accepted    uint64 `json:"accepted"`
	Rejected    uint64 `json:"rejected"`
	Stale       uint64 `json:"stale"`
	Unavailable uint64 `json:"unavailable"`
}

func (l *liveTelemetry) outcome(at int64, mode string, code types.ErrorWrap) {
	lane := 0
	if mode == "solo" {
		lane = 1
	} else if mode != "pool" {
		return
	}
	sec := at / 1000
	if sec < 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b := &l.seconds[lane][sec%300]
	if b.At > sec {
		return
	}
	if b.At != sec || b.Mode != mode {
		*b = LiveSecond{At: sec, Mode: mode}
	}
	switch code {
	case 0:
		b.Accepted++
	case types.ErrStaleJob:
		b.Stale++
	case types.ErrVerifierUnavailable, types.ErrNodeUnavailable:
		b.Unavailable++
	default:
		b.Rejected++
	}
}
func (l *liveTelemetry) add(p LiveShare) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := &l.pool
	if p.Mode == "solo" {
		r = &l.solo
	} else if p.Mode != "pool" {
		return
	}
	if r.count == liveCapacity {
		r.overwrittenAt = r.points[r.next].At
	} else {
		r.count++
	}
	r.points[r.next] = p
	r.next = (r.next + 1) % liveCapacity
}
func (l *liveTelemetry) snapshot(now int64) LiveShares {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := LiveShares{Now: now, Shares: make([]LiveShare, 0), Seconds: make([]LiveSecond, 0)}
	for _, lane := range l.seconds {
		for _, b := range lane {
			if b.Mode != "" && b.At > now/1000-300 && b.At <= now/1000 {
				out.Seconds = append(out.Seconds, b)
			}
		}
	}
	for _, r := range []*liveRing{&l.pool, &l.solo} {
		if r.overwrittenAt > now-60000 {
			out.Truncated = true
		}
		for i := 0; i < r.count; i++ {
			p := r.points[(r.next-r.count+i+liveCapacity)%liveCapacity]
			if p.At > now-60000 && p.At <= now {
				out.Shares = append(out.Shares, p)
			}
		}
	}
	return out
}
func (e *Engine) LiveShares() LiveShares { return e.liveShares.snapshot(time.Now().UnixMilli()) }
