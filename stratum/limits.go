package stratum

import (
	"github.com/numen-network/numen-pool/config"
	"math"
	"time"
)

type requestBudget struct {
	at     time.Time
	tokens float64
}

func (b *requestBudget) allow(now time.Time, rate int) bool {
	if rate <= 0 {
		rate = 10
	}
	cap := float64(rate) * 2
	if b.at.IsZero() {
		b.tokens = cap
	} else {
		b.tokens = math.Min(cap, b.tokens+math.Max(0, now.Sub(b.at).Seconds())*float64(rate))
	}
	b.at = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
func limits(o *config.Options) (int, int, int) {
	total, ip, rate := 2048, 64, 10
	if o != nil && o.Numen != nil {
		n := o.Numen
		if n.MaxConnections > 0 {
			total = n.MaxConnections
		}
		if n.MaxPerIP > 0 {
			ip = n.MaxPerIP
		}
		if n.RequestsPerSecond > 0 {
			rate = n.RequestsPerSecond
		}
	}
	return total, ip, rate
}
