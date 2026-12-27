package engine

import (
	"net"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/types"
)

// Session is the minimal per-connection surface a stratum client exposes to an
// engine. It is an interface so the engine package does not depend on the
// stratum package (the stratum client implements it), avoiding an import cycle.
type Session interface {
	// ExtraNonce1 is the per-connection nonce prefix assigned at subscribe time
	ExtraNonce1() []byte
	// Difficulty is the current vardiff-adjusted share difficulty for this client.
	Difficulty() float64
	// WorkerName is the authorized worker (usually the payout address).
	WorkerName() string
	// RemoteAddr is the miner's address, for share accounting and banning.
	RemoteAddr() net.Addr
	Send(method string, params []interface{}) error
}

// Engine encapsulates everything coin-model-specific. Implementations are
// expected to be safe for concurrent use: OnSubscribe/OnSubmit are called from
// per-connection goroutines while Poll runs in its own goroutine.
// Reconfigurable is implemented by engines that keep settings a configuration
// reload may change (fee recipients, engine payout thresholds). PrepareReload
// validates next without side effects and returns a function that applies it
// and describes what changed; the pool only calls apply once every part of the
// reload has validated, so an error leaves the engine untouched.
type Reconfigurable interface {
	PrepareReload(next *config.Options) (apply func() []string, err error)
}

// HashrateUnit converts accepted share difficulty per second into a rate:
type HashrateUnit struct {
	PerDiff float64
	Unit    string
}

type Engine interface {
	// Name is the engine identifier matched against config's "engine" field
	Name() string

	// Init wires the engine to its node(s) and any shared services it needs.
	// It should perform the initial work fetch so the first job is ready.
	Init(opts *config.Options) error

	// OnSubscribe handles the initial handshake and nonce assignment.
	OnSubscribe(s Session, params []interface{}) (result interface{}, extraNonce1 []byte, extraNonce2Size int)

	// JobNotification returns the current job's notify method + params, ready to
	// hand to Session.Send. clean signals miners to drop stale work.
	JobNotification(clean bool) (method string, params []interface{})

	// OnSubmit validates a miner submission. If it solves a block the engine
	// submits it to the node and journals the candidate.
	// Share.ErrorCode is set for rejected submissions.
	OnSubmit(s Session, params []interface{}) *types.Share

	// Hashrate describes the work one unit of credited share difficulty
	// represents, so the API can report a hashrate instead of difficulty per
	// second. Derive it from the same difficulty-1 target the engine checks
	// shares against.
	Hashrate() HashrateUnit

	// Watch is a long-running loop that watches the node for new work. It calls
	// onNewWork whenever the shared layer must re-broadcast a job to all miners.
	Watch(onNewWork func()) error
}
