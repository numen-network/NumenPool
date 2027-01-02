package numen

import (
	"errors"
	"fmt"
	"github.com/numen-network/numen-pool/engine"
	"math/big"
	"sort"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/internal/numenpayout"
)

// SOLO maturity is per found block, independent of POOL's threshold and
// fixed payment rounds. A reward must also be finalized and credited.
const soloPayoutDelaySeconds int64 = 600
const poolRoundInterval = time.Duration(config.NumenPoolPayoutIntervalSeconds) * time.Second

// Startup anchors the POOL clock; it is never reset by a SOLO payout, an
// empty round, a pending transaction, or a failed RPC. A restart gets a new
// first 10-minute boundary, but the durable unpaid credits remain intact.
func (p *payoutLedger) startPoolClock(now time.Time) {
	if p.poolStartedAt.IsZero() {
		p.poolStartedAt = now
	}
}
func (p *payoutLedger) poolCutoff(now time.Time) int64 {
	if p == nil || p.poolStartedAt.IsZero() {
		return 0
	}
	elapsed := now.Sub(p.poolStartedAt)
	if elapsed < poolRoundInterval {
		return 0
	}
	cutoff := p.poolStartedAt.Add(elapsed / poolRoundInterval * poolRoundInterval).Unix()
	if cutoff > now.Unix() {
		return 0
	} // wall-clock regression: do not release future credits
	return cutoff
}
func (p *payoutLedger) nextPoolBoundary(now time.Time) time.Time {
	if p.poolStartedAt.IsZero() {
		return now.Add(poolRoundInterval)
	}
	elapsed := now.Sub(p.poolStartedAt)
	if elapsed < 0 {
		return p.poolStartedAt.Add(poolRoundInterval)
	}
	return p.poolStartedAt.Add((elapsed/poolRoundInterval + 1) * poolRoundInterval)
}

var errPayoutAttribution = errors.New("payout mode attribution requires review")

type modeCredit struct {
	block, address string
	height         uint64
	foundAt        int64
	remaining      *big.Int
}

// Each wallet's queue is sorted in ascending block height. Skip drained
// credits on historical replay instead of repeatedly walking every paid block.
type creditQueue struct {
	credits []*modeCredit
	first   int
}

func (q *creditQueue) advance() {
	for q.first < len(q.credits) && q.credits[q.first].remaining.Sign() == 0 {
		q.first++
	}
}
func enqueueCredit(group map[string]*creditQueue, c *modeCredit) {
	if group[c.address] == nil {
		group[c.address] = &creditQueue{}
	}
	group[c.address].credits = append(group[c.address].credits, c)
}

type payoutModeState struct {
	pool      map[string]*creditQueue
	solo      map[string]*creditQueue
	blocks    map[string]*modeCredit
	soloOrder []*modeCredit
}

type payoutPlan struct {
	daily      bool
	mode       string
	block      string
	createdAt  int64
	poolCutoff int64
	recipients []numenpayout.Recipient
}

func attributionError(reason string) error { return fmt.Errorf("%w: %s", errPayoutAttribution, reason) }

// Reconstruct outstanding mode credits from immutable block rewards and signed
// intents. Only paid or unresolved intents debit credits; expired intents do not.
// A single sender/nonce stream is retained, but no new intent mixes modes.
func (p *payoutLedger) modeState(s *rewardLedger) (*payoutModeState, error) {
	state := &payoutModeState{pool: map[string]*creditQueue{}, solo: map[string]*creditQueue{}, blocks: map[string]*modeCredit{}}
	for hash, rec := range s.records {
		policy, ok := s.policyFor(rec.PolicyID)
		if !ok || (policy.Mode != "pool" && policy.Mode != "solo") {
			return nil, attributionError("unknown reward policy")
		}
		if rec.FoundAt <= 0 || (policy.Mode == "solo" && len(rec.Allocations) != 1) {
			return nil, attributionError("block identity or discovery time unavailable")
		}
		for _, a := range rec.Allocations {
			v, err := amount(a.AmountAtomic, 128)
			if err != nil {
				return nil, attributionError("invalid reward amount")
			}
			c := &modeCredit{block: hash, address: a.Address, height: rec.Height, foundAt: rec.FoundAt, remaining: v}
			if policy.Mode == "solo" {
				enqueueCredit(state.solo, c)
				state.blocks[hash] = c
				state.soloOrder = append(state.soloOrder, c)
			} else {
				enqueueCredit(state.pool, c)
			}
		}
	}
	less := func(a, b *modeCredit) bool {
		if a.height != b.height {
			return a.height < b.height
		}
		return a.block < b.block
	}
	for _, group := range []map[string]*creditQueue{state.pool, state.solo} {
		for _, queue := range group {
			credits := queue.credits
			sort.Slice(credits, func(i, j int) bool { return less(credits[i], credits[j]) })
		}
	}
	sort.Slice(state.soloOrder, func(i, j int) bool {
		a, b := state.soloOrder[i], state.soloOrder[j]
		if a.foundAt != b.foundAt {
			return a.foundAt < b.foundAt
		}
		return less(a, b)
	})
	if p == nil {
		return state, nil
	}
	items := make([]payoutItem, 0, len(p.items))
	for _, i := range p.items {
		switch i.Progress.State {
		case "paid", "pending", "review":
			items = append(items, i)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i].Intent.Request, items[j].Intent.Request
		if a.Nonce != b.Nonce {
			return a.Nonce < b.Nonce
		}
		return items[i].ID < items[j].ID
	})
	for k, item := range items {
		if k > 0 && item.Intent.Request.Nonce == items[k-1].Intent.Request.Nonce {
			return nil, attributionError("duplicate active wallet nonce")
		}
		if err := state.apply(item.Intent); err != nil {
			return nil, err
		}
	}
	return state, nil
}

