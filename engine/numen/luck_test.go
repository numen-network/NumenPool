package numen

import (
	"math"
	"testing"
)

func TestBlockLuck(t *testing.T) {
	for _, c := range []struct{ effort, want float64 }{{25, 400}, {50, 200}, {100, 100}, {200, 50}, {400, 25}} {
		got := blockLuck(c.effort)
		if got == nil || *got != c.want {
			t.Fatalf("effort %v: got %v, want %v", c.effort, got, c.want)
		}
	}
	for _, v := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1), math.SmallestNonzeroFloat64} {
		if blockLuck(v) != nil {
			t.Fatalf("invalid effort %v", v)
		}
	}
}
