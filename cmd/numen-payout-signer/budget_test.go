package main

import (
	"math/big"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDailyBudget(t *testing.T) {
	p := t.TempDir() + "/cap"
	day := time.Unix(1700000000, 0)
	one, limit := big.NewInt(1), big.NewInt(3)
	var wg sync.WaitGroup
	var count atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if charge(p, day, one, limit) == nil {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 3 || charge(p, day.Add(-24*time.Hour), one, limit) == nil || charge(p, day.Add(24*time.Hour), one, limit) != nil {
		t.Fatal("budget or day boundary")
	}
	os.WriteFile(p, []byte("bad"), 0600)
	if charge(p, day, one, limit) == nil {
		t.Fatal("corrupt budget accepted")
	}
}

func TestBudgetInvalidRequestsAndPersistence(t *testing.T) {
	p := t.TempDir() + "/cap"
	now := time.Unix(1700000000, 0)
	one := big.NewInt(1)
	for _, tc := range []struct {
		path     string
		n, limit *big.Int
	}{{"relative", one, one}, {p, nil, one}, {p, one, nil}, {p, big.NewInt(0), one}, {p, one, big.NewInt(-1)}} {
		if charge(tc.path, now, tc.n, tc.limit) == nil {
			t.Fatal("invalid budget accepted")
		}
	}
	if err := charge(p, now, one, one); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if charge(p, now, one, one) == nil {
		t.Fatal("over budget")
	}
	after, err := os.ReadFile(p)
	if err != nil || string(before) != string(after) {
		t.Fatal("rejected request changed state", err)
	}
}

func TestUnlimitedBudgetStillRecordsSpend(t *testing.T) {
	p := t.TempDir() + "/cap"
	now := time.Unix(1700000000, 0)
	if err := charge(p, now, big.NewInt(10), big.NewInt(0)); err != nil {
		t.Fatal(err)
	}
	if err := charge(p, now, big.NewInt(1), big.NewInt(10)); err == nil {
		t.Fatal("unlimited spend not recorded")
	}
}
