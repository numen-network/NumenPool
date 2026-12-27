package storage

import (
	"context"
	"github.com/go-redis/redis/v8"
	"strconv"
	"testing"
)

func TestPoolHistoryDisjointBuckets(t *testing.T) {
	db, _ := newTestDB(t)
	ctx := context.Background()
	err := db.ZAdd(ctx, "T:pool:shares",
		&redis.Z{Score: 879, Member: "1000:0"}, // excluded
		&redis.Z{Score: 880, Member: "120:1"},
		&redis.Z{Score: 939, Member: "120:2"},
		&redis.Z{Score: 940, Member: "300:3"},   // next bucket
		&redis.Z{Score: 999, Member: "60"},      // legacy format
		&redis.Z{Score: 1000, Member: "1000:5"}, // incomplete bucket excluded
	).Err()
	if err != nil {
		t.Fatal(err)
	}
	points, err := db.PoolHistory(ctx, 1000, 60, 2)
	if err != nil || len(points) != 2 || points[0].Time != 880 || points[0].Hashrate != 4 || points[1].Time != 940 || points[1].Hashrate != 6 {
		t.Fatalf("points %+v, %v", points, err)
	}
	empty, err := db.PoolHistory(ctx, 2000, 60, 2)
	if err != nil || empty[0].Hashrate != 0 || empty[1].Hashrate != 0 {
		t.Fatalf("empty %+v %v", empty, err)
	}
	if _, err = db.PoolHistory(ctx, 1000, 60, 61); err == nil {
		t.Fatal("unbounded count")
	}
}
func TestRollupBoundary(t *testing.T) {
	db, _ := newTestDB(t)
	ctx := context.Background()
	end := int64(1800000000)
	start := end - 720
	db.Set(ctx, "T:minutes:start", start+360, 0)
	db.ZAdd(ctx, "T:pool:shares", &redis.Z{Score: float64(start), Member: "360:1"}, &redis.Z{Score: float64(start + 360), Member: "720:2"})
	db.HSet(ctx, "T:minutes:"+strconv.FormatInt((end-360)/86400, 10), strconv.FormatInt(end-360, 10), "720")
	a, e := db.PoolHistory(ctx, end, 360, 2)
	if e != nil || a[0].Hashrate != 1 || a[1].Hashrate != 2 {
		t.Fatal(a, e)
	}
}
