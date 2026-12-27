package api

import (
	"encoding/base32"
	"errors"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"os"
	"strings"
	"sync"
	"time"
)

type otpGate struct {
	mu     sync.Mutex
	secret string
	last   int64
}

func loadOTP(path string) (*otpGate, error) {
	if path == "" {
		return nil, nil
	}
	s, e := os.Lstat(path)
	if e != nil || !s.Mode().IsRegular() || s.Mode().Perm()&0077 != 0 || s.Size() > 256 {
		return nil, errors.New("invalid private TOTP file")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	secret := strings.TrimSpace(string(b))
	raw, e := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if e != nil || len(raw) < 20 {
		return nil, errors.New("invalid TOTP secret")
	}
	return &otpGate{secret: secret}, nil
}
func (g *otpGate) accept(code string, now time.Time) bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	step := now.Unix() / 30
	if step <= g.last {
		return false
	}
	ok, err := totp.ValidateCustom(code, g.secret, now, totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
	if !ok || err != nil {
		return false
	}
	g.last = step
	return true
}
