package main

import (
	"encoding/json"
	"errors"
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"math/big"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type dailyBudget struct {
	Day   string
	Spent string
}

// Reserve before releasing any signature. Failed broadcasts still count.
func charge(path string, now time.Time, n, limit *big.Int) error {
	if !filepath.IsAbs(path) || n == nil || limit == nil || n.Sign() <= 0 || limit.Sign() < 0 {
		return errors.New("invalid budget request")
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	day := now.UTC().Format("2006-01-02")
	used := new(big.Int)
	b, err := os.ReadFile(path)
	if err == nil {
		var saved dailyBudget
		if json.Unmarshal(b, &saved) != nil {
			return errors.New("invalid budget state")
		}
		if _, err = time.Parse("2006-01-02", saved.Day); err != nil || saved.Day > day {
			return errors.New("invalid budget date")
		}
		prev, err := numenpayout.Atomic(saved.Spent)
		if err != nil {
			return err
		}
		if saved.Day == day {
			used.Set(prev)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	used.Add(used, n)
	if limit.Sign() > 0 && used.Cmp(limit) > 0 {
		return errors.New("daily signing limit reached")
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".limit-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(dailyBudget{day, used.String()})
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
