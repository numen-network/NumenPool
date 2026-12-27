package stratum

import (
	"encoding/json"
	"math/big"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/daemons"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/types"
	"github.com/numen-network/numen-pool/utils"
)

// engineSession adapts a *Client to engine.Session so a pluggable engine can
// read per-connection state and push notifications without importing stratum.
type engineSession struct{ sc *Client }

// A verifier outage can otherwise emit a warning for every miner submission.
var lastVerifierWarning atomic.Int64

func warnVerifierUnavailable(now time.Time) {
	last := lastVerifierWarning.Load()
	if now.Unix()-last >= 30 && lastVerifierWarning.CompareAndSwap(last, now.Unix()) {
		log.Warn("share verifier temporarily unavailable; see share quality counters (no ban penalty)")
	}
}

func (s engineSession) ExtraNonce1() []byte { return s.sc.ExtraNonce1 }

func (s engineSession) Difficulty() float64 {
	if s.sc.CurrentDifficulty == nil {
		return 0
	}
	d, _ := s.sc.CurrentDifficulty.Float64()
	return d
}

func (s engineSession) AssignedDifficulty(id string) (float64, bool) {
	d, ok := s.sc.boundJobs[id]
	return d, ok
}

func (s engineSession) RewardMode() string {
	if s.sc.PortOptions != nil {
		return s.sc.PortOptions.RewardMode
	}
	return ""
}
func (s engineSession) WorkerName() string { return s.sc.WorkerName }

func (s engineSession) RemoteAddr() net.Addr { return s.sc.RemoteAddress }

func (s engineSession) Send(method string, params []interface{}) error {
	raw := daemons.MarshalParams(params...)
	s.sc.SendJsonRPC(&daemons.JsonRpcRequest{Id: nil, Method: method, Params: raw})
	return nil
}

type diffJobber interface {
	JobParamsForDifficulty(diff float64) []interface{}
}

// sessionJobber carries connection-specific fields such as a nonce prefix.
type sessionJobber interface {
	JobParamsForSession(engine.Session) []interface{}
}

type notifyMethoder interface {
	NotifyMethod() string
}

type targetSetter interface {
	TargetParams(diff float64) (method string, params []interface{})
}

// portDefaultDiff returns the starting difficulty configured for this client's port.
func (sc *Client) portDefaultDiff() float64 {
	if sc.PortOptions != nil {
		return sc.PortOptions.Diff
	}
	if o := sc.options(); o != nil {
		if p := o.Ports[sc.localPort()]; p != nil {
			return p.Diff
		}
	}
	return 1
}

// engineDiff returns this client's current share difficulty (falling back to
// the port's starting diff before the first retarget).
func (sc *Client) engineDiff() float64 {
	if sc.CurrentDifficulty != nil {
		d, _ := sc.CurrentDifficulty.Float64()
		return d
	}
	return sc.portDefaultDiff()
}

// engineJobParams returns the work package to hand this client, using the
// per-connection difficulty when the engine supports it.
func (sc *Client) engineJobParams() []interface{} {
	if ej, ok := sc.Engine.(sessionJobber); ok {
		return ej.JobParamsForSession(engineSession{sc})
	}
	if ej, ok := sc.Engine.(diffJobber); ok {
		return ej.JobParamsForDifficulty(sc.engineDiff())
	}
	_, params := sc.Engine.JobNotification(true)
	return params
}

func (sc *Client) sendEngineWork() {
	if avail, ok := sc.Engine.(interface{ WorkAvailable() bool }); ok && !avail.WorkAvailable() {
		sc.workPaused.Store(true)
		return
	}
	if bound, ok := sc.Engine.(boundJobber); ok {
		sc.sendBoundWork(bound)
		return
	}
	params := sc.engineJobParams()
	if params == nil {
		return
	}
	if ts, ok := sc.Engine.(targetSetter); ok {
		if method, tParams := ts.TargetParams(sc.engineDiff()); method != "" {
			_ = engineSession{sc}.Send(method, tParams)
		}
	}
	method := "mining.notify"
	if nm, ok := sc.Engine.(notifyMethoder); ok {
		method = nm.NotifyMethod()
	}
	_ = engineSession{sc}.Send(method, params)
}

