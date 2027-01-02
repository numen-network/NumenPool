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
				out = append(out, engine.PublicPayout{Recipient: r.Address, PaymentView: engine.PaymentView{PaidAt: item.Progress.PaidAt, RewardMode: item.Intent.Mode, AmountAtomic: r.AmountAtomic, TxHash: item.Intent.Hash, BlockHash: item.Progress.FinalizedHash, Height: item.Progress.FinalizedHeight}})
			}
		}
	}
	layout := s.probe.timestampLayout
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
		if rows[i].PaidAt > 0 {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		rows[i].PaidAt = e.receiptTime(ctx, rows[i].PaymentView, layout)
	}
	return rows, end < len(out), nil
}
