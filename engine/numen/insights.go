package numen

import (
	"errors"
	"github.com/numen-network/numen-pool/engine"
	"math/big"
	"time"
)

// Derived only from committed records. No additional source of spendable credit.
type dayKey struct {
	wallet string
	day    int64
}
type dayTotal struct{ pool, solo, other big.Int }
type earningsIndex struct {
	days       map[dayKey]*dayTotal
	found      map[string][]uint64
	high       int64
	historic   big.Int
	unresolved int
}

func (idx *earningsIndex) index(r rewardRecord, mode, worker string, now int64) {
	day := now / 86400
	if idx.days == nil {
		idx.days = make(map[dayKey]*dayTotal)
		idx.found = make(map[string][]uint64)
	}
	if day > idx.high {
		for k := range idx.days {
			if k.day < day-29 {
				delete(idx.days, k)
			}
		}
		idx.high = day
	}
	if w, err := walletFromWorker(worker); err == nil {
		list := idx.found[w]
		i := 0
		for i < len(list) && list[i] > r.Height {
			i++
		}
		if i < 20 {
			list = append(list, 0)
			copy(list[i+1:], list[i:])
			list[i] = r.Height
			idx.found[w] = list[:min(20, len(list))]
		}
	}
	d := r.FoundAt / 86400
	if d < day-29 || d > day {
		return
	}
	for _, a := range r.Allocations {
		n, ok := new(big.Int).SetString(a.AmountAtomic, 10)
		if !ok || n.Sign() < 0 {
			continue
		}
		k := dayKey{a.Address, d}
		v := idx.days[k]
		if v == nil {
			v = &dayTotal{}
			idx.days[k] = v
		}
		target := &v.other
		if mode == "pool" {
			target = &v.pool
		} else if mode == "solo" {
			target = &v.solo
		}
		target.Add(target, n)
	}
}
func (idx *earningsIndex) view(addr string, now int64, out *engine.MinerAccounting) {
	out.FoundHeights = append([]uint64{}, idx.found[addr]...)
	for d := now/86400 - 29; d <= now/86400; d++ {
		v := idx.days[dayKey{addr, d}]
		if v == nil {
			v = &dayTotal{}
		}
		out.Daily = append(out.Daily, engine.DayIncome{Day: time.Unix(d*86400, 0).UTC().Format("2006-01-02"), Pool: v.pool.String(), Solo: v.solo.String(), Other: v.other.String()})
	}
}
func (idx *earningsIndex) compare(old, fresh depositEvidence) error {
	if old.nativeFees == nil || fresh.nativeFees == nil || fresh.nativeFees.Cmp(old.nativeFees) < 0 || fresh.feeReview > old.feeReview {
		return errors.New("fee replay regression")
	}
	idx.historic.Add(&idx.historic, new(big.Int).Sub(fresh.nativeFees, old.nativeFees))
	idx.unresolved += fresh.feeReview
	return nil
}

func (p rewardProbe) stale(now int64) bool {
	return p.UpdatedAt <= 0 || p.UpdatedAt > now+15 || now-p.UpdatedAt > 180
}
