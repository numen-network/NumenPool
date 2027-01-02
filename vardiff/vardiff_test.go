package vardiff

import (
	"github.com/numen-network/numen-pool/config"
	"testing"
	"time"
)

func TestRingBufferWrapAndClear(t *testing.T) {
	r := NewRingBuffer(3)
	for _, v := range []int64{1, 2, 3, 4} {
		r.Append(v)
	}
	if r.Size() != 3 || r.Avg() != 3 || !r.IsFull {
		t.Fatal(r)
	}
	r.Clear()
	if r.Size() != 0 || r.IsFull {
		t.Fatal(r)
	}
}
func TestVarDiffRetarget(t *testing.T) {
	for _, tc := range []struct {
		name          string
		interval      int64
		current, want float64
	}{{"fast", 1, 8, 16}, {"slow", 30, 8, 4}, {"target", 10, 8, 8}, {"max", 1, 60, 64}, {"min", 30, 5, 4}} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewVarDiff(&config.VarDiffOptions{MinDiff: 4, MaxDiff: 64, TargetTime: 10, RetargetTime: 20, VariancePercent: .2, X2Mode: true})
			now := time.Now().Unix()
			v.LastRtc = now - 30
			v.LastTimestamp = now - tc.interval
			if got := v.CalcNextDiff(tc.current); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestVarDiffProportionalSeconds(t *testing.T) {
	v := NewVarDiff(&config.VarDiffOptions{MinDiff: 1, MaxDiff: 1000, TargetTime: 10, RetargetTime: 20, VariancePercent: .1})
	now := time.Now().Unix()
	v.LastRtc = now - 30
	v.LastTimestamp = now - 5
	got := v.CalcNextDiff(10)
	if got < 16 || got > 20 {
		t.Fatalf("unexpected proportional difficulty %v", got)
	}
}
func TestBoundedProportional(t *testing.T) {
	for _, v := range []struct {
		seconds int64
		want    float64
	}{{0, 20}, {400, 5}} {
		d := NewVarDiff(&config.VarDiffOptions{MinDiff: 1, MaxDiff: 99999, TargetTime: 10, RetargetTime: 5})
		now := time.Now().Unix()
		d.LastRtc = now - 500
		d.LastTimestamp = now - v.seconds
		if got := d.CalcNextDiff(10); got != v.want || d.BufferSize < 1 {
			t.Fatal(got)
		}
	}
}
