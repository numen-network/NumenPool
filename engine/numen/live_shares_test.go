package numen

import (
	"math/big"
	"strings"
	"sync"
	"testing"
)

func TestLiveQuality(t *testing.T) {
	if liveQuality(strings.Repeat("0", 64), big.NewInt(2)) != 100 {
		t.Fatal("zero hash must meet target")
	}
	q := liveQuality(strings.Repeat("f", 64), big.NewInt(2))
	if q < 49.99 || q > 50.01 {
		t.Fatal(q)
	}
}
func TestLiveSharesBounded(t *testing.T) {
	var l liveTelemetry
	var wg sync.WaitGroup
	for _, mode := range []string{"pool", "solo"} {
		wg.Add(1)
		go func(mode string) {
			defer wg.Done()
			for i := 0; i < liveCapacity+10; i++ {
				l.add(LiveShare{At: 100000, Mode: mode, Quality: 50})
			}
		}(mode)
	}
	wg.Wait()
	s := l.snapshot(100001)
	if len(s.Shares) != 2*liveCapacity || !s.Truncated {
		t.Fatal(len(s.Shares), s.Truncated)
	}
	if len(l.snapshot(160001).Shares) != 0 {
		t.Fatal("expired points")
	}
}

func TestLiveSeconds(t *testing.T) {
	var l liveTelemetry
	for i := 0; i < liveCapacity+10; i++ {
		l.outcome(100000, "pool", 0)
	}
	l.outcome(100001, "solo", 25)
	l.outcome(100002, "solo", 30)
	l.outcome(100003, "solo", 31)
	s := l.snapshot(100004)
	if len(s.Seconds) != 2 || s.Seconds[0].Accepted != liveCapacity+10 || s.Seconds[1].Rejected != 1 || s.Seconds[1].Stale != 1 || s.Seconds[1].Unavailable != 1 {
		t.Fatal(s.Seconds)
	}
	if len(l.snapshot(400000).Seconds) != 0 {
		t.Fatal("expired seconds")
	}
}
