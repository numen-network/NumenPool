package stratum

import (
	"math"
	"math/big"
	"time"
)

// Bound targets are used for Numen. The miner indexes jobs by preHash, so
// retargets MUST NOT change the difficulty of an already issued template.
type boundJobber interface {
	BoundJob(float64) ([]any, float64)
}

func (sc *Client) sendBoundWork(b boundJobber) {
	paused := sc.workPaused.Swap(false)
	d := sc.engineDiff()
	pending := sc.boundPending
	// A nearly silent miner must also be able to move down, even without
	// enough accepted shares to trigger an ordinary retarget.
	if !paused && sc.VarDiff != nil && pending == 0 && !sc.boundRateStart.IsZero() {
		v := sc.VarDiff.Options
		elapsed := time.Since(sc.boundRateStart).Seconds()
		if elapsed >= float64(v.RetargetTime)*2 && sc.boundShares < 2 && d > v.MinDiff {
			pending = math.Max(v.MinDiff, math.Round(d*.5))
		}
	}
	if pending != 0 {
		d = pending
	}
	params, d := b.BoundJob(d)
	if len(params) != 3 {
		sc.workPaused.Store(true)
		return
	}
	id, ok := params[0].(string)
	if !ok {
		sc.workPaused.Store(true)
		return
	}
	sc.boundPending = pending
	if sc.boundJobs == nil {
		sc.boundJobs = make(map[string]float64)
	}
	assigned, exists := sc.boundJobs[id]
	if !exists {
		assigned = d
		sc.boundJobs[id] = assigned
		sc.boundOrder = append(sc.boundOrder, id)
		if len(sc.boundOrder) > 128 {
			delete(sc.boundJobs, sc.boundOrder[0])
			sc.boundOrder = sc.boundOrder[1:]
		}
		sc.boundPending = 0
	}
	if paused || sc.boundRateStart.IsZero() || assigned != sc.engineDiff() {
		sc.boundRateStart = time.Now()
		sc.boundShares = 0
	}
	sc.CurrentDifficulty = big.NewFloat(assigned)
	if ts, ok := sc.Engine.(targetSetter); ok {
		if method, args := ts.TargetParams(assigned); method != "" {
			_ = (engineSession{sc}).Send(method, args)
		}
	}
	method := "mining.notify"
	if m, ok := sc.Engine.(notifyMethoder); ok {
		method = m.NotifyMethod()
	}
	_ = (engineSession{sc}).Send(method, params)
}

func (sc *Client) observeBoundShare(credited float64, now time.Time) {
	if sc.workPaused.Load() || sc.VarDiff == nil || sc.boundPending != 0 || sc.boundRateStart.IsZero() || credited != sc.engineDiff() {
		return
	}
	v := sc.VarDiff.Options
	sc.boundShares++
	elapsed := now.Sub(sc.boundRateStart).Seconds()
	if elapsed < float64(v.RetargetTime) || sc.boundShares < 2 {
		return
	}
	avg := elapsed / float64(sc.boundShares)
	cur := sc.engineDiff()
	sc.boundRateStart = now
	sc.boundShares = 0
	if avg >= float64(v.TargetTime)*(1-v.VariancePercent) && avg <= float64(v.TargetTime)*(1+v.VariancePercent) {
		return
	}
	ratio := float64(v.TargetTime) / avg
	if v.X2Mode {
		if ratio > 1 {
			ratio = 2
		} else {
			ratio = .5
		}
	}
	next := math.Round(cur * math.Max(.5, math.Min(2, ratio)))
	next = math.Max(v.MinDiff, math.Min(v.MaxDiff, next))
	if next != cur {
		sc.boundPending = next
		log.Debugf("Numen VarDiff staged %s %.0f -> %.0f (next new template)", sc.WorkerName, cur, next)
	}
}
