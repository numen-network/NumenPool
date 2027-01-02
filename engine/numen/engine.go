// Package numen integrates Numen poscan-v1 with the mining pool.
package numen

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"math"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	logging "github.com/ipfs/go-log/v2"
	"github.com/mr-tron/base58"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/types"
	"golang.org/x/crypto/blake2b"
)

var log = logging.Logger("numen")
var maxTarget = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
var workerPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,48}$`)

const maxSeen = 100000
const maxLivePoolJobs = 32 // node retains 256 same-head templates; miners retain fewer

type job struct {
	id, pre, head string
	endpoint      rpcClient
	diff          *big.Int
	seen          map[string]bool
	epoch         uint64
	clean         bool
}

type Engine struct {
	publicPayoutTimes              sync.Map
	liveShares                     liveTelemetry
	payoutTrustedFinal             chainPoint
	mixedModes                     bool
	payoutSign                     func(context.Context, string, numenpayout.Request) ([]byte, error)
	miningRefreshMu                sync.Mutex
	miningTrustedHeight            uint64
	miningHeightKnown              bool
	miningActiveURL                string
	miningNextPrimaryCheck         time.Time
	miningPrimaryHealthySince      time.Time
	networkOnce                    sync.Once
	blocksOnce                     sync.Once
	blocks                         *blockStore
	evidenceDirectory              string
	ledger                         *rewardLedger
	journalPath                    string
	networkSnapshot                atomic.Pointer[engine.NetworkStats]
	mu                             sync.Mutex
	rpc                            rpcClient
	poolAddress, genesis, verifier string
	listenHost                     string
	journal                        *os.File
	journalMu                      sync.Mutex
	journalFault                   bool
	cur, last                      *job
	jobs                           map[string]*job
	order                          []*job
	epoch                          uint64
	seq                            uint64
	verifySlots                    chan struct{}
	verify                         func(context.Context, string, string) (string, error)
}

func New() *Engine                              { return &Engine{} }
func (e *Engine) Name() string                  { return "numen" }
func (e *Engine) StrictStratum() bool           { return true }
func (e *Engine) NotifyMethod() string          { return "mining.notify" }
func (e *Engine) Hashrate() engine.HashrateUnit { return engine.HashrateUnit{PerDiff: 1, Unit: "H/s"} }
func (e *Engine) ValidatePort(p *config.PortOptions) error {
	if p == nil || !validDiff(p.Diff) {
		return errors.New("Numen requires integer diff 1..2^53")
	}
	p.RewardMode = config.NormalizePoolMode(p.RewardMode)
	if p.RewardMode != "" && p.RewardMode != "pool" && p.RewardMode != "solo" {
		return errors.New("invalid Numen port rewardMode")
	}
	if v := p.VarDiff; v != nil {
		if !validDiff(v.MinDiff) || !validDiff(v.MaxDiff) || v.MinDiff > p.Diff || v.MaxDiff < p.Diff ||
			v.TargetTime < 1 || v.TargetTime > 120 || v.RetargetTime < v.TargetTime*3 || v.RetargetTime > 600 ||
			math.IsNaN(v.VariancePercent) || v.VariancePercent < 0 || v.VariancePercent >= 1 {
			return errors.New("invalid Numen VarDiff: integer min <= start <= max; target 1..120s; retarget 3*target..600s; variance 0..0.99")
		}
	}
	if p.Protocol != "" && p.Protocol != "stratum" {
		return errors.New("Numen uses Stratum TCP/TLS")
	}
	return nil
}
func (e *Engine) Listen(port int, p *config.PortOptions, cert func(*tls.ClientHelloInfo) (*tls.Certificate, error)) (net.Listener, error) {
	addr := net.JoinHostPort(e.listenHost, strconv.Itoa(port))
	if cert != nil {
		return tls.Listen("tcp", addr, &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: cert})
	}
	return net.Listen("tcp", addr)
}
func validDiff(d float64) bool { return d >= 1 && d <= 9007199254740992 && math.Trunc(d) == d }
func decode32(s string) (string, bool) {
	s = strings.ToLower(strings.TrimPrefix(strings.ToLower(s), "0x"))
	b, err := hex.DecodeString(s)
	return s, err == nil && len(b) == 32
}
func parseDiff(s string) (*big.Int, bool) {
	base := 10
	if strings.HasPrefix(s, "0x") {
		base = 16
		s = s[2:]
	}
	n, ok := new(big.Int).SetString(s, base)
	return n, ok && n.Sign() > 0 && n.BitLen() <= 256
}
func addressValid(addr string) bool {
	if len(addr) > 64 || len(addr) < 40 {
		return false
	}
	b, err := base58.Decode(addr)
	if err != nil || len(b) != 36 {
		return false
	}
	const ident = 14240
	if b[0] != byte((ident&252)>>2|64) || b[1] != byte(ident>>8|((ident&3)<<6)) {
		return false
	}
	hash := blake2b.Sum512(append([]byte("SS58PRE"), b[:34]...))
	return subtle.ConstantTimeCompare(hash[:2], b[34:]) == 1
}
func (e *Engine) ValidateAuthorize(p []any) error {
	if len(p) != 2 {
		return errors.New("expected address[.worker], password")
	}
	u, ok := p[0].(string)
	pass, pok := p[1].(string)
	if !ok || !pok || len(pass) > 128 {
		return errors.New("invalid login")
	}
	addr, rig, has := strings.Cut(u, ".")
	if !addressValid(addr) || (has && !workerPattern.MatchString(rig)) {
		return errors.New("invalid Numen SS58 address or worker")
	}
	return nil
}

func (e *Engine) Init(o *config.Options) error {
	if !o.DisablePayment || o.PaymentOptions != nil {
		return errors.New("Numen uses native numen.payouts; keep disablePayment=true and omit legacy payment")
	}
	if o.Numen == nil || o.PoolAddress == nil || !addressValid(o.PoolAddress.Address) {
		return errors.New("configure numen and a valid pool SS58 reward address")
	}
	if len(o.Ports) == 0 {
		return errors.New("configure at least one Stratum port")
	}
	for _, p := range o.Ports {
		if err := e.ValidatePort(p); err != nil {
			return err
		}
	}
	n := o.Numen
	e.listenHost = n.ListenHost
	if e.listenHost == "" {
		e.listenHost = "127.0.0.1"
	}
	if net.ParseIP(e.listenHost) == nil {
		return errors.New("listenHost must be an IP address")
	}
	uri, err := url.Parse(n.NodeRPC)
	if err != nil || uri.Scheme != "http" || uri.User != nil || uri.RawQuery != "" || uri.Fragment != "" {
		return errors.New("nodeRpc must be private local HTTP")
	}
	ip := net.ParseIP(uri.Hostname())
	if uri.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("nodeRpc must use localhost or loopback")
	}
	gen, ok := decode32(n.GenesisHash)
	if !ok {
		return errors.New("configure exact network genesis hash")
	}
	if n.VerifierWorkers < 1 || n.VerifierWorkers > 64 {
		return errors.New("verifierWorkers must be 1..64")
	}
	if !filepath.IsAbs(n.Verifier) || !filepath.IsAbs(n.Journal) {
		return errors.New("verifier and journal need absolute paths")
	}
	e.rpc = newRPC(n.NodeRPC)
	e.poolAddress = o.PoolAddress.Address
	e.genesis = gen
	e.verifier = n.Verifier
	e.verifySlots = make(chan struct{}, n.VerifierWorkers)
	e.verify = e.commandVerify

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var actual string
	if err := e.rpc.call(ctx, "chain_getBlockHash", []any{0}, &actual); err != nil {
		return err
	}
	actual, ok = decode32(actual)
	if !ok || actual != gen {
		return errors.New("node genesis mismatch")
	}
	// Fail startup if canonical replay cannot reproduce the first on-chain golden vector.
	got, err := e.verify(ctx, strings.Repeat("0", 64), strings.Repeat("0", 64))
	if err != nil || got != "7ac3cb29a2b4b31277b0d163119379179bb97405614565b230e47559c1ef0e48" {
		return fmt.Errorf("canonical verifier self-test failed: %v %s", err, got)
	}
	e.journal, err = os.OpenFile(n.Journal, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err = e.journal.Chmod(0600); err != nil {
		return err
	}
	e.blocks, err = openBlockStore(n.Journal+".blocks.jsonl", e.genesis, e.poolAddress)
	if err != nil {
		e.journal.Close()
		return fmt.Errorf("open candidate journal: %w", err)
	}
	if err = recoverShareTail(e.journal); err != nil {
		e.blocks.file.Close()
		e.journal.Close()
		return fmt.Errorf("recover share journal: %w", err)
	}
	if err = e.blocks.migrate(n.Journal); err != nil {
		e.blocks.file.Close()
		e.journal.Close()
		return fmt.Errorf("migrate candidate history: %w", err)
	}
	e.evidenceDirectory = n.Journal + ".evidence"
	e.journalPath = n.Journal
	e.ledger, err = openRewardLedger(n.Journal+".accounting", e.genesis, e.poolAddress, n.Accounting, e.blocks)
	if err != nil {
		e.blocks.file.Close()
		e.journal.Close()
		return fmt.Errorf("open Numen accounting: %w", err)
	}
	modes := map[string]bool{}
	for _, port := range o.Ports {
		mode := config.NormalizePoolMode(port.RewardMode)
		if mode == "" {
			mode = e.ledger.policy.Mode
		}
		modes[mode] = true
	}
	e.mixedModes = len(modes) > 1
	if n.Payouts != nil && n.Payouts.Enabled {
		cap, er := amount(n.Payouts.MaxBatchAtomic, 128)
		if er != nil {
			return er
		}
		if x := n.Payouts.DailySignAtomic; x != "" {
			daily, er := amount(x, 128)
			if er != nil {
				return er
			}
			if daily.Cmp(new(big.Int).Mul(big.NewInt(172800), big.NewInt(1000000000000000000))) > 0 {
				return errors.New("daily signing limit exceeds 172800 NUMN")
			}
			if daily.Sign() > 0 && daily.Cmp(cap) < 0 {
				cap = daily
				n.Payouts.MaxBatchAtomic = daily.String()
			}
		}
		if e.ledger.minimum.Cmp(cap) > 0 {
			return errors.New("minimum payout exceeds batch or daily cap")
		}
		for _, v := range e.ledger.minimums {
			if v.Cmp(cap) > 0 {
				return errors.New("miner minimum exceeds batch or daily cap")
			}
		}
	}
	if err = e.ledger.payouts.configure(n.Payouts, e.genesis); err == nil {
		err = e.ledger.payouts.configureDaily(e.ledger.minimum, time.Now())
	}
	if err != nil {
		e.blocks.file.Close()
		e.journal.Close()
		return err
	}
	if _, err = e.refresh(); err != nil {
		log.Warn("waiting for valid node task: ", err)
	}
	return nil
}
func (e *Engine) commandVerify(ctx context.Context, pre, nonce string) (string, error) {
	out, err := exec.CommandContext(ctx, e.verifier, pre, nonce).Output()
	if err != nil {
		return "", err
	}
	v, ok := decode32(strings.TrimSpace(string(out)))
	if !ok {
		return "", errors.New("malformed verifier result")
	}
	return v, nil
}
func (e *Engine) refresh() (bool, error) {
	e.miningRefreshMu.Lock()
	defer e.miningRefreshMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var head string
	var t task
	invalidate := func(err error) (bool, error) {
		e.mu.Lock()
		changed := e.cur != nil
		if changed {
			e.epoch++
		}
		e.cur = nil
		e.mu.Unlock()
		return changed, err
	}
	var err error
	source := e.rpc
	head, t, source, err = e.selectMiningTask(ctx)
	if err != nil {
		return invalidate(err)
	}
	pre, ok := decode32(t.PreHash)
	d, dok := parseDiff(t.Difficulty)
	if !ok || !dok || t.Miner != e.poolAddress || t.Protocol != "poscan-v1" {
		return invalidate(errors.New("invalid task, protocol or reward address"))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	// A node may briefly expose a task built for the previous parent while the
	// best head has changed. Never relabel a known pre-hash under that parent.
	if e.last != nil && e.last.head != head {
		for _, old := range e.order {
			if old.pre != pre {
				continue
			}
			changed := e.cur != nil
			if changed {
				e.epoch++
			}
			e.cur = nil
			return changed, errOldTask
		}
	}
	newHead := e.last == nil || e.last.head != head || e.last.endpoint.url != source.url
	resumed := e.cur == nil
	if newHead {
		e.epoch++
		e.jobs = make(map[string]*job)
		e.order = nil
	}
	if e.jobs == nil {
		e.jobs = make(map[string]*job)
	}
	// Preserve a job's ID and duplicate set if exactly the same task reappears.
	// On RPC recovery only the task actually observed is reactivated; other
	// pre-outage templates are not assumed to still exist on the node.
	for _, known := range e.order {
		if known.pre == pre && known.head == head && known.endpoint.url == source.url {
			if known.diff.Cmp(d) != 0 {
				changed := e.cur != nil
				if changed {
					e.epoch++
				}
				e.cur = nil
				return changed, errors.New("difficulty changed for an identical pre-hash")
			}
			changed := e.cur != known
			known.epoch = e.epoch
			known.clean = known.clean || resumed || newHead
			e.cur, e.last = known, known
			return changed, nil
		}
	}
	e.seq++
	e.cur = &job{id: fmt.Sprintf("%x", e.seq), pre: pre, head: head, endpoint: source, diff: d, seen: make(map[string]bool), epoch: e.epoch, clean: resumed || newHead}
	e.last = e.cur
	e.jobs[e.cur.id] = e.cur
	e.order = append(e.order, e.cur)
	if len(e.order) > maxLivePoolJobs {
		delete(e.jobs, e.order[0].id)
		e.order = e.order[1:]
	}
	return true, nil
}

// WorkAvailable suppresses notifications while the node cannot provide
// trustworthy work. Stratum retains sockets; OnSubmit rejects unavailable work.
func (e *Engine) WorkAvailable() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cur != nil
}

// jobLive is called with mu held, including after canonical replay.
func (e *Engine) jobLive(j *job) bool {
	return j != nil && e.cur != nil && j.epoch == e.epoch && j.head == e.cur.head && e.jobs[j.id] == j
}

// A short burst is only justified while a node is changing templates.
// Keep ordinary RPC errors and prolonged transitions on the normal cadence.
func refreshDelay(err error, attempt int) time.Duration {
	if attempt >= 0 && attempt < 3 && (errors.Is(err, errHeadChanged) || errors.Is(err, errOldTask)) {
		return (50 * time.Millisecond) << attempt
	}
	return 500 * time.Millisecond
}

func (e *Engine) Watch(cb func()) error {
	retries := 0
	t := time.NewTimer(500 * time.Millisecond)
	defer t.Stop()
	lastSent := time.Now()
	var lastError time.Time
	offline := !e.WorkAvailable()
	for range t.C {
		changed, err := e.refresh()
		t.Reset(refreshDelay(err, retries))
		if err == nil {
			retries = 0
		} else if retries < 3 {
			retries++
		}
		if err != nil {
			if !offline || time.Since(lastError) >= 10*time.Second {
				log.Warn("work suspended: ", err)
				lastError = time.Now()
			}
			offline = true
			if changed {
				cb()
			}
			continue
		}
		if offline {
			log.Info("node mining RPC recovered; fresh work available")
			offline = false
		}
		if changed || time.Since(lastSent) >= 30*time.Second {
			cb()
			lastSent = time.Now()
		}
	}
	return nil
}

func (e *Engine) OnSubscribe(_ engine.Session, _ []any) (any, []byte, int) {
	prefix := make([]byte, 8)
	if _, err := rand.Read(prefix); err != nil {
		return false, nil, 0
	}
	return []any{[][]string{{"mining.set_difficulty", hex.EncodeToString(prefix)}, {"mining.notify", hex.EncodeToString(prefix)}}, hex.EncodeToString(prefix), 24}, prefix, 24
}
func (e *Engine) TargetParams(d float64) (string, []any) {
	return "mining.set_difficulty", []any{uint64(d)}
}
func (e *Engine) JobParamsForDifficulty(d float64) []any {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur == nil || !validDiff(d) || e.cur.diff.Cmp(new(big.Int).SetUint64(uint64(d))) < 0 {
		return nil
	}
	return []any{e.cur.id, "0x" + e.cur.pre, e.cur.clean}
}

// BoundJob returns one immutable template and the integer target that can
// be announced for it. The connection binds the target to the returned ID.
func (e *Engine) BoundJob(d float64) ([]any, float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur == nil || !validDiff(d) {
		return nil, 0
	}
	if e.cur.diff.Cmp(new(big.Int).SetUint64(uint64(d))) < 0 {
		d = float64(e.cur.diff.Uint64()) // less than d <= 2^53
	}
	return []any{e.cur.id, "0x" + e.cur.pre, e.cur.clean}, d
}
func (e *Engine) JobNotification(_ bool) (string, []any) {
	return e.NotifyMethod(), e.JobParamsForDifficulty(1)
}
func meets(work string, d *big.Int) bool {
	n, ok := new(big.Int).SetString(work, 16)
	return ok && n.Cmp(new(big.Int).Div(new(big.Int).Set(maxTarget), d)) <= 0
}
func reverseHexBytes(s string) string {
	b, _ := hex.DecodeString(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return hex.EncodeToString(b)
}
func (e *Engine) record(status string, j *job, user, nonce, work string, difficulty uint64, policy ...string) error {
	e.journalMu.Lock()
	defer e.journalMu.Unlock()
	if e.journal == nil || e.journalFault {
		return errors.New("journal unavailable or write fault")
	}
	row := map[string]any{"time": time.Now().UTC(), "status": status, "job": j.id, "head": j.head, "preHash": "0x" + j.pre, "worker": user, "nonceBE": nonce, "work": work, "shareDifficulty": difficulty, "networkDifficulty": j.diff.String()}
	if status == "share" && e.ledger != nil {
		row["accountingPolicy"] = e.ledger.policyID
		if len(policy) > 0 && policy[0] != "" {
			row["accountingPolicy"] = policy[0]
		}
	}
	b, err := json.Marshal(row)
	if err != nil {
		return err
	}
	if _, err = e.journal.Write(append(b, '\n')); err != nil {
		e.journalFault = true
		return err
	}
	if err = e.journal.Sync(); err != nil {
		e.journalFault = true
	}
	return err
}

func (e *Engine) OnSubmit(s engine.Session, p []any) *types.Share {
	sh := &types.Share{Miner: s.WorkerName(), RemoteAddr: s.RemoteAddr()}
	if mode, ok := s.(interface{ RewardMode() string }); ok {
		defer func() {
			e.liveShares.outcome(time.Now().UnixMilli(), config.NormalizePoolMode(mode.RewardMode()), sh.ErrorCode)
		}()
	}
	reject := func(code types.ErrorWrap) *types.Share { sh.ErrorCode = code; return sh }
	if len(p) != 4 {
		return reject(types.ErrIncorrectNonceSize)
	}
	user, uok := p[0].(string)
	id, iok := p[1].(string)
	nonce, nok := p[2].(string)
	work, wok := p[3].(string)
	if !uok || user != s.WorkerName() || len(s.ExtraNonce1()) != 8 {
		return reject(types.ErrWorkerMismatch)
	}
	if !iok || !nok || !wok || len(nonce) != 64 || len(work) != 64 {
		return reject(types.ErrIncorrectNonceSize)
	}
	nonce, nok = decode32(nonce)
	work, wok = decode32(work)
	if !nok || !wok || !strings.HasPrefix(nonce, hex.EncodeToString(s.ExtraNonce1())) {
		return reject(types.ErrIncorrectExtraNonce2Size)
	}
	policyID := ""
	if e.ledger != nil {
		policyID = e.ledger.policyID
		if mode, ok := s.(interface{ RewardMode() string }); ok && mode.RewardMode() != "" {
			policyID = e.ledger.modeIDs[config.NormalizePoolMode(mode.RewardMode())]
			if policyID == "" {
				return reject(types.ErrVerifierUnavailable)
			}
		}
	}
	d := s.Difficulty()
	if bound, ok := s.(interface{ AssignedDifficulty(string) (float64, bool) }); ok {
		var issued bool
		d, issued = bound.AssignedDifficulty(id)
		if !issued {
			return reject(types.ErrStaleJob)
		}
	}
	if !validDiff(d) {
		return reject(types.ErrVerifierUnavailable)
	}
	diff := new(big.Int).SetUint64(uint64(d))
	e.mu.Lock()
	if e.cur == nil {
		e.mu.Unlock()
		return reject(types.ErrNodeUnavailable)
	}
	j := e.jobs[id]
	if !e.jobLive(j) {
		seq, parseErr := strconv.ParseUint(id, 16, 64)
		// IDs generated by this engine but no longer live are stale; invented
		// IDs remain protocol errors. Neither path ever credits a share.
		stale := parseErr == nil && seq > 0 && seq <= e.seq && fmt.Sprintf("%x", seq) == id
		e.mu.Unlock()
		if stale {
			return reject(types.ErrStaleJob)
		}
		return reject(types.ErrJobNotFound)
	}
	if j.diff.Cmp(diff) < 0 {
		e.mu.Unlock()
		return reject(types.ErrStaleJob)
	}

	if j.seen[nonce] {
		e.mu.Unlock()
		return reject(types.ErrDuplicateShare)
	}
	e.mu.Unlock()
	// Reject low-difficulty claims cheaply; never credit without canonical replay.
	if !meets(work, diff) {
		return reject(types.ErrLowDiffShare)
	}
	select {
	case e.verifySlots <- struct{}{}:
		defer func() { <-e.verifySlots }()
	default:
		return reject(types.ErrVerifierUnavailable)
	}
	e.mu.Lock()
	if !e.jobLive(j) {
		e.mu.Unlock()
		return reject(types.ErrStaleJob)
	}
	if j.seen[nonce] {
		e.mu.Unlock()
		return reject(types.ErrDuplicateShare)
	}
	if len(j.seen) >= maxSeen {
		e.mu.Unlock()
		return reject(types.ErrVerifierUnavailable)
	}
	j.seen[nonce] = true
	e.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	got, err := e.verify(ctx, j.pre, nonce)
	cancel()
	if err != nil {
		e.mu.Lock()
		delete(j.seen, nonce)
		e.mu.Unlock()
		return reject(types.ErrVerifierUnavailable)
	}
	if got != work {
		return reject(types.ErrInvalidWork)
	}
	e.mu.Lock()
	fresh := e.jobLive(j)
	e.mu.Unlock()
	if !fresh {
		return reject(types.ErrStaleJob)
	}
	sh.JobId = j.id
	sh.Diff = d
	// Numen tracks candidates and rewards through the journal.
	// Serialize acceptance against job changes to establish the local accounting point.
	e.mu.Lock()
	if !e.jobLive(j) {
		e.mu.Unlock()
		return reject(types.ErrStaleJob)
	}
	err = e.record("share", j, user, nonce, work, uint64(d), policyID)
	if err != nil {
		delete(j.seen, nonce)
		e.mu.Unlock()
		return reject(types.ErrVerifierUnavailable)
	}
	e.mu.Unlock()
	if mode, ok := s.(interface{ RewardMode() string }); ok {
		e.liveShares.add(LiveShare{At: time.Now().UnixMilli(), Mode: config.NormalizePoolMode(mode.RewardMode()), Quality: liveQuality(work, j.diff)})
	}
	e.mu.Lock()
	candidateLive := e.jobLive(j)
	e.mu.Unlock()
	if candidateLive && meets(work, j.diff) {
		if err := e.record("candidate", j, user, nonce, work, uint64(d)); err != nil {
			log.Error("candidate journal failed: ", err)
			return sh
		}
		var candidateID string
		if e.blocks != nil {
			var trackErr error
			candidateID, trackErr = e.blocks.Add(j, user, nonce, work, uint64(d), time.Now().Unix(), policyID)
			if trackErr != nil {
				log.Error("candidate was not submitted: durable block record failed: ", trackErr)
				return sh
			}
		}
		seal := "0x" + reverseHexBytes(nonce) + work
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var accepted bool
		source := j.endpoint
		if source.url == "" {
			source = e.rpc // legacy in-memory test jobs
		}
		err := source.callOnce(ctx, "mining_submitSeal", []any{"0x" + j.pre, seal}, &accepted, 65536)
		cancel()
		status := "rejected"
		if err != nil {
			status = "unknown"
		} else if accepted {
			status = "imported"
		}
		if e.blocks != nil {
			if trackErr := e.blocks.submission(candidateID, status); trackErr != nil {
				log.Error("candidate result persistence failed; chain reconciliation will recover it: ", trackErr)
			}
		}
		if err := e.record(status, j, user, nonce, work, uint64(d)); err != nil {
			log.Error("candidate result journal failed: ", err)
		}
		log.Infof("Numen block candidate %s (not necessarily finalized)", status)
	}
	return sh
}

var _ engine.Engine = (*Engine)(nil)
