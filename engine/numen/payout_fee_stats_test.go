package numen

import (
	"math/big"
	"testing"
	"time"
)

func TestPayoutFeeCache(t *testing.T) {
	now := time.Unix(1000, 0)
	p := &payoutLedger{dir: t.TempDir(), items: map[string]payoutItem{"a": {ID: "a", Progress: payoutProgress{State: "paid", ReceiptHash: "hash"}}}, feeCache: map[string]payoutFeeCacheEntry{"a": {"hash", big.NewInt(123), now}}}
	check := func(at time.Time, want string, known, missing int) {
		t.Helper()
		a, b, c := p.actualFeeStatsAt(at)
		if a != want || b != known || c != missing {
			t.Fatalf("got %s/%d/%d, want %s/%d/%d", a, b, c, want, known, missing)
		}
	}
	check(now, "123", 1, 0)
	check(now.Add(time.Second), "123", 1, 0)
	check(now.Add(payoutFeeCacheTTL), "0", 0, 1)
	if len(p.feeCache) != 0 {
		t.Fatal("expired evidence retained")
	}
	p.feeCache["a"] = payoutFeeCacheEntry{"old", big.NewInt(123), now}
	check(now, "0", 0, 1)
	delete(p.items, "a")
	check(now, "0", 0, 0)
}