func creditTotal(queue *creditQueue, height uint64) *big.Int {
	return creditTotalBefore(queue, height, 0)
}
func creditTotalBefore(queue *creditQueue, height uint64, cutoff int64) *big.Int {
	n := new(big.Int)
	if queue == nil {
		return n
	}
	queue.advance()
	for _, c := range queue.credits[queue.first:] {
		if c.height > height {
			break
		}
		if cutoff == 0 || (c.foundAt > 0 && c.foundAt < cutoff) {
			n.Add(n, c.remaining)
		}
	}
	return n
}

func consumeCredits(queue *creditQueue, height uint64, value *big.Int) bool {
	return consumeCreditsBefore(queue, height, 0, value)
}
func consumeCreditsBefore(queue *creditQueue, height uint64, cutoff int64, value *big.Int) bool {
	left := new(big.Int).Set(value)
	if queue == nil {
		return left.Sign() == 0
	}
	queue.advance()
	for _, c := range queue.credits[queue.first:] {
		if c.height > height || left.Sign() == 0 {
			break
		}
		if cutoff > 0 && (c.foundAt <= 0 || c.foundAt >= cutoff) {
			continue
		}
		v := new(big.Int).Set(c.remaining)
		if v.Cmp(left) > 0 {
			v.Set(left)
		}
		c.remaining.Sub(c.remaining, v)
		left.Sub(left, v)
	}
	queue.advance()
	return left.Sign() == 0
}

// Before the upgrade, paid intents lacked a mode. Consume a legacy debit only
// where the historical credits at the signed birth height make its mode split
// unambiguous. A partial mixed-mode debit is not guessed; automatic new payments
// pause, retaining all original evidence for review. Within a mode, historical
// wallet-level debits consume the oldest block credits first.
func (s *payoutModeState) apply(intent payoutIntent) error {
	height := intent.Request.BirthHeight
	if intent.Mode == "solo" {
		c := s.blocks[intent.SoloBlock]
		if c == nil || c.foundAt <= 0 || c.height > height || intent.CreatedAt < c.foundAt || intent.CreatedAt-c.foundAt < soloPayoutDelaySeconds || len(intent.Request.Recipients) != 1 {
			return attributionError("invalid or immature SOLO payout")
		}
		r := intent.Request.Recipients[0]
		v, err := amount(r.AmountAtomic, 128)
		if err != nil || v.Sign() <= 0 || r.Address != c.address || v.Cmp(c.remaining) != 0 {
			return attributionError("SOLO payout does not match remaining finder reward")
		}
		c.remaining.SetInt64(0)
		return nil
	}
	if intent.Mode != "pool" && intent.Mode != "" {
		return attributionError("unknown payout mode")
	}
	if intent.SoloBlock != "" {
		return attributionError("unexpected SOLO block reference")
	}
	for _, r := range intent.Request.Recipients {
		v, err := amount(r.AmountAtomic, 128)
		if err != nil || v.Sign() <= 0 {
			return attributionError("invalid payout amount")
		}
		pool, solo := s.pool[r.Address], s.solo[r.Address]
		poolTotal := creditTotal(pool, height)
		if intent.Mode == "pool" {
			if intent.PoolCutoff < 0 || (intent.PoolCutoff > 0 && intent.PoolCutoff > intent.CreatedAt) ||
				creditTotalBefore(pool, height, intent.PoolCutoff).Cmp(v) < 0 ||
				!consumeCreditsBefore(pool, height, intent.PoolCutoff, v) {
				return attributionError("POOL debit exceeds closed-round POOL credit")
			}
			continue
		}
		soloTotal := creditTotal(solo, height)
		combined := new(big.Int).Add(poolTotal, soloTotal)
		if combined.Cmp(v) < 0 {
			return attributionError("legacy debit exceeds historical credit")
		}
		if poolTotal.Sign() > 0 && soloTotal.Sign() > 0 && combined.Cmp(v) != 0 {
			return attributionError("historical mixed-mode partial payout; original mode cannot be determined")
		}
		poolDebit := new(big.Int).Set(v)
		if poolDebit.Cmp(poolTotal) > 0 {
			poolDebit.Set(poolTotal)
		}
		soloDebit := new(big.Int).Sub(v, poolDebit)
		if !consumeCredits(pool, height, poolDebit) || !consumeCredits(solo, height, soloDebit) {
			return attributionError("legacy debit exceeds mode balances")
		}
	}
	return nil
}

