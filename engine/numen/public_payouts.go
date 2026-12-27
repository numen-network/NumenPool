package numen

import (
	"context"
	"errors"
	"github.com/numen-network/numen-pool/engine"
	"sort"
	"time"
)

// RecentPayouts returns only finalized journal receipts. No private intent,
// unverified candidates, or raw recipient index leaves this interface.
func (e *Engine) RecentPayouts(page int) ([]engine.PublicPayout, bool, error) {
	s := e.ledger
	if s == nil {
		return nil, false, errors.New("accounting unavailable")
	}
	s.mu.Lock()

	out := []engine.PublicPayout{}
	if s.payouts != nil {
		for _, item := range s.payouts.items {
			if item.Progress.State != "paid" {
				continue
			}
			for _, r := range item.Intent.Request.Recipients {
				a := r.Address
				if len(a) > 14 {
					a = a[:7] + "…" + a[len(a)-5:]
				} else {
					a = "Hidden"
				}
				out = append(out, engine.PublicPayout{Recipient: a, PaymentView: engine.PaymentView{RewardMode: item.Intent.Mode, AmountAtomic: r.AmountAtomic, TxHash: item.Intent.Hash, BlockHash: item.Progress.FinalizedHash, Height: item.Progress.FinalizedHeight}})
			}
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Height != out[j].Height {
			return out[i].Height > out[j].Height
		}
		if out[i].TxHash != out[j].TxHash {
			return out[i].TxHash < out[j].TxHash
		}
		return out[i].Recipient < out[j].Recipient
	})
	const size = 10
	start := page * size
	if start >= len(out) {
		return []engine.PublicPayout{}, false, nil
	}
	end := min(start+size, len(out))
	rows := out[start:end]
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for i := range rows {
		hash := rows[i].BlockHash
		if hash == "" {
			continue
		}
		if cached, ok := e.publicPayoutTimes.Load(hash); ok {
			rows[i].PaidAt = cached.(int64)
			continue
		}
		if ctx.Err() != nil {
			break
		}
		ms, err := e.timestamp(ctx, hash)
		if err == nil && ms > 0 && ms/1000 <= uint64(time.Now().Unix()+60) {
			rows[i].PaidAt = int64(ms / 1000)
			e.publicPayoutTimes.Store(hash, rows[i].PaidAt)
		}
	}
	return rows, end < len(out), nil
}