func (sc *Client) broadcastEngineWork() {
	sc.engineMu.Lock()
	defer sc.engineMu.Unlock()
	if sc.IsAuthorized {
		sc.sendEngineWork()
	}
}

func (sc *Client) handleEngineMessage(message *daemons.JsonRpcRequest) {
	sess := engineSession{sc}

	// Strict dialects (Numen) require subscribe before authorize, immutable worker
	// identity, and only the supported message methods.
	if strict, ok := sc.Engine.(interface{ StrictStratum() bool }); ok && strict.StrictStratum() {
		reject := func(reason string) {
			sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(false),
				Error: &daemons.JsonRpcError{Code: 24, Message: reason}})
		}
		switch message.Method {
		case "mining.subscribe":
			if sc.IsAuthorized || sc.SubscriptionBeforeAuth {
				reject("already subscribed")
				return
			}
		case "mining.authorize":
			if !sc.SubscriptionBeforeAuth || len(sc.ExtraNonce1) != 8 || sc.IsAuthorized {
				reject("subscribe first; authorization is immutable")
				return
			}
			if v, ok := sc.Engine.(interface{ ValidateAuthorize([]interface{}) error }); ok {
				if err := v.ValidateAuthorize(rawParamsToIface(message.Params)); err != nil {
					reject(err.Error())
					return
				}
			}
		case "mining.submit":
		default:
			reject("unsupported method")
			return
		}
	}
	switch message.Method {
	case "mining.subscribe":
		// dialect handshake only: reply with the engine's subscribe result and
		// remember the assigned extranonce; work is pushed after authorize.
		result, en1, _ := sc.Engine.OnSubscribe(sess, rawParamsToIface(message.Params))
		if en1 != nil {
			sc.ExtraNonce1 = en1
			sc.SubscriptionBeforeAuth = true
		}
		sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(result)})

	case "mining.authorize":
		if arr := message.ParamsArray(); len(arr) > 0 {
			sc.WorkerName = utils.RawJsonToString(arr[0])
		}
		sc.IsAuthorized = true
		worker := sc.WorkerName
		sc.activeSince.Store(time.Now().Unix())
		sc.activeWorker.Store(&worker)
		if sc.CurrentDifficulty == nil {
			sc.CurrentDifficulty = big.NewFloat(sc.reconnectDifficulty(time.Now()))
		}
		sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(true)})
		sc.sendEngineWork()

	case "mining.submit":
		if !sc.IsAuthorized {
			sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(false),
				Error: &daemons.JsonRpcError{Code: 24, Message: "unauthorized worker"}})
			sc.ShouldBan(false)
			return
		}

		share := sc.Engine.OnSubmit(sess, rawParamsToIface(message.Params))
		share.Mode = config.NormalizePoolMode(sess.RewardMode())
		achievedDiff := share.Diff // engines report the achieved hash difficulty here
		if _, bound := sc.Engine.(boundJobber); !bound && share.ErrorCode == types.ErrLowDiffShare && sc.meetsPreviousEngineDiff(achievedDiff) {
			share.ErrorCode = 0
		}
		valid := share.ErrorCode == 0
		if share.ErrorCode == types.ErrVerifierUnavailable || share.ErrorCode == types.ErrStaleJob || share.ErrorCode == types.ErrNodeUnavailable {
			if sc.DB != nil {
				share.Miner, share.Rig = splitWorker(sc.WorkerName)
				sc.DB.PutShare(share)
			}
			if share.ErrorCode == types.ErrVerifierUnavailable {
				warnVerifierUnavailable(time.Now())
			}
			log.Debug(sc.WorkerName, " share not credited: ", share.ErrorCode.String(), " (no ban penalty)")
			sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(false),
				Error: &daemons.JsonRpcError{Code: int(share.ErrorCode), Message: share.ErrorCode.String()}})
			if share.ErrorCode == types.ErrNodeUnavailable {
				sc.workPaused.Store(true)
			}
			return
		}

		if valid {
			// Credit the ASSIGNED difficulty (the unit of share work), not the
			// achieved hash difficulty — otherwise a block-solving share would
			// dominate a PROP/POOL round.
			share.Miner, share.Rig = splitWorker(sc.WorkerName)
			if _, bound := sc.Engine.(boundJobber); !bound {
				share.Diff = sc.creditedEngineDiff(achievedDiff)
			}
			log.Debug(sc.WorkerName, " submitted a valid engine share, diff=", share.Diff)
			if sc.DB != nil {
				sc.DB.PutShare(share)
			}
			if _, bound := sc.Engine.(boundJobber); bound {
				now := time.Now()
				sc.observeBoundShare(share.Diff, now)
				sc.rememberDifficulty(share.Diff, now)
			} else {
				sc.applyEngineVarDiff()
			}
		} else {
			log.Warn(sc.WorkerName, "'s engine share invalid: ", share.ErrorCode.String())
			if sc.DB != nil {
				share.Miner, share.Rig = splitWorker(sc.WorkerName)
				sc.DB.PutShare(share)
			}
		}

		if sc.ShouldBan(valid) {
			return
		}
		if !valid {
			sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(false),
				Error: &daemons.JsonRpcError{Code: int(share.ErrorCode), Message: share.ErrorCode.String()}})
			return
		}

		sc.SendJsonRPC(&daemons.JsonRpcResponse{Id: message.Id, Result: utils.Jsonify(true)})
	}
}