func (c *modeCredit) mature(now int64) bool {
	return c.foundAt > 0 && now >= c.foundAt && now-c.foundAt >= soloPayoutDelaySeconds
}

const allCreditHeights = ^uint64(0)

// Eligible reports fully matured SOLO amounts plus POOL balances that meet
// their own threshold. It excludes self credits, reservations and paid funds.
func (s *rewardLedger) eligibleByModeLocked(now int64) (map[string]*big.Int, error) {
	return s.eligibility(now, nil)
}
func (s *rewardLedger) eligibility(now int64, view *engine.MinerAccounting) (map[string]*big.Int, error) {
	state, err := s.payouts.modeState(s)
	if err != nil {
		return nil, err
	}
	out := map[string]*big.Int{}
	if view != nil && view.Address != s.policy.RewardAddress {
		view.PoolUnpaid = creditTotal(state.pool[view.Address], allCreditHeights).String()
		view.SoloUnpaid = creditTotal(state.solo[view.Address], allCreditHeights).String()
	}
	at := time.Unix(now, 0)
	cutoff := s.payouts.poolCutoff(at)
	day := s.payouts.dailyDue(at)
	done := s.payouts.dailyRecipients(day)
	for wallet, credits := range state.pool {
		if wallet == s.policy.RewardAddress {
			continue
		}
		if day > 0 && !done[wallet] {
			v := creditTotalBefore(credits, allCreditHeights, day)
			if v.Cmp(s.payouts.dailyFor(s, wallet)) >= 0 {
				out[wallet] = v
			}
		}
		if cutoff == 0 {
			continue
		}
		b := creditTotalBefore(credits, allCreditHeights, cutoff)
		if b.Sign() > 0 && b.Cmp(s.minimumFor(wallet)) >= 0 && (out[wallet] == nil || out[wallet].Cmp(b) < 0) {
			out[wallet] = b
		}
	}
	for _, c := range state.soloOrder {
		if c.address == s.policy.RewardAddress || c.remaining.Sign() <= 0 || !c.mature(now) {
			continue
		}
		if out[c.address] == nil {
			out[c.address] = new(big.Int)
		}
		out[c.address].Add(out[c.address], c.remaining)
	}
	return out, nil
}

func (p *payoutLedger) batchCap() *big.Int {
	cap := new(big.Int).Set(p.maxBatch)
	if daily, err := amount(p.options.DailySignAtomic, 128); err == nil && daily.Sign() > 0 && daily.Cmp(cap) < 0 {
		cap.Set(daily)
	}
	return cap
}

// One complete SOLO block per transaction, oldest due first. POOL releases
// all finalized unpaid credits from closed ten-minute rounds, never work from
// the currently open round. Sequential capped batches can drain one round
// without waiting another ten minutes. No balance is borrowed across modes.
func (p *payoutLedger) selectPlan(s *rewardLedger, now time.Time) (payoutPlan, error) {
	var plan payoutPlan
	p.startPoolClock(now)
	state, err := p.modeState(s)
	if err != nil {
		return plan, err
	}
	cap := p.batchCap()
	for _, c := range state.soloOrder {
		if c.address == s.policy.RewardAddress || c.remaining.Sign() <= 0 || !c.mature(now.Unix()) {
			continue
		}
		if c.remaining.Cmp(cap) > 0 {
			// Do not split a SOLO block or silently lose the remainder.
			return plan, errors.New("mature SOLO reward exceeds payout batch or daily cap; increase the configured cap")
		}
		return payoutPlan{mode: "solo", block: c.block, createdAt: now.Unix(), recipients: []numenpayout.Recipient{{Address: c.address, AmountAtomic: c.remaining.String()}}}, nil
	}
	if day := p.dailyDue(now); day > 0 {
		daily := p.dailyPlan(s, state, now, day)
		if len(daily.recipients) > 0 {
			return daily, nil
		}
		if err := p.saveDaily(day); err != nil {
			return plan, err
		}
	}
	cutoff := p.poolCutoff(now)
	if cutoff == 0 {
		return plan, nil
	}
	keys := make([]string, 0, len(state.pool))
	for a := range state.pool {
		if a != s.policy.RewardAddress {
			keys = append(keys, a)
		}
	}
	sort.Strings(keys)
	total := new(big.Int)
	plan = payoutPlan{mode: "pool", createdAt: now.Unix(), poolCutoff: cutoff}
	for _, a := range keys {
		if len(plan.recipients) >= p.options.MaxBatchRecipients {
			break
		}
		left := new(big.Int).Sub(cap, total)
		if left.Sign() <= 0 {
			break
		}
		value := creditTotalBefore(state.pool[a], allCreditHeights, cutoff)
		if value.Cmp(left) > 0 {
			value.Set(left)
		}
		if value.Sign() <= 0 || value.Cmp(s.minimumFor(a)) < 0 {
			continue
		}
		plan.recipients = append(plan.recipients, numenpayout.Recipient{Address: a, AmountAtomic: value.String()})
		total.Add(total, value)
	}
	return plan, nil
}
