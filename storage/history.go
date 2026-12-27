package storage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

// Keep history reads bounded in the beta. Return an explicit error instead of
// silently undercounting when the pool outgrows the per-request sample budget.
const historySampleLimit = 250000

type HistoryPoint struct {
	Time     int64   `json:"time"` // bucket start in Unix seconds
	Hashrate float64 `json:"hashrate"`
}

// PoolHistory uses only accepted, persisted work. Buckets are disjoint [start,
// end) so a boundary share counts exactly once. The caller picks completed
// buckets; no data is synthesized for the current incomplete bucket.
func (s *DB) PoolHistory(ctx context.Context, end, step int64, count int) ([]HistoryPoint, error) {
	if count <= 0 || count > 60 || step <= 0 || step > 129600 {
		return nil, errors.New("invalid history interval")
	}
	start := end - int64(count)*step
	points := make([]HistoryPoint, count)
	for i := range points {
		points[i].Time = start + int64(i)*step
	}
	rawEnd := end
	if step >= 360 && step%60 == 0 && end%60 == 0 {
		first, er := s.Get(ctx, s.coin+":minutes:start").Int64()
		if er != nil && er != redis.Nil {
			return nil, er
		}
		if er == nil && first < end {
			rawEnd = min(end, first)
			if er = s.rollups(ctx, points, max(start, first), end, start, step); er != nil {
				return nil, er
			}
		}
	}
	samples, err := s.ZRangeByScoreWithScores(ctx, s.coin+":pool:shares", &redis.ZRangeBy{
		Min: strconv.FormatInt(start, 10), Max: "(" + strconv.FormatInt(rawEnd, 10), Count: historySampleLimit + 1,
	}).Result()
	if err != nil {
		return nil, err
	}
	if len(samples) > historySampleLimit {
		return nil, errors.New("history sample limit exceeded")
	}
	for _, sample := range samples {
		member, ok := sample.Member.(string)
		if !ok {
			return nil, errors.New("invalid history member")
		}
		diff, err := strconv.ParseFloat(strings.SplitN(member, ":", 2)[0], 64)
		if err != nil || diff <= 0 || math.IsNaN(diff) || math.IsInf(diff, 0) {
			return nil, fmt.Errorf("invalid history difficulty")
		}
		idx := (int64(sample.Score) - start) / step
		if idx < 0 || idx >= int64(count) {
			return nil, errors.New("history timestamp outside window")
		}
		points[idx].Hashrate += diff
	}
	for i := range points {
		points[i].Hashrate /= float64(step)
	}
	return points, nil
}

// One hash per UTC day. Full history is bounded by elapsed minutes, not shares.
func (s *DB) aggregate(ctx context.Context, p redis.Pipeliner, now int64, diff float64) {
	minute := now - now%60
	key := s.coin + ":minutes:" + strconv.FormatInt(now/86400, 10)
	p.SetNX(ctx, s.coin+":minutes:start", minute+60, 0)
	p.HIncrByFloat(ctx, key, strconv.FormatInt(minute, 10), diff)
	p.ExpireAt(ctx, key, time.Unix((now/86400+92)*86400, 0))
}
func (s *DB) rollups(ctx context.Context, points []HistoryPoint, from, end, start, step int64) error {
	if from >= end {
		return nil
	}
	p := s.Pipeline()
	defer p.Close()
	var rows []*redis.StringStringMapCmd
	for day := from / 86400; day <= (end-1)/86400; day++ {
		rows = append(rows, p.HGetAll(ctx, s.coin+":minutes:"+strconv.FormatInt(day, 10)))
	}
	if _, err := p.Exec(ctx); err != nil {
		return err
	}
	for _, row := range rows {
		for k, v := range row.Val() {
			t, err := strconv.ParseInt(k, 10, 64)
			if err != nil {
				return err
			}
			if t < from || t >= end {
				continue
			}
			work, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(work) || math.IsInf(work, 0) || work < 0 {
				return errors.New("invalid rollup")
			}
			points[(t-start)/step].Hashrate += work
		}
	}
	return nil
}
