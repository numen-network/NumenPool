package storage

import (
	"context"
	"github.com/numen-network/numen-pool/types"
	"testing"
	"time"
)

func TestPoolShareStats(t *testing.T) {
	db, _ := newTestDB(t)
	// Existing valid/invalid totals survive upgrades; new history begins now.
	ctx := context.Background()
	if err := db.HSet(ctx, "T:pool", "validShares", 5, "invalidShares", 1).Err(); err != nil {
		t.Fatal(err)
	}
	for _, code := range []types.ErrorWrap{0, 0, types.ErrLowDiffShare, types.ErrStaleJob, types.ErrNodeUnavailable, types.ErrVerifierUnavailable} {
		db.putShareNow(&types.Share{Miner: "wallet", Rig: "worker", Diff: 131072, ErrorCode: code})
	}
	now := time.Now().Unix()
	total, recent, err := db.GetPoolShareStats(now)
	if err != nil {
		t.Fatal(err)
	}
	if total.Accepted != 7 || total.Rejected != 2 || total.Stale != 1 || total.Unavailable != 2 {
		t.Fatalf("total: %+v", total)
	}
	if recent.Accepted != 2 || recent.Rejected != 1 || recent.Stale != 1 || recent.Unavailable != 2 {
		t.Fatalf("recent: %+v", recent)
	}
	if recent.AcceptanceRatePercent == nil || *recent.AcceptanceRatePercent < 33.3 || *recent.AcceptanceRatePercent > 33.4 || *recent.RejectionRatePercent < 66.6 {
		t.Fatalf("rate: %+v", recent)
	}
	if n, _ := db.GetPoolTotalInvalidShares(); n != 2 {
		t.Fatalf("invalid getter %d", n)
	}
	for _, seconds := range []int64{60, 300, 600} {
		rate, err := db.GetPoolHashrate(now-seconds, now)
		if err != nil || rate != 262144/float64(seconds) {
			t.Fatalf("rate %d: %v %v", seconds, rate, err)
		}
	}
	_, expired, err := db.GetPoolShareStats(now + 601)
	if err != nil || expired.AcceptanceRatePercent != nil || expired.Accepted != 0 {
		t.Fatalf("expired: %+v %v", expired, err)
	}
}