// applyEngineVarDiff retargets the client difficulty and re-pushes work when the
// new target differs (engines carry the target inside the work package). It
// records the outgoing difficulty as PreviousDifficulty so a share the miner
// already found against the old target is still honoured (see meetsPreviousEngineDiff).
func (sc *Client) applyEngineVarDiff() {
	if sc.VarDiff == nil || sc.CurrentDifficulty == nil {
		return
	}
	cur, _ := sc.CurrentDifficulty.Float64()
	next := sc.VarDiff.CalcNextDiff(cur)
	if next != 0 && next != cur {
		sc.PreviousDifficulty = sc.CurrentDifficulty
		sc.CurrentDifficulty = big.NewFloat(next)
		log.Debug("engine vardiff retarget ", sc.WorkerName, " ", cur, " -> ", next)
		sc.sendEngineWork()
	}
}

// meetsPreviousEngineDiff reports whether an achieved share difficulty satisfies
// the difficulty in force before the most recent vardiff retarget. It lets a
// share found against the previous (lower) target through after a retarget
// raised the difficulty, during a retarget.
func (sc *Client) meetsPreviousEngineDiff(achieved float64) bool {
	if sc.PreviousDifficulty == nil {
		return false
	}
	prev, _ := sc.PreviousDifficulty.Float64()
	return prev > 0 && achieved >= prev
}

// creditedEngineDiff returns the assigned difficulty a valid share is worth: the
// current difficulty normally, or the previous one for a share tolerated at the
// retarget boundary (it only met the pre-retarget difficulty).
func (sc *Client) creditedEngineDiff(achieved float64) float64 {
	cur := sc.engineDiff()
	if achieved >= cur || sc.PreviousDifficulty == nil {
		return cur
	}
	if prev, _ := sc.PreviousDifficulty.Float64(); prev > 0 && achieved >= prev {
		return prev
	}
	return cur
}

// splitWorker parses a "miner.rig" worker name into its payout address and rig,
// using a single wallet and rig separator.
func splitWorker(workerName string) (miner, rig string) {
	if i := strings.IndexByte(workerName, '.'); i >= 0 {
		return workerName[:i], workerName[i+1:]
	}
	return workerName, "unknown"
}

func rawParamsToIface(raw json.RawMessage) []interface{} {
	if len(raw) == 0 {
		return nil
	}
	var arr []interface{}
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr
	}
	return nil
}

// compile-time assertion that the adapter satisfies engine.Session.
var _ engine.Session = engineSession{}
