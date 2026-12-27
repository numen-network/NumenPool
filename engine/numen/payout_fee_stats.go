package numen

import (
	"encoding/json"
	"math/big"
	"path/filepath"
	"time"
)

// Cache only successfully verified evidence. Missing evidence is retried.
// Periodic revalidation bounds the lifetime of stale disk evidence.
const payoutFeeCacheTTL = 5 * time.Minute

type payoutFeeCacheEntry struct {
	receiptHash string
	fee         *big.Int
	checked     time.Time
}

// Count each finalized payout once, using actual chain events rather than
// the intent's estimated fee. Missing evidence is explicitly counted.
func (p *payoutLedger) actualFeeStats() (string, int, int) {
	return p.actualFeeStatsAt(time.Now())
}

// Called with rewardLedger.mu held, just like the payout journal mutations.
func (p *payoutLedger) actualFeeStatsAt(now time.Time) (string, int, int) {
	if p.feeCache == nil {
		p.feeCache = make(map[string]payoutFeeCacheEntry)
	}
	for id, entry := range p.feeCache {
		i, ok := p.items[id]
		if !ok || i.Progress.State != "paid" || i.Progress.ReceiptHash != entry.receiptHash {
			delete(p.feeCache, id)
		}
	}
	total := new(big.Int)
	known, missing := 0, 0
	for _, i := range p.items {
		if i.Progress.State != "paid" {
			continue
		}
		if cached, ok := p.feeCache[i.ID]; ok && cached.receiptHash == i.Progress.ReceiptHash && !now.Before(cached.checked) && now.Sub(cached.checked) < payoutFeeCacheTTL {
			total.Add(total, cached.fee)
			known++
			continue
		}
		delete(p.feeCache, i.ID)
		raw, err := readBounded(filepath.Join(p.dir, i.ID, "receipt.json"), 16<<20)
		var r payoutReceipt
		if err != nil || hashHex(raw) != i.Progress.ReceiptHash || json.Unmarshal(raw, &r) != nil || r.ID != i.ID || r.ExtrinsicHash != i.Intent.Hash || r.BlockHash != i.Progress.FinalizedHash || r.Height != i.Progress.FinalizedHeight || r.Genesis != i.Intent.Request.Genesis {
			missing++
			continue
		}
		m, err := strictHex(r.Metadata)
		if err != nil {
			missing++
			continue
		}
		ev, err := strictHex(r.Events)
		if err != nil {
			missing++
			continue
		}
		fee, err := historicalPayoutFee(m, ev, r.ExtrinsicIndex, i.Intent.Request.Sender)
		if err != nil {
			missing++
			continue
		}
		p.feeCache[i.ID] = payoutFeeCacheEntry{i.Progress.ReceiptHash, new(big.Int).Set(fee), now}
		total.Add(total, fee)
		known++
	}
	return total.String(), known, missing
}
