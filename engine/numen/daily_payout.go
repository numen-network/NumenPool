package numen

import (
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/numen-network/numen-pool/internal/numenpayout"
)

const dailyMarker = "daily-pool.utc"

func utcDay(sec int64) int64 { return sec - sec%86400 }

// Only the completed UTC boundary is stored here. The immutable payout journal
// remains the authority for balances, unfinished batches and per-address retries.
func (p *payoutLedger) saveDaily(day int64) error {
	if err := atomicReplace(p.dir, dailyMarker, []byte(strconv.FormatInt(day, 10))); err != nil {
		return err
	}
	p.lastDaily = day
	return nil
}

func (p *payoutLedger) configureDaily(normal *big.Int, now time.Time) error {
	path := filepath.Join(p.dir, dailyMarker)
	if !p.enabled || !p.options.DailyPayoutEnabled {
		p.dailyMinimum = nil
		if err := os.Remove(path); err == nil {
			return syncEvidenceDirs(p.dir)
		} else if !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	min, err := amount(p.options.DailyMinimumPayoutAtomic, 128)
	if err != nil || min.Sign() <= 0 || min.Cmp(normal) > 0 || min.Cmp(p.batchCap()) > 0 {
		return errors.New("daily POOL minimum must be positive and within normal minimum and batch limits")
	}
	p.dailyMinimum = min
	b, err := readBounded(path, 32)
	if os.IsNotExist(err) {
		return p.saveDaily(utcDay(now.Unix()))
	}
	if err != nil {
		return err
	}
	last, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || last <= 0 || last%86400 != 0 || last > now.Unix() {
		return errors.New("invalid daily POOL checkpoint or clock regression")
	}
	p.lastDaily = last
	return nil
}

func (p *payoutLedger) dailyDue(now time.Time) int64 {
	if p == nil || !p.enabled || p.dailyMinimum == nil || p.lastDaily == 0 {
		return 0
	}
	day := utcDay(now.Unix())
	if day <= p.lastDaily {
		return 0
	}
	return day
}
func (p *payoutLedger) dailyFor(s *rewardLedger, wallet string) *big.Int {
	if v := s.minimums[wallet]; v != nil && v.Cmp(p.dailyMinimum) > 0 {
		return v
	}
	return p.dailyMinimum
}
func (p *payoutLedger) dailyRecipients(day int64) map[string]bool {
	if day == 0 {
		return nil
	}
	seen := map[string]bool{}
	for _, item := range p.items {
		if !item.Intent.Daily || item.Intent.PoolCutoff != day || item.Progress.State == "expired" {
			continue
		}
		for _, r := range item.Intent.Request.Recipients {
			seen[r.Address] = true
		}
	}
	return seen
}

// Never split a daily payment to fill a batch. Oversized balances continue
// through the normal POOL path with its existing per-batch limits.
func (p *payoutLedger) dailyPlan(s *rewardLedger, state *payoutModeState, now time.Time, day int64) payoutPlan {
	plan := payoutPlan{mode: "pool", daily: true, poolCutoff: day, createdAt: now.Unix()}
	keys := make([]string, 0, len(state.pool))
	seen := p.dailyRecipients(day)
	for a := range state.pool {
		if a != s.policy.RewardAddress && !seen[a] {
			keys = append(keys, a)
		}
	}
	sort.Strings(keys)
	left := p.batchCap()
	for _, a := range keys {
		if len(plan.recipients) >= p.options.MaxBatchRecipients {
			break
		}
		v := creditTotalBefore(state.pool[a], allCreditHeights, day)
		if v.Cmp(p.dailyFor(s, a)) < 0 || v.Cmp(left) > 0 {
			continue
		}
		plan.recipients = append(plan.recipients, numenpayout.Recipient{Address: a, AmountAtomic: v.String()})
		left.Sub(left, v)
	}
	return plan
}

func (p *payoutLedger) validateDaily(s *rewardLedger, intent payoutIntent, now time.Time) error {
	day := p.dailyDue(now)
	if day == 0 || day != intent.PoolCutoff || intent.Mode != "pool" || utcDay(intent.CreatedAt) != day {
		return attributionError("daily POOL window closed or disabled")
	}
	seen := p.dailyRecipients(day)
	for _, r := range intent.Request.Recipients {
		v, err := amount(r.AmountAtomic, 128)
		if err != nil || seen[r.Address] || r.Address == s.policy.RewardAddress || v.Cmp(p.dailyFor(s, r.Address)) < 0 {
			return attributionError("ineligible or repeated daily recipient")
		}
		seen[r.Address] = true
	}
	return nil
}
