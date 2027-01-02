package numen

import (
	"github.com/numen-network/numen-pool/engine"
	"math/big"
)

// profitLossPeriods reports retained, verified commission less payout fees.
// Missing evidence makes net unavailable rather than pretending missing costs are zero.
func profitLossPeriods(now int64, windows *[3]big.Int, fee *big.Int, p *payoutLedger, completeHistory, undatedRevenue bool) map[string]engine.ProfitPeriod {
	profit := make(map[string]engine.ProfitPeriod)
	for idx, key := range []string{"24h", "7d", "30d", "all"} {
		revenue := fee
		if idx < 3 {
			revenue = &windows[idx]
		}
		cost := new(big.Int)
		complete := completeHistory && (idx == 3 || !undatedRevenue)
		if p != nil {
			for id, item := range p.items {
				if item.Progress.State != "paid" {
					if item.Progress.State == "review" || item.Progress.State == "pending" {
						complete = false
					}
					continue
				}
				stamp := item.Progress.PaidAt
				if idx < 3 {
					if stamp <= 0 || stamp > now {
						complete = false
						continue
					}
					if now-stamp >= []int64{86400, 604800, 2592000}[idx] {
						continue
					}
				}
				cached, ok := p.feeCache[id]
				if !ok || cached.fee == nil || cached.receiptHash != item.Progress.ReceiptHash {
					complete = false
					continue
				}
				cost.Add(cost, cached.fee)
			}
		}
		row := engine.ProfitPeriod{Revenue: revenue.String(), Expenses: cost.String(), Complete: complete}
		if complete {
			row.Net = new(big.Int).Sub(revenue, cost).String()
		}
		profit[key] = row
	}
	return profit
}
