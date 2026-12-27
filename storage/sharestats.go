package storage

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/numen-network/numen-pool/types"
)

// Rejected counts invalid shares; stale and service outages are separate
// outcomes, never credited or treated as bad work. Rates include all outcomes.
type ShareStats struct {
	Accepted              uint64   `json:"accepted"`
	Rejected              uint64   `json:"rejected"`
	Stale                 uint64   `json:"stale"`
	Unavailable           uint64   `json:"unavailable"`
	AcceptanceRatePercent *float64 `json:"acceptanceRatePercent"`
	RejectionRatePercent  *float64 `json:"rejectionRatePercent"`
}

var verdictSequence atomic.Uint64
var verdictNames = [...]string{"accepted", "rejected", "stale", "unavailable"}
var verdictFields = [...]string{"validShares", "invalidShares", "staleShares", "unavailableShares"}

func shareVerdict(code types.ErrorWrap) string {
	switch code {
	case 0:
		return "accepted"
	case types.ErrStaleJob:
		return "stale"
	case types.ErrNodeUnavailable, types.ErrVerifierUnavailable:
		return "unavailable"
	default:
		return "rejected"
	}
}

func (s *DB) queueVerdict(ctx context.Context, pipe redis.Pipeliner, verdict string, now int64) {
	key := s.coin + ":stats:verdict:" + verdict
	member := fmt.Sprintf("%d-%d", time.Now().UnixNano(), verdictSequence.Add(1))
	pipe.ZAdd(ctx, key, &redis.Z{Score: float64(now), Member: member})
	pipe.ZRemRangeByScore(ctx, key, "-inf", "("+strconv.FormatInt(now-600, 10))
	pipe.Expire(ctx, key, 11*time.Minute)
}

func makeShareStats(counts [4]uint64) ShareStats {
	s := ShareStats{Accepted: counts[0], Rejected: counts[1], Stale: counts[2], Unavailable: counts[3]}
	total := float64(s.Accepted) + float64(s.Rejected) + float64(s.Stale) + float64(s.Unavailable)
	if total > 0 {
		accepted := 100 * float64(s.Accepted) / total
		rejected := 100 * (float64(s.Rejected) + float64(s.Stale) + float64(s.Unavailable)) / total
		s.AcceptanceRatePercent, s.RejectionRatePercent = &accepted, &rejected
	}
	return s
}

// Lifetime totals include historical valid/invalid counts. The rolling window
// and neutral-outcome counts start when this version starts recording them.
func (s *DB) GetPoolShareStats(now int64) (ShareStats, ShareStats, error) {
	ctx := context.Background()
	p := s.Pipeline()
	totals := p.HMGet(ctx, s.coin+":pool", verdictFields[:]...)
	var recent [4]*redis.IntCmd
	for i, name := range verdictNames {
		recent[i] = p.ZCount(ctx, s.coin+":stats:verdict:"+name, strconv.FormatInt(now-600, 10), strconv.FormatInt(now, 10))
	}
	if _, err := p.Exec(ctx); err != nil {
		return ShareStats{}, ShareStats{}, err
	}
	var all, window [4]uint64
	for i, v := range totals.Val() {
		if v != nil {
			count, err := strconv.ParseUint(fmt.Sprint(v), 10, 64)
			if err != nil {
				return ShareStats{}, ShareStats{}, err
			}
			all[i] = count
		}
		window[i] = uint64(recent[i].Val())
	}
	return makeShareStats(all), makeShareStats(window), nil
}
