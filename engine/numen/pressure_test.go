package numen

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Measures the actual canonical subprocess, not end-to-end share accounting.
func TestCanonicalVerifierPressure(t *testing.T) {
	v := os.Getenv("NUMEN_VERIFIER_TEST")
	if v == "" {
		t.Skip("compiled verifier required")
	}
	e := New()
	e.verifier = v
	pre := strings.Repeat("0", 64)
	const count = 32
	expected := make([]string, count)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for i := range expected {
		var err error
		expected[i], err = e.commandVerify(ctx, pre, fmt.Sprintf("%064x", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, workers := range []int{1, 2, 4, 8} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			start := time.Now()
			jobs := make(chan int, count)
			var wg sync.WaitGroup
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := range jobs {
						got, err := e.commandVerify(ctx, pre, fmt.Sprintf("%064x", i))
						if err != nil || got != expected[i] {
							t.Errorf("nonce %d: %s %v", i, got, err)
						}
					}
				}()
			}
			for i := 0; i < count; i++ {
				jobs <- i
			}
			close(jobs)
			wg.Wait()
			t.Logf("workers=%d verified=%d elapsed=%s verifications_per_second=%.2f", workers, count, time.Since(start), float64(count)/time.Since(start).Seconds())
		})
	}
}
